package workflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

type RunEngine struct {
	store     *RunStore
	executors ExecutorRegistry
	capture   OutputCaptureFunc
	// maxParallel bounds how many nodes may execute concurrently. A value <= 1
	// keeps the original deterministic sequential traversal; values > 1 enable the
	// concurrent scheduler that runs independent ready nodes in parallel.
	maxParallel int
	// ctxMu guards reads/writes of the shared workflow execution context so the
	// concurrent scheduler can snapshot it for executors and merge node outputs
	// back without data races. It is uncontended (and therefore cheap) in the
	// sequential path.
	ctxMu sync.Mutex
}

func NewRunEngine(store *RunStore, executors ExecutorRegistry) *RunEngine {
	return NewRunEngineWithOptions(store, executors, RunEngineOptions{})
}

// RunEngineOptions tunes engine behavior. MaxParallel <= 1 preserves the
// sequential scheduler; higher values cap concurrent node execution.
type RunEngineOptions struct {
	MaxParallel   int
	OutputCapture OutputCaptureFunc
}

type OutputCaptureFunc func(ctx context.Context, req OutputCaptureRequest) OutputRef

type OutputCaptureRequest struct {
	RunID      string
	WorkflowID string
	Node       Node
	Port       Port
	Value      any
	Output     map[string]any
}

func NewRunEngineWithOptions(store *RunStore, executors ExecutorRegistry, opts RunEngineOptions) *RunEngine {
	registry := defaultExecutorRegistry()
	for nodeType, executor := range executors {
		if executor != nil {
			registry[nodeType] = executor
		}
	}
	maxParallel := opts.MaxParallel
	if maxParallel < 1 {
		maxParallel = 1
	}
	return &RunEngine{
		store:       store,
		executors:   registry,
		capture:     opts.OutputCapture,
		maxParallel: maxParallel,
	}
}

func defaultExecutorRegistry() ExecutorRegistry {
	return ExecutorRegistry{
		NodeTriggerManual: NewTriggerExecutor(),
		NodeOutputNotify:  NewNotifyExecutor(nil),
		NodeConditionIf:   NewConditionExecutor(),
		NodeHumanConfirm:  NewHumanConfirmExecutor(),
		NodeSwitch:        NewSwitchExecutor(),
		NodeDataSet:       NewDataSetExecutor(),
		NodeDelay:         NewDelayExecutor(),
		NodeForEach:       NewForEachExecutor(),
	}
}

func (e *RunEngine) Run(ctx context.Context, runID string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if e == nil || e.store == nil {
		return fmt.Errorf("run store is not configured")
	}

	startedAt := time.Now().UTC()
	var shouldRun bool
	var gateErr error
	run, ok := e.store.UpdateRun(runID, func(run *Run) {
		switch run.Status {
		case RunStatusQueued, RunStatusWaiting:
			run.Status = RunStatusRunning
			run.Error = ""
			run.StartedAt = &startedAt
			run.CompletedAt = nil
			shouldRun = true
		case RunStatusRunning:
			gateErr = fmt.Errorf("workflow run already running")
		case RunStatusSucceeded, RunStatusFailed, RunStatusCancelled:
			shouldRun = false
		default:
			gateErr = fmt.Errorf("workflow run status %q cannot run", run.Status)
		}
	})
	if !ok {
		return fmt.Errorf("run %q not found", runID)
	}
	if gateErr != nil {
		return gateErr
	}
	if !shouldRun {
		return nil
	}
	e.store.AppendEvent(runID, RunEvent{
		Type: RunEventRunStarted,
		Payload: map[string]any{
			"workflow_id": run.WorkflowID,
		},
	})

	workflow := Normalize(run.WorkflowSnapshot)
	workflowContext := newRunExecutionContext(run)
	if cycleNodeIDs := workflowCycleNodeIDs(workflow); len(cycleNodeIDs) > 0 {
		err := fmt.Errorf("workflow graph contains cycle: %s", strings.Join(cycleNodeIDs, ", "))
		if _, markErr := e.markUnprocessedNodesSkipped(runID, err.Error(), workflowContext); markErr != nil {
			e.failRun(runID, markErr)
			return markErr
		}
		e.failRun(runID, err)
		return err
	}
	if e.maxParallel > 1 {
		paused, err := e.runNodesParallel(ctx, runID, workflow, workflowContext)
		if err != nil {
			return err
		}
		if paused {
			return nil
		}
	} else {
		for _, node := range runExecutionOrder(workflow) {
			if status, ok := e.currentNodeStatus(runID, node.ID); ok && status == RunNodeStatusWaiting {
				e.waitRun(runID, node.ID)
				return nil
			}
			if status, ok := e.currentNodeStatus(runID, node.ID); ok && shouldSkipNodeExecution(status) {
				continue
			}
			if err := ctx.Err(); err != nil {
				e.cancelRun(runID, err)
				return err
			}

			output, err := e.executeNode(ctx, runID, node, workflowContext)
			if err != nil {
				if _, ok := waitErrorFrom(err); ok {
					e.waitRun(runID, node.ID)
					return nil
				}
				if isContextCancelled(err) {
					e.cancelRun(runID, err)
					return err
				}
				e.failNode(runID, node.ID, err, workflowContext)
				e.markDownstreamSkipped(runID, workflow, node.ID, "upstream failed", workflowContext)
				e.failRun(runID, err)
				return err
			}

			if node.Type == NodeConditionIf {
				if matched, ok := outputMatched(output); ok {
					e.skipUnselectedConditionBranches(runID, workflow, node.ID, matched, workflowContext)
				}
			}
			if node.Type == NodeSwitch {
				if selected, ok := switchSelectedCase(output); ok {
					e.skipUnselectedSwitchBranches(runID, workflow, node.ID, selected, workflowContext)
				}
			}
		}
	}

	if err := e.failUnprocessedNodes(runID, workflowContext); err != nil {
		e.failRun(runID, err)
		return err
	}

	completedAt := time.Now().UTC()
	var wasCancelled bool
	if _, ok := e.store.UpdateRun(runID, func(run *Run) {
		if run.Status == RunStatusCancelled {
			wasCancelled = true
			return
		}
		run.Status = RunStatusSucceeded
		run.Error = ""
		run.CompletedAt = &completedAt
	}); !ok {
		return fmt.Errorf("run %q not found", runID)
	}
	if wasCancelled {
		return nil
	}
	e.store.AppendEvent(runID, RunEvent{
		Type: RunEventRunCompleted,
		Payload: map[string]any{
			"status": string(RunStatusSucceeded),
		},
	})
	return nil
}

