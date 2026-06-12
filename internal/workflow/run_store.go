package workflow

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

type RunStore struct {
	mu                 sync.RWMutex
	notifyMu           sync.Mutex
	notifyCond         *sync.Cond
	counter            atomic.Uint64
	changeSequence     uint64
	nextChangeSequence uint64
	runs               map[string]*Run
	onChange           func(Run)
}

type RunStoreOptions struct {
	InitialRuns []Run
	OnChange    func(Run)
}

type runStoreChange struct {
	run      Run
	sequence uint64
	ok       bool
}

func NewRunStore(options ...RunStoreOptions) *RunStore {
	store := &RunStore{
		runs:               map[string]*Run{},
		nextChangeSequence: 1,
	}
	store.notifyCond = sync.NewCond(&store.notifyMu)
	for _, option := range options {
		if option.OnChange != nil {
			store.onChange = option.OnChange
		}
		for _, run := range option.InitialRuns {
			if run.ID == "" {
				continue
			}
			copied := copyRun(run)
			store.runs[copied.ID] = &copied
		}
	}
	store.counter.Store(uint64(len(store.runs)))
	return store
}

func (s *RunStore) persistLocked(run *Run) runStoreChange {
	if s.onChange == nil || run == nil {
		return runStoreChange{}
	}
	s.changeSequence++
	return runStoreChange{
		run:      copyRun(*run),
		sequence: s.changeSequence,
		ok:       true,
	}
}

func (s *RunStore) notifyChange(change runStoreChange) {
	if !change.ok || s.onChange == nil {
		return
	}
	s.notifyMu.Lock()
	if s.notifyCond == nil {
		s.notifyCond = sync.NewCond(&s.notifyMu)
	}
	if s.nextChangeSequence == 0 {
		s.nextChangeSequence = 1
	}
	for change.sequence != s.nextChangeSequence {
		s.notifyCond.Wait()
	}
	defer func() {
		s.nextChangeSequence++
		s.notifyCond.Broadcast()
		s.notifyMu.Unlock()
	}()
	s.onChange(change.run)
}

func (s *RunStore) CreateRun(req CreateRunRequest) Run {
	workflow := Normalize(req.Workflow)
	trigger := req.Trigger
	if trigger == "" {
		trigger = RunTriggerManual
	}
	createdAt := req.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	runID := s.nextRunID(createdAt)
	run := &Run{
		ID:               runID,
		WorkflowID:       workflow.ID,
		WorkflowSnapshot: copyWorkflow(workflow),
		Status:           RunStatusQueued,
		Trigger:          trigger,
		Input:            copyAnyMap(req.Input),
		Nodes:            makeRunNodes(runID, workflow.Nodes),
		CreatedAt:        createdAt,
	}

	s.mu.Lock()

	if s.runs == nil {
		s.runs = map[string]*Run{}
	}
	s.runs[run.ID] = run
	changed := s.persistLocked(run)
	result := copyRun(*run)
	s.mu.Unlock()
	s.notifyChange(changed)
	return result
}

func (s *RunStore) GetRun(id string) (Run, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	run, ok := s.runs[id]
	if !ok {
		return Run{}, false
	}
	return copyRun(*run), true
}

func (s *RunStore) ListRunsForWorkflow(workflowID string) []Run {
	s.mu.RLock()
	defer s.mu.RUnlock()

	runs := make([]Run, 0)
	for _, run := range s.runs {
		if run.WorkflowID == workflowID {
			runs = append(runs, copyRun(*run))
		}
	}
	sort.Slice(runs, func(i, j int) bool {
		if runs[i].CreatedAt.Equal(runs[j].CreatedAt) {
			return runs[i].ID > runs[j].ID
		}
		return runs[i].CreatedAt.After(runs[j].CreatedAt)
	})
	return runs
}

func (s *RunStore) AppendEvent(runID string, event RunEvent) RunEvent {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return RunEvent{}
	}
	event.RunID = runID
	event.Sequence = uint64(len(run.Events) + 1)
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}
	event = copyRunEvent(event)
	run.Events = append(run.Events, event)
	changed := s.persistLocked(run)
	result := copyRunEvent(event)
	s.mu.Unlock()
	s.notifyChange(changed)
	return result
}

func (s *RunStore) EventsAfter(runID string, after uint64) ([]RunEvent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	run, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	events := make([]RunEvent, 0)
	for _, event := range run.Events {
		if event.Sequence > after {
			events = append(events, copyRunEvent(event))
		}
	}
	return events, true
}

func (s *RunStore) UpdateRun(runID string, update func(*Run)) (Run, bool) {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return Run{}, false
	}
	updated := copyRun(*run)
	if update != nil {
		update(&updated)
	}
	*run = copyRun(updated)
	changed := s.persistLocked(run)
	result := copyRun(*run)
	s.mu.Unlock()
	s.notifyChange(changed)
	return result, true
}