// snapshotContext returns a deep copy of the shared execution context under lock
// so a node executor reads a stable view of upstream outputs even while sibling
// nodes mutate the shared context concurrently.
func (e *RunEngine) snapshotContext(workflowContext map[string]any) map[string]any {
	e.ctxMu.Lock()
	defer e.ctxMu.Unlock()
	return copyAnyMap(workflowContext)
}

// writeNodeContext merges a node's status/output into the shared context under
// lock so concurrent completions never race on the context map.
func (e *RunEngine) writeNodeContext(workflowContext map[string]any, nodeID string, status RunNodeStatus, output map[string]any) {
	e.ctxMu.Lock()
	defer e.ctxMu.Unlock()
	setNodeContext(workflowContext, nodeID, status, output)
}

type parallelNodeResult struct {
	node   Node
	output NodeOutput
	err    error
}

// runNodesParallel executes the workflow DAG with up to maxParallel nodes running
// concurrently. A single scheduler goroutine owns all graph mutation (readiness
// accounting, branch skipping, failure/wait handling) while worker goroutines run
// only executeNode, which is itself context-safe. It mirrors the sequential
// scheduler's semantics: successors unlock when a node succeeds or is skipped, a
// wait pauses the run, and the first real failure cancels the rest. The bool
// return reports whether the run paused on a waiting node.
func (e *RunEngine) runNodesParallel(ctx context.Context, runID string, wf Workflow, workflowContext map[string]any) (bool, error) {
	order := runExecutionOrder(wf)
	if len(order) == 0 {
		return false, nil
	}
	nodesByID := make(map[string]Node, len(order))
	inOrder := make(map[string]bool, len(order))
	for _, node := range order {
		nodesByID[node.ID] = node
		inOrder[node.ID] = true
	}
	remaining := make(map[string]int, len(order))
	outgoing := make(map[string][]string, len(order))
	for _, node := range order {
		remaining[node.ID] = 0
	}
	for _, edge := range wf.Edges {
		if !inOrder[edge.SourceNodeID] || !inOrder[edge.TargetNodeID] {
			continue
		}
		outgoing[edge.SourceNodeID] = append(outgoing[edge.SourceNodeID], edge.TargetNodeID)
		remaining[edge.TargetNodeID]++
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	sem := make(chan struct{}, e.maxParallel)
	results := make(chan parallelNodeResult)
	dispatched := make(map[string]bool, len(order))
	readyQueue := make([]string, 0, len(order))
	for _, node := range order {
		if remaining[node.ID] == 0 {
			readyQueue = append(readyQueue, node.ID)
		}
	}

	inFlight := 0
	paused := false
	failed := false
	var runErr error
	waitingNodeID := ""

	unlockSuccessors := func(nodeID string) {
		for _, target := range outgoing[nodeID] {
			remaining[target]--
			if remaining[target] == 0 {
				readyQueue = append(readyQueue, target)
			}
		}
	}

	// drain dispatches every currently-ready node, either inline (already-terminal
	// nodes such as branch-skipped ones) or to a worker goroutine.
	drain := func() {
		for len(readyQueue) > 0 {
			if paused || failed || runErr != nil {
				readyQueue = readyQueue[:0]
				return
			}
			nodeID := readyQueue[0]
			readyQueue = readyQueue[1:]
			if dispatched[nodeID] {
				continue
			}
			dispatched[nodeID] = true

			if status, ok := e.currentNodeStatus(runID, nodeID); ok {
				if status == RunNodeStatusWaiting {
					paused = true
					if waitingNodeID == "" {
						waitingNodeID = nodeID
					}
					continue
				}
				if shouldSkipNodeExecution(status) {
					unlockSuccessors(nodeID)
					continue
				}
			}

			node := nodesByID[nodeID]
			inFlight++
			go func() {
				sem <- struct{}{}
				defer func() { <-sem }()
				output, err := e.executeNode(runCtx, runID, node, workflowContext)
				results <- parallelNodeResult{node: node, output: output, err: err}
			}()
		}
	}

	drain()
	for inFlight > 0 {
		res := <-results
		inFlight--

		if res.err != nil {
			if _, ok := waitErrorFrom(res.err); ok {
				paused = true
				if waitingNodeID == "" {
					waitingNodeID = res.node.ID
				}
				continue
			}
			if isContextCancelled(res.err) {
				if runErr == nil {
					runErr = res.err
					cancel()
				}
				continue
			}
			if !failed {
				failed = true
				runErr = res.err
				e.failNode(runID, res.node.ID, res.err, workflowContext)
				e.markDownstreamSkipped(runID, wf, res.node.ID, "upstream failed", workflowContext)
				cancel()
			}
			continue
		}

		if res.node.Type == NodeConditionIf {
			if matched, ok := outputMatched(res.output); ok {
				e.skipUnselectedConditionBranches(runID, wf, res.node.ID, matched, workflowContext)
			}
		}
		if res.node.Type == NodeSwitch {
			if selected, ok := switchSelectedCase(res.output); ok {
				e.skipUnselectedSwitchBranches(runID, wf, res.node.ID, selected, workflowContext)
			}
		}
		unlockSuccessors(res.node.ID)
		drain()
	}

	if runErr != nil {
		if failed {
			e.failRun(runID, runErr)
			return false, runErr
		}
		e.cancelRun(runID, runErr)
		return false, runErr
	}
	if paused {
		e.waitRun(runID, waitingNodeID)
		return true, nil
	}
	return false, nil
}

func runExecutionOrder(wf Workflow) []Node {
	wf = Normalize(wf)
	if len(wf.Edges) == 0 {
		return copyWorkflowNodes(wf.Nodes)
	}

	nodesByID := make(map[string]Node, len(wf.Nodes))
	incomingRemaining := make(map[string]int, len(wf.Nodes))
	outgoing := make(map[string][]string, len(wf.Nodes))
	for _, node := range wf.Nodes {
		nodesByID[node.ID] = node
		incomingRemaining[node.ID] = 0
	}
	for _, edge := range wf.Edges {
		if _, ok := nodesByID[edge.SourceNodeID]; !ok {
			continue
		}
		if _, ok := nodesByID[edge.TargetNodeID]; !ok {
			continue
		}
		outgoing[edge.SourceNodeID] = append(outgoing[edge.SourceNodeID], edge.TargetNodeID)
		incomingRemaining[edge.TargetNodeID]++
	}

	queue := executionStartNodeIDs(wf, incomingRemaining)
	enqueued := make(map[string]bool, len(queue))
	for _, nodeID := range queue {
		enqueued[nodeID] = true
	}
	processed := map[string]bool{}
	order := []Node{}
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		if processed[nodeID] {
			continue
		}
		node, ok := nodesByID[nodeID]
		if !ok {
			continue
		}
		processed[nodeID] = true
		order = append(order, node)

		for _, targetID := range outgoing[nodeID] {
			incomingRemaining[targetID]--
			if incomingRemaining[targetID] <= 0 && !processed[targetID] && !enqueued[targetID] {
				queue = append(queue, targetID)
				enqueued[targetID] = true
			}
		}
	}
	return order
}

func executionStartNodeIDs(wf Workflow, incomingRemaining map[string]int) []string {
	starts := []string{}
	for _, node := range wf.Nodes {
		if node.Type == NodeTriggerManual {
			starts = append(starts, node.ID)
		}
	}
	if len(starts) > 0 {
		return starts
	}
	for _, node := range wf.Nodes {
		if incomingRemaining[node.ID] == 0 {
			starts = append(starts, node.ID)
		}
	}
	return starts
}

func workflowCycleNodeIDs(wf Workflow) []string {
	wf = Normalize(wf)
	nodesByID := make(map[string]bool, len(wf.Nodes))
	incomingRemaining := make(map[string]int, len(wf.Nodes))
	outgoing := make(map[string][]string, len(wf.Nodes))
	for _, node := range wf.Nodes {
		nodesByID[node.ID] = true
		incomingRemaining[node.ID] = 0
	}
	for _, edge := range wf.Edges {
		if !nodesByID[edge.SourceNodeID] || !nodesByID[edge.TargetNodeID] {
			continue
		}
		outgoing[edge.SourceNodeID] = append(outgoing[edge.SourceNodeID], edge.TargetNodeID)
		incomingRemaining[edge.TargetNodeID]++
	}

	queue := []string{}
	for _, node := range wf.Nodes {
		if incomingRemaining[node.ID] == 0 {
			queue = append(queue, node.ID)
		}
	}
	processed := map[string]bool{}
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		if processed[nodeID] {
			continue
		}
		processed[nodeID] = true
		for _, targetID := range outgoing[nodeID] {
			incomingRemaining[targetID]--
			if incomingRemaining[targetID] == 0 {
				queue = append(queue, targetID)
			}
		}
	}
	if len(processed) == len(wf.Nodes) {
		return nil
	}
	cycleNodeIDs := []string{}
	for _, node := range wf.Nodes {
		if !processed[node.ID] {
			cycleNodeIDs = append(cycleNodeIDs, node.ID)
		}
	}
	return cycleNodeIDs
}