func (s *RunStore) UpdateNode(runID, nodeID string, update func(*RunNode)) (RunNode, bool) {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return RunNode{}, false
	}
	for index := range run.Nodes {
		if run.Nodes[index].NodeID != nodeID {
			continue
		}
		updated := copyRunNode(run.Nodes[index])
		if update != nil {
			update(&updated)
		}
		run.Nodes[index] = copyRunNode(updated)
		changed := s.persistLocked(run)
		result := copyRunNode(run.Nodes[index])
		s.mu.Unlock()
		s.notifyChange(changed)
		return result, true
	}
	s.mu.Unlock()
	return RunNode{}, false
}

func (s *RunStore) ClaimWaitingNode(runID, nodeID string, claimedAt time.Time) (RunNode, bool) {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok || run.Status != RunStatusWaiting {
		s.mu.Unlock()
		return RunNode{}, false
	}
	for index := range run.Nodes {
		if run.Nodes[index].NodeID != nodeID {
			continue
		}
		if run.Nodes[index].Status != RunNodeStatusWaiting {
			s.mu.Unlock()
			return RunNode{}, false
		}
		run.Nodes[index].Status = RunNodeStatusRunning
		run.Nodes[index].Error = ""
		if run.Nodes[index].StartedAt == nil {
			run.Nodes[index].StartedAt = &claimedAt
		}
		run.Nodes[index].CompletedAt = nil
		run.Nodes[index].DurationMS = 0
		changed := s.persistLocked(run)
		result := copyRunNode(run.Nodes[index])
		s.mu.Unlock()
		s.notifyChange(changed)
		return result, true
	}
	s.mu.Unlock()
	return RunNode{}, false
}

func (s *RunStore) RestoreClaimedNodeWaiting(runID, nodeID string, output map[string]any, errorMessage string) (RunNode, bool) {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return RunNode{}, false
	}
	for index := range run.Nodes {
		if run.Nodes[index].NodeID != nodeID {
			continue
		}
		if run.Nodes[index].Status != RunNodeStatusRunning {
			s.mu.Unlock()
			return RunNode{}, false
		}
		run.Nodes[index].Status = RunNodeStatusWaiting
		run.Nodes[index].Output = copyAnyMap(output)
		run.Nodes[index].Error = errorMessage
		run.Nodes[index].CompletedAt = nil
		run.Nodes[index].DurationMS = 0
		changed := s.persistLocked(run)
		result := copyRunNode(run.Nodes[index])
		s.mu.Unlock()
		s.notifyChange(changed)
		return result, true
	}
	s.mu.Unlock()
	return RunNode{}, false
}

func (s *RunStore) CompleteClaimedNode(runID, nodeID string, output map[string]any, completedAt time.Time) (Run, RunNode, bool) {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok || run.Status != RunStatusWaiting {
		s.mu.Unlock()
		return Run{}, RunNode{}, false
	}
	for index := range run.Nodes {
		if run.Nodes[index].NodeID != nodeID {
			continue
		}
		if run.Nodes[index].Status != RunNodeStatusRunning {
			s.mu.Unlock()
			return Run{}, RunNode{}, false
		}
		run.Nodes[index].Status = RunNodeStatusSucceeded
		run.Nodes[index].Output = copyAnyMap(output)
		run.Nodes[index].Error = ""
		run.Nodes[index].CompletedAt = &completedAt
		if run.Nodes[index].StartedAt != nil {
			run.Nodes[index].DurationMS = completedAt.Sub(*run.Nodes[index].StartedAt).Milliseconds()
		}
		run.Status = RunStatusQueued
		run.Error = ""
		run.CompletedAt = nil
		changed := s.persistLocked(run)
		resultRun := copyRun(*run)
		resultNode := copyRunNode(run.Nodes[index])
		s.mu.Unlock()
		s.notifyChange(changed)
		return resultRun, resultNode, true
	}
	s.mu.Unlock()
	return Run{}, RunNode{}, false
}

func (s *RunStore) ResetNodeAndDownstream(runID, nodeID string) (Run, bool) {
	s.mu.Lock()

	run, ok := s.runs[runID]
	if !ok {
		s.mu.Unlock()
		return Run{}, false
	}
	resetIDs := downstreamNodeIDs(run.WorkflowSnapshot, nodeID)
	resetIDs[nodeID] = true

	found := false
	for index := range run.Nodes {
		if run.Nodes[index].NodeID == nodeID {
			found = true
		}
		if !resetIDs[run.Nodes[index].NodeID] {
			continue
		}
		run.Nodes[index].Status = RunNodeStatusPending
		run.Nodes[index].Input = nil
		run.Nodes[index].Output = nil
		run.Nodes[index].Logs = nil
		run.Nodes[index].Error = ""
		run.Nodes[index].ExternalRef = nil
		run.Nodes[index].OutputRefs = nil
		run.Nodes[index].StartedAt = nil
		run.Nodes[index].CompletedAt = nil
		run.Nodes[index].DurationMS = 0
	}
	if !found {
		s.mu.Unlock()
		return Run{}, false
	}
	run.Status = RunStatusQueued
	run.Error = ""
	run.CompletedAt = nil
	changed := s.persistLocked(run)
	result := copyRun(*run)
	s.mu.Unlock()
	s.notifyChange(changed)
	return result, true
}