func (e *RunEngine) currentNodeStatus(runID, nodeID string) (RunNodeStatus, bool) {
	run, ok := e.store.GetRun(runID)
	if !ok {
		return "", false
	}
	for _, node := range run.Nodes {
		if node.NodeID == nodeID {
			return node.Status, true
		}
	}
	return "", false
}

func shouldSkipNodeExecution(status RunNodeStatus) bool {
	switch status {
	case RunNodeStatusSucceeded, RunNodeStatusFailed, RunNodeStatusBlocked, RunNodeStatusSkipped, RunNodeStatusCancelled:
		return true
	default:
		return false
	}
}

func (e *RunEngine) runStatusIs(runID string, status RunStatus) bool {
	run, ok := e.store.GetRun(runID)
	return ok && run.Status == status
}

func (e *RunEngine) executeNode(ctx context.Context, runID string, node Node, workflowContext map[string]any) (NodeOutput, error) {
	// Snapshot the shared context so the executor reads a stable view of upstream
	// outputs even while sibling nodes execute concurrently, then render inputs
	// from that snapshot.
	execContext := e.snapshotContext(workflowContext)
	input := renderNodeInput(node, execContext)
	if err := validateNodeInputPorts(node, input); err != nil {
		startedAt := time.Now().UTC()
		e.store.UpdateNode(runID, node.ID, func(runNode *RunNode) {
			runNode.Status = RunNodeStatusRunning
			runNode.Input = input
			runNode.Output = nil
			runNode.Error = ""
			runNode.ExternalRef = nil
			runNode.StartedAt = &startedAt
			runNode.CompletedAt = nil
			runNode.DurationMS = 0
		})
		e.writeNodeContext(workflowContext, node.ID, RunNodeStatusRunning, nil)
		e.store.AppendEvent(runID, RunEvent{
			Type:   RunEventNodeStarted,
			NodeID: node.ID,
			Payload: map[string]any{
				"type": string(node.Type),
			},
		})
		e.store.AppendEvent(runID, RunEvent{
			Type:    RunEventNodeInput,
			NodeID:  node.ID,
			Payload: copyAnyMap(input),
		})
		return nil, err
	}
	startedAt := time.Now().UTC()
	e.store.UpdateNode(runID, node.ID, func(runNode *RunNode) {
		runNode.Status = RunNodeStatusRunning
		runNode.Input = input
		runNode.Output = nil
		runNode.Error = ""
		runNode.ExternalRef = nil
		runNode.StartedAt = &startedAt
		runNode.CompletedAt = nil
		runNode.DurationMS = 0
	})
	e.writeNodeContext(workflowContext, node.ID, RunNodeStatusRunning, nil)
	e.store.AppendEvent(runID, RunEvent{
		Type:   RunEventNodeStarted,
		NodeID: node.ID,
		Payload: map[string]any{
			"type": string(node.Type),
		},
	})
	e.store.AppendEvent(runID, RunEvent{
		Type:    RunEventNodeInput,
		NodeID:  node.ID,
		Payload: copyAnyMap(input),
	})

	sink := func(eventType string, payload map[string]any) {
		eventPayload := copyAnyMap(payload)
		e.store.AppendEvent(runID, RunEvent{
			Type:    eventType,
			NodeID:  node.ID,
			Payload: eventPayload,
		})
		if eventType != RunEventNodeLog {
			return
		}
		message := configString(eventPayload, "message")
		if message == "" {
			return
		}
		e.store.UpdateNode(runID, node.ID, func(runNode *RunNode) {
			runNode.Logs = append(runNode.Logs, message)
		})
	}

	executor, ok := e.executors[node.Type]
	if !ok || executor == nil {
		return nil, fmt.Errorf("executor for node type %q is not registered", node.Type)
	}

	maxAttempts := 1 + configInt(node.Config, "retry_max")
	if maxAttempts < 1 {
		maxAttempts = 1
	}
	retryDelaySeconds := configInt(node.Config, "retry_delay_seconds")

	var output NodeOutput
	var err error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		output, err = executor.Execute(ctx, NodeExecuteRequest{
			RunID:   runID,
			Node:    node,
			Context: execContext,
			Input:   input,
		}, sink)
		if err == nil {
			break
		}
		// Waits (human confirmation, async actions) and cancellations are not
		// retryable — surface them immediately.
		if _, isWait := waitErrorFrom(err); isWait {
			break
		}
		if isContextCancelled(err) || ctx.Err() != nil {
			break
		}
		if attempt >= maxAttempts {
			break
		}
		sink(RunEventNodeLog, map[string]any{
			"message": fmt.Sprintf("attempt %d/%d failed: %v; retrying", attempt, maxAttempts, err),
		})
		if retryDelaySeconds > 0 {
			timer := time.NewTimer(time.Duration(retryDelaySeconds) * time.Second)
			select {
			case <-ctx.Done():
				timer.Stop()
				err = ctx.Err()
				attempt = maxAttempts // stop retrying
			case <-timer.C:
			}
			timer.Stop()
		}
	}
	if err != nil {
		if waitErr, ok := waitErrorFrom(err); ok {
			if cancelErr := ctx.Err(); cancelErr != nil {
				return nil, cancelErr
			}
			if e.runStatusIs(runID, RunStatusCancelled) {
				return nil, context.Canceled
			}
			e.markNodeWaiting(runID, node.ID, waitErr, startedAt, workflowContext)
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if e.runStatusIs(runID, RunStatusCancelled) {
		return nil, context.Canceled
	}

	completedAt := time.Now().UTC()
	durationMS := completedAt.Sub(startedAt).Milliseconds()
	outputMap := map[string]any(output)
	outputRefs := e.captureNodeOutputs(ctx, runID, e.workflowIDForRun(runID), node, outputMap)
	e.store.UpdateNode(runID, node.ID, func(runNode *RunNode) {
		runNode.Status = RunNodeStatusSucceeded
		runNode.Output = copyAnyMap(outputMap)
		runNode.Error = ""
		runNode.ExternalRef = externalRefsFromOutput(output)
		runNode.OutputRefs = outputRefs
		runNode.CompletedAt = &completedAt
		runNode.DurationMS = durationMS
	})
	e.store.AppendEvent(runID, RunEvent{
		Type:    RunEventNodeOutput,
		NodeID:  node.ID,
		Payload: copyAnyMap(outputMap),
	})
	e.store.AppendEvent(runID, RunEvent{
		Type:   RunEventNodeSucceeded,
		NodeID: node.ID,
		Payload: map[string]any{
			"duration_ms": durationMS,
		},
	})
	e.writeNodeContext(workflowContext, node.ID, RunNodeStatusSucceeded, outputMap)
	return output, nil
}

func (e *RunEngine) workflowIDForRun(runID string) string {
	if e == nil || e.store == nil {
		return ""
	}
	run, ok := e.store.GetRun(runID)
	if !ok {
		return ""
	}
	return run.WorkflowID
}

func (e *RunEngine) captureNodeOutputs(ctx context.Context, runID, workflowID string, node Node, output map[string]any) []OutputRef {
	if e.capture == nil || len(node.OutputPorts) == 0 {
		return nil
	}
	refs := make([]OutputRef, 0, len(node.OutputPorts))
	for _, port := range node.OutputPorts {
		value, ok := output[port.ID]
		if !ok || inputValueEmpty(value) {
			if port.Required {
				refs = append(refs, OutputRef{PortID: port.ID, Type: port.Type, Status: OutputCaptureSkipped, Error: "output value is empty"})
			}
			continue
		}
		ref := e.capture(ctx, OutputCaptureRequest{
			RunID:      runID,
			Node:       node,
			WorkflowID: workflowID,
			Port:       port,
			Value:      value,
			Output:     copyAnyMap(output),
		})
		if ref.PortID == "" {
			ref.PortID = port.ID
		}
		if ref.Type == "" {
			ref.Type = port.Type
		}
		if ref.Status == "" {
			ref.Status = OutputCaptureSkipped
		}
		refs = append(refs, ref)
	}
	return refs
}

func waitErrorFrom(err error) (WaitError, bool) {
	if err == nil {
		return WaitError{}, false
	}
	var waitErr WaitError
	if errors.As(err, &waitErr) {
		return waitErr, true
	}
	var waitErrPtr *WaitError
	if errors.As(err, &waitErrPtr) && waitErrPtr != nil {
		return *waitErrPtr, true
	}
	return WaitError{}, false
}

func isContextCancelled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func outputMatched(output NodeOutput) (bool, bool) {
	if output == nil {
		return false, false
	}
	for _, key := range []string{"matched", "result"} {
		value, ok := output[key]
		if !ok {
			continue
		}
		matched, ok := value.(bool)
		if ok {
			return matched, true
		}
	}
	return false, false
}

func (e *RunEngine) skipUnselectedConditionBranches(runID string, wf Workflow, nodeID string, matched bool, workflowContext map[string]any) {
	const reason = "condition branch not selected"
	outgoing := workflowOutgoingNodeIDs(wf)
	selectedStarts := []string{}
	unselectedStarts := []string{}
	for _, edge := range wf.Edges {
		if edge.SourceNodeID != nodeID {
			continue
		}
		if conditionEdgeSelected(edge.Label, matched) {
			selectedStarts = append(selectedStarts, edge.TargetNodeID)
			continue
		}
		unselectedStarts = append(unselectedStarts, edge.TargetNodeID)
	}

	protected := reachableNodeIDs(outgoing, selectedStarts)
	visited := map[string]bool{}
	for _, targetID := range unselectedStarts {
		e.markBranchSkippedExcept(runID, outgoing, targetID, protected, reason, workflowContext, visited)
	}
}

func (e *RunEngine) skipUnselectedSwitchBranches(runID string, wf Workflow, nodeID string, selected string, workflowContext map[string]any) {
	const reason = "switch branch not selected"
	outgoing := workflowOutgoingNodeIDs(wf)
	selectedStarts := []string{}
	unselectedStarts := []string{}
	for _, edge := range wf.Edges {
		if edge.SourceNodeID != nodeID {
			continue
		}
		if switchEdgeSelected(edge.Label, selected) {
			selectedStarts = append(selectedStarts, edge.TargetNodeID)
			continue
		}
		unselectedStarts = append(unselectedStarts, edge.TargetNodeID)
	}

	protected := reachableNodeIDs(outgoing, selectedStarts)
	visited := map[string]bool{}
	for _, targetID := range unselectedStarts {
		e.markBranchSkippedExcept(runID, outgoing, targetID, protected, reason, workflowContext, visited)
	}
}

func workflowOutgoingNodeIDs(wf Workflow) map[string][]string {
	outgoing := make(map[string][]string, len(wf.Nodes))
	nodesByID := make(map[string]bool, len(wf.Nodes))
	for _, node := range wf.Nodes {
		nodesByID[node.ID] = true
	}
	for _, edge := range wf.Edges {
		if !nodesByID[edge.SourceNodeID] || !nodesByID[edge.TargetNodeID] {
			continue
		}
		outgoing[edge.SourceNodeID] = append(outgoing[edge.SourceNodeID], edge.TargetNodeID)
	}
	return outgoing
}

func reachableNodeIDs(outgoing map[string][]string, starts []string) map[string]bool {
	reachable := map[string]bool{}
	queue := append([]string(nil), starts...)
	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		if reachable[nodeID] {
			continue
		}
		reachable[nodeID] = true
		queue = append(queue, outgoing[nodeID]...)
	}
	return reachable
}