func downstreamNodeIDs(wf Workflow, nodeID string) map[string]bool {
	wf = Normalize(wf)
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

	downstream := map[string]bool{}
	queue := append([]string(nil), outgoing[nodeID]...)
	for len(queue) > 0 {
		currentID := queue[0]
		queue = queue[1:]
		if downstream[currentID] {
			continue
		}
		downstream[currentID] = true
		queue = append(queue, outgoing[currentID]...)
	}
	return downstream
}

func (s *RunStore) nextRunID(createdAt time.Time) string {
	counter := s.counter.Add(1)
	return fmt.Sprintf("workflow-run-%d-%d", createdAt.UnixNano(), counter)
}

func makeRunNodes(runID string, nodes []Node) []RunNode {
	if nodes == nil {
		return nil
	}
	runNodes := make([]RunNode, len(nodes))
	for index, node := range nodes {
		runNodes[index] = RunNode{
			RunID:  runID,
			NodeID: node.ID,
			Title:  node.Title,
			Type:   node.Type,
			Status: RunNodeStatusPending,
		}
	}
	return runNodes
}

func copyRun(run Run) Run {
	run.WorkflowSnapshot = copyWorkflow(run.WorkflowSnapshot)
	run.Input = copyAnyMap(run.Input)
	run.Nodes = copyRunNodes(run.Nodes)
	run.Events = copyRunEvents(run.Events)
	run.StartedAt = copyTimePtr(run.StartedAt)
	run.CompletedAt = copyTimePtr(run.CompletedAt)
	return run
}

func copyWorkflow(workflow Workflow) Workflow {
	workflow.Nodes = copyWorkflowNodes(workflow.Nodes)
	workflow.Edges = copyEdges(workflow.Edges)
	return workflow
}

func copyWorkflowNodes(nodes []Node) []Node {
	if nodes == nil {
		return nil
	}
	copied := make([]Node, len(nodes))
	for index, node := range nodes {
		copied[index] = node
		copied[index].Config = copyAnyMap(node.Config)
		copied[index].InputPorts = copyPorts(node.InputPorts)
		copied[index].OutputPorts = copyPorts(node.OutputPorts)
	}
	return copied
}

func copyRunNodes(nodes []RunNode) []RunNode {
	if nodes == nil {
		return nil
	}
	copied := make([]RunNode, len(nodes))
	for index, node := range nodes {
		copied[index] = copyRunNode(node)
	}
	return copied
}

func copyRunNode(node RunNode) RunNode {
	node.Input = copyAnyMap(node.Input)
	node.Output = copyAnyMap(node.Output)
	node.ExternalRef = copyStringMap(node.ExternalRef)
	node.OutputRefs = copyOutputRefs(node.OutputRefs)
	node.Logs = copyStringSlice(node.Logs)
	node.StartedAt = copyTimePtr(node.StartedAt)
	node.CompletedAt = copyTimePtr(node.CompletedAt)
	return node
}

func copyOutputRefs(refs []OutputRef) []OutputRef {
	if refs == nil {
		return nil
	}
	copied := make([]OutputRef, len(refs))
	copy(copied, refs)
	return copied
}

func copyRunEvents(events []RunEvent) []RunEvent {
	if events == nil {
		return nil
	}
	copied := make([]RunEvent, len(events))
	for index, event := range events {
		copied[index] = copyRunEvent(event)
	}
	return copied
}

func copyRunEvent(event RunEvent) RunEvent {
	event.Payload = copyAnyMap(event.Payload)
	return event
}

func copyAnyMap(values map[string]any) map[string]any {
	if values == nil {
		return nil
	}
	copied := make(map[string]any, len(values))
	for key, value := range values {
		copied[key] = copyJSONValue(value)
	}
	return copied
}

func copyJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return copyAnyMap(typed)
	case []any:
		return copyAnySlice(typed)
	case []map[string]any:
		copied := make([]map[string]any, len(typed))
		for index, item := range typed {
			copied[index] = copyAnyMap(item)
		}
		return copied
	case map[string]string:
		return copyStringMap(typed)
	case []string:
		return copyStringSlice(typed)
	default:
		return value
	}
}

func copyAnySlice(values []any) []any {
	if values == nil {
		return nil
	}
	copied := make([]any, len(values))
	for index, value := range values {
		copied[index] = copyJSONValue(value)
	}
	return copied
}

func copyStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}

func copyStringSlice(values []string) []string {
	if values == nil {
		return nil
	}
	copied := make([]string, len(values))
	copy(copied, values)
	return copied
}

func copyTimePtr(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}