func (e *RunEngine) markBranchSkippedExcept(runID string, outgoing map[string][]string, nodeID string, protected map[string]bool, reason string, workflowContext map[string]any, visited map[string]bool) {
	queue := []string{nodeID}
	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]
		if visited[currentID] {
			continue
		}
		visited[currentID] = true
		if protected[currentID] {
			continue
		}
		e.markNodeSkipped(runID, currentID, reason, workflowContext)
		queue = append(queue, outgoing[currentID]...)
	}
}

func conditionEdgeSelected(label string, matched bool) bool {
	if matched {
		return conditionLabelMatchesTrue(label)
	}
	return conditionLabelMatchesFalse(label)
}

func conditionLabelMatchesTrue(label string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "", "true", "yes", "是", "通过":
		return true
	default:
		return false
	}
}

func conditionLabelMatchesFalse(label string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "false", "no", "否", "不通过":
		return true
	default:
		return false
	}
}

func (e *RunEngine) failNode(runID, nodeID string, err error, workflowContext map[string]any) {
	if err == nil {
		err = fmt.Errorf("node failed")
	}
	completedAt := time.Now().UTC()
	var output map[string]any
	e.store.UpdateNode(runID, nodeID, func(runNode *RunNode) {
		runNode.Status = RunNodeStatusFailed
		runNode.Error = err.Error()
		runNode.CompletedAt = &completedAt
		if runNode.StartedAt != nil {
			runNode.DurationMS = completedAt.Sub(*runNode.StartedAt).Milliseconds()
		}
		output = copyAnyMap(runNode.Output)
	})
	e.store.AppendEvent(runID, RunEvent{
		Type:   RunEventNodeFailed,
		NodeID: nodeID,
		Payload: map[string]any{
			"error": err.Error(),
		},
	})
	e.writeNodeContext(workflowContext, nodeID, RunNodeStatusFailed, output)
}

func (e *RunEngine) markNodeWaiting(runID, nodeID string, waitErr WaitError, startedAt time.Time, workflowContext map[string]any) {
	waitingAt := time.Now().UTC()
	outputMap := map[string]any(waitErr.Output)
	e.store.UpdateNode(runID, nodeID, func(runNode *RunNode) {
		runNode.Status = RunNodeStatusWaiting
		runNode.Output = copyAnyMap(outputMap)
		runNode.Error = ""
		runNode.ExternalRef = externalRefsFromOutput(waitErr.Output)
		if runNode.StartedAt == nil {
			runNode.StartedAt = &startedAt
		}
		runNode.CompletedAt = nil
		if runNode.StartedAt != nil {
			runNode.DurationMS = waitingAt.Sub(*runNode.StartedAt).Milliseconds()
		}
	})
	e.store.AppendEvent(runID, RunEvent{
		Type:   RunEventNodeWaiting,
		NodeID: nodeID,
		Payload: map[string]any{
			"message": waitErr.Error(),
			"output":  copyAnyMap(outputMap),
		},
	})
	e.writeNodeContext(workflowContext, nodeID, RunNodeStatusWaiting, outputMap)
}

func (e *RunEngine) markNodeSkipped(runID, nodeID, reason string, workflowContext map[string]any) {
	completedAt := time.Now().UTC()
	var skipped bool
	var output map[string]any
	e.store.UpdateNode(runID, nodeID, func(runNode *RunNode) {
		switch runNode.Status {
		case RunNodeStatusSucceeded, RunNodeStatusFailed, RunNodeStatusBlocked, RunNodeStatusSkipped, RunNodeStatusCancelled:
			return
		}
		runNode.Status = RunNodeStatusSkipped
		runNode.Error = reason
		runNode.CompletedAt = &completedAt
		output = copyAnyMap(runNode.Output)
		skipped = true
	})
	if !skipped {
		return
	}
	e.store.AppendEvent(runID, RunEvent{
		Type:   RunEventNodeSkipped,
		NodeID: nodeID,
		Payload: map[string]any{
			"reason": reason,
		},
	})
	e.writeNodeContext(workflowContext, nodeID, RunNodeStatusSkipped, output)
}

func (e *RunEngine) markDownstreamSkipped(runID string, wf Workflow, nodeID string, reason string, workflowContext map[string]any) {
	outgoing := make(map[string][]string, len(wf.Nodes))
	nodesByID := make(map[string]bool, len(wf.Nodes))
	for _, node := range wf.Nodes {
		nodesByID[node.ID] = true
	}
	for _, edge := range wf.Edges {
		if !nodesByID[edge.SourceNodeID] || !nodesByID[edge.TargetNodeID] {
			continue
		}
		outgoing[edge.SourceNodeID] = append(outgoing[edge.SourceNodeID], edge.TargetNodeID)
	}

	queue := append([]string(nil), outgoing[nodeID]...)
	visited := map[string]bool{}
	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]
		if visited[currentID] {
			continue
		}
		visited[currentID] = true
		e.markNodeSkipped(runID, currentID, reason, workflowContext)
		queue = append(queue, outgoing[currentID]...)
	}
}

func (e *RunEngine) failUnprocessedNodes(runID string, workflowContext map[string]any) error {
	const reason = "unprocessed node remained after workflow execution"
	unprocessed, err := e.markUnprocessedNodesSkipped(runID, reason, workflowContext)
	if err != nil {
		return err
	}
	if len(unprocessed) == 0 {
		return nil
	}
	return fmt.Errorf("workflow run has unprocessed nodes: %s", strings.Join(unprocessed, ", "))
}

func (e *RunEngine) markUnprocessedNodesSkipped(runID string, reason string, workflowContext map[string]any) ([]string, error) {
	run, ok := e.store.GetRun(runID)
	if !ok {
		return nil, fmt.Errorf("run %q not found", runID)
	}
	unprocessed := []string{}
	for _, node := range run.Nodes {
		if !isUnprocessedNodeStatus(node.Status) {
			continue
		}
		unprocessed = append(unprocessed, node.NodeID)
		e.markNodeSkipped(runID, node.NodeID, reason, workflowContext)
	}
	return unprocessed, nil
}

func isUnprocessedNodeStatus(status RunNodeStatus) bool {
	switch status {
	case RunNodeStatusPending, RunNodeStatusRunning, RunNodeStatusWaiting:
		return true
	default:
		return false
	}
}

func (e *RunEngine) failRun(runID string, err error) {
	if err == nil {
		err = fmt.Errorf("run failed")
	}
	completedAt := time.Now().UTC()
	var cancelled bool
	e.store.UpdateRun(runID, func(run *Run) {
		if run.Status == RunStatusCancelled {
			cancelled = true
			return
		}
		run.Status = RunStatusFailed
		run.Error = err.Error()
		run.CompletedAt = &completedAt
	})
	if cancelled {
		return
	}
	e.store.AppendEvent(runID, RunEvent{
		Type: RunEventRunFailed,
		Payload: map[string]any{
			"error": err.Error(),
		},
	})
}

func (e *RunEngine) waitRun(runID, nodeID string) {
	var cancelled bool
	e.store.UpdateRun(runID, func(run *Run) {
		if run.Status == RunStatusCancelled {
			cancelled = true
			return
		}
		run.Status = RunStatusWaiting
		run.Error = ""
		run.CompletedAt = nil
	})
	if cancelled {
		return
	}
	e.store.AppendEvent(runID, RunEvent{
		Type: RunEventRunWaiting,
		Payload: map[string]any{
			"node_id": nodeID,
			"status":  string(RunStatusWaiting),
		},
	})
}

func (e *RunEngine) cancelRun(runID string, err error) {
	completedAt := time.Now().UTC()
	statusMessage := ""
	if err != nil {
		statusMessage = err.Error()
	}
	var cancelled bool
	e.store.UpdateRun(runID, func(run *Run) {
		if run.Status == RunStatusCancelled {
			cancelled = true
			return
		}
		run.Status = RunStatusCancelled
		run.Error = statusMessage
		run.CompletedAt = &completedAt
	})
	if cancelled {
		return
	}
	e.store.AppendEvent(runID, RunEvent{
		Type: RunEventRunCancelled,
		Payload: map[string]any{
			"status": string(RunStatusCancelled),
			"reason": statusMessage,
		},
	})
}

func renderNodeInput(node Node, workflowContext map[string]any) map[string]any {
	return renderAnyMap(copyAnyMap(node.Config), workflowContext)
}

func validateNodeInputPorts(node Node, input map[string]any) error {
	for _, port := range node.InputPorts {
		if !port.Required {
			continue
		}
		value, ok := input[port.ID]
		if !ok || inputValueEmpty(value) {
			return fmt.Errorf("node %q required input %q is missing", node.ID, port.ID)
		}
	}
	return nil
}

func inputValueEmpty(value any) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []any:
		return len(typed) == 0
	case map[string]any:
		return len(typed) == 0
	default:
		return false
	}
}

func renderAnyMap(values map[string]any, workflowContext map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	rendered := make(map[string]any, len(values))
	for key, value := range values {
		rendered[key] = renderAnyValue(value, workflowContext)
	}
	return rendered
}

func renderAnyValue(value any, workflowContext map[string]any) any {
	switch typed := value.(type) {
	case string:
		return renderWorkflowTemplate(typed, workflowContext)
	case map[string]any:
		return renderAnyMap(typed, workflowContext)
	case []any:
		rendered := make([]any, len(typed))
		for index, item := range typed {
			rendered[index] = renderAnyValue(item, workflowContext)
		}
		return rendered
	case []map[string]any:
		rendered := make([]map[string]any, len(typed))
		for index, item := range typed {
			rendered[index] = renderAnyMap(item, workflowContext)
		}
		return rendered
	default:
		return typed
	}
}

func renderWorkflowTemplate(template string, workflowContext map[string]any) string {
	if !strings.Contains(template, "{{") {
		return template
	}

	var rendered strings.Builder
	remaining := template
	for {
		start := strings.Index(remaining, "{{")
		if start < 0 {
			rendered.WriteString(remaining)
			break
		}
		rendered.WriteString(remaining[:start])
		remaining = remaining[start+2:]
		end := strings.Index(remaining, "}}")
		if end < 0 {
			rendered.WriteString("{{")
			rendered.WriteString(remaining)
			break
		}
		path := strings.TrimSpace(remaining[:end])
		if value, ok := workflowContextValue(workflowContext, path); ok {
			rendered.WriteString(fmt.Sprint(value))
		}
		remaining = remaining[end+2:]
	}
	return rendered.String()
}

func newRunExecutionContext(run Run) map[string]any {
	workflowContext := map[string]any{
		"run": map[string]any{
			"id":      run.ID,
			"trigger": string(run.Trigger),
		},
		"workflow": map[string]any{
			"id": run.WorkflowID,
		},
		"input": copyAnyMap(run.Input),
		"nodes": map[string]any{},
	}
	for _, node := range run.Nodes {
		setNodeContext(workflowContext, node.NodeID, node.Status, node.Output)
	}
	return workflowContext
}

func setNodeContext(workflowContext map[string]any, nodeID string, status RunNodeStatus, output map[string]any) {
	nodes, ok := workflowContext["nodes"].(map[string]any)
	if !ok {
		nodes = map[string]any{}
		workflowContext["nodes"] = nodes
	}
	nodes[nodeID] = map[string]any{
		"status": string(status),
		"output": copyAnyMap(output),
	}
}

func workflowContextValue(workflowContext map[string]any, path string) (any, bool) {
	if workflowContext == nil || strings.TrimSpace(path) == "" {
		return nil, false
	}
	var current any = workflowContext
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			return nil, false
		}
		switch typed := current.(type) {
		case map[string]any:
			value, ok := typed[part]
			if !ok {
				return nil, false
			}
			current = value
		case map[string]string:
			value, ok := typed[part]
			if !ok {
				return nil, false
			}
			current = value
		default:
			return nil, false
		}
	}
	return current, true
}

func externalRefsFromOutput(output NodeOutput) map[string]string {
	if output == nil {
		return nil
	}
	refs := map[string]string{}
	for _, key := range []string{"external_ref", "external_refs"} {
		value, ok := output[key]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case map[string]string:
			for refKey, refValue := range typed {
				if strings.TrimSpace(refValue) != "" {
					refs[refKey] = refValue
				}
			}
		case map[string]any:
			for refKey, refValue := range typed {
				text, ok := refValue.(string)
				if !ok || strings.TrimSpace(text) == "" {
					continue
				}
				refs[refKey] = text
			}
		}
	}
	for _, key := range []string{"research_run_id", "agent_session_id", "task_id"} {
		if value, ok := outputString(output[key]); ok {
			refs[key] = value
		}
	}
	if value, ok := outputString(output["session_id"]); ok {
		if _, exists := refs["agent_session_id"]; !exists {
			refs["agent_session_id"] = value
		}
	}
	if len(refs) == 0 {
		return nil
	}
	return refs
}

func outputString(value any) (string, bool) {
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	return text, true
}
