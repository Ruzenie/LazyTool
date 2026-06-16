package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func (s *Server) workflowExecutorRegistry() workflow.ExecutorRegistry {
	return workflow.ExecutorRegistry{
		workflow.NodeOutputNotify: workflow.NewNotifyExecutor(func(message string, level string) error {
			if s != nil && s.bus != nil {
				s.bus.Publish(core.Event{
					Type: "workflow.notify",
					Payload: map[string]any{
						"message": message,
						"level":   level,
					},
				})
			}
			return nil
		}),
		workflow.NodeSearchStep:       workflow.NodeExecutorFunc(s.executeWorkflowSearchNode),
		workflow.NodeAgentStep:        workflow.NodeExecutorFunc(s.executeWorkflowAgentNode),
		workflow.NodeHumanConfirm:     workflow.NewHumanConfirmExecutor(),
		workflow.NodeAutomationAction: workflow.NodeExecutorFunc(s.executeWorkflowAutomationNode),
		workflow.NodeHTTPRequest:      workflow.NewHTTPRequestExecutor(nil),
		workflow.NodeLLM:              workflow.NodeExecutorFunc(s.executeWorkflowLLMNode),
		workflow.NodeWorkflowCall:     workflow.NodeExecutorFunc(s.executeWorkflowCallNode),
		workflow.NodeForEach:          workflow.NodeExecutorFunc(s.executeWorkflowForEachNode),
	}
}

// ensureExecutorReady is the common precondition for workflow node executors:
// the run context must be live and the server wired up.
func (s *Server) ensureExecutorReady(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s == nil {
		return errString("server is not configured")
	}
	return nil
}

func (s *Server) executeWorkflowAutomationNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := s.ensureExecutorReady(ctx); err != nil {
		return nil, err
	}

	capability := firstNonEmpty(workflowNodeConfigString(req, "capability"), workflowNodeConfigString(req, "internal_action"))
	if capability == "" {
		return nil, errString("capability is required")
	}
	target := workflowNodeConfigString(req, "target")
	deviceID := firstNonEmpty(workflowNodeConfigString(req, "device_id"), workflowNodeConfigString(req, "device"))
	if deviceID == "" {
		deviceID = "local-mac"
	}

	intent := automation.Intent{
		Capability: capability,
		Target:     target,
		DeviceID:   deviceID,
		Parameters: workflowAutomationParameters(req.Input),
	}
	preview, err := s.PreviewAutomationAction(ctx, intent)
	if err != nil {
		return nil, err
	}
	emitNodeLog(emit, "created automation preview "+preview.ID, map[string]any{
		"preview_id": preview.ID,
	})

	output := workflow.NodeOutput{
		"preview_id":            preview.ID,
		"capability":            firstNonEmpty(preview.Action, capability),
		"target":                firstNonEmpty(preview.Target, target),
		"risk":                  string(preview.Risk),
		"summary":               preview.Summary,
		"requires_confirmation": preview.RequiresConfirmation,
	}
	if preview.RequiresConfirmation {
		return nil, workflow.WaitError{
			Message: firstNonEmpty(preview.Summary, "automation action requires confirmation"),
			Output:  output,
		}
	}

	receipt, toolErr, err := s.RunAutomation(ctx, automation.ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if toolErr != nil {
		return nil, toolErr
	}
	if err != nil {
		return nil, err
	}
	output["executed"] = receipt.Status == "success"
	output["receipt_id"] = receipt.ID
	output["result_message"] = receipt.Summary
	output["error"] = receipt.Error
	return output, nil
}

func (s *Server) executeWorkflowSearchNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := s.ensureExecutorReady(ctx); err != nil {
		return nil, err
	}
	capability := workflowNodeConfigString(req, "capability")
	if capability != "search.web" {
		if capability == "" {
			return nil, errString("search capability is required")
		}
		return nil, fmt.Errorf("unsupported search capability %q", capability)
	}
	query := workflowNodeConfigString(req, "query")
	if query == "" {
		return nil, errString("query is required")
	}

	provider := workflowNodeConfigString(req, "provider")
	model := workflowNodeConfigString(req, "model")
	created, err := s.CreateResearchRun(ctx, researchrun.CreateRequest{Query: query, Provider: provider, Model: model})
	if err != nil {
		return nil, err
	}
	researchRunID := created.RunID
	researchTerminal := false
	defer func() {
		if !researchTerminal && ctx.Err() != nil {
			s.CancelResearchRun(researchRunID)
		}
	}()
	emitNodeLog(emit, "created research run "+researchRunID, map[string]any{
		"research_run_id": researchRunID,
	})

	var after uint64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		events, ok := s.WaitResearchRunEvents(ctx, researchRunID, after)
		if !ok {
			return nil, fmt.Errorf("research run %q not found", researchRunID)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(events) == 0 {
			return nil, researchRunTerminalStatusError(s, researchRunID)
		}
		for _, event := range events {
			if event.Sequence > after {
				after = event.Sequence
			}
			if message := workflowResearchProgressMessage(event); message != "" {
				emitNodeLog(emit, message, map[string]any{
					"research_run_id": researchRunID,
					"research_event":  event.Type,
				})
			}
			switch event.Type {
			case "research.done":
				researchTerminal = true
				return researchDoneWorkflowOutput(researchRunID, query, event.Payload, s), nil
			case "research.cancelled":
				researchTerminal = true
				return nil, fmt.Errorf("research run %q cancelled: %s", researchRunID, firstNonEmpty(payloadString(event.Payload, "summary"), "cancelled"))
			case "research.error":
				researchTerminal = true
				return nil, fmt.Errorf("research run %q failed: %s", researchRunID, firstNonEmpty(payloadString(event.Payload, "error"), payloadString(event.Payload, "summary"), "research error"))
			}
		}
	}
}

func researchRunTerminalStatusError(s *Server, researchRunID string) error {
	run, ok := s.GetResearchRun(researchRunID)
	if !ok {
		return fmt.Errorf("research run %q not found", researchRunID)
	}
	switch run.Status {
	case researchrun.StatusCompleted:
		return fmt.Errorf("research run %q completed without research.done event", researchRunID)
	case researchrun.StatusCancelled:
		return fmt.Errorf("research run %q cancelled without research.cancelled event", researchRunID)
	case researchrun.StatusError:
		return fmt.Errorf("research run %q failed without research.error event", researchRunID)
	default:
		return fmt.Errorf("research run %q finished without terminal event (status %q)", researchRunID, run.Status)
	}
}

func researchDoneWorkflowOutput(researchRunID string, query string, payload map[string]any, s *Server) workflow.NodeOutput {
	evidence := payloadValue(payload, "evidence")
	stats := payloadValue(payload, "stats")
	summary := payloadString(payload, "summary")
	if (summary == "" || stats == nil) && s != nil {
		if run, ok := s.GetResearchRun(researchRunID); ok {
			if summary == "" {
				summary = run.Summary
			}
			if stats == nil {
				stats = researchStatsPayload(run.Stats)
			}
		}
	}
	return workflow.NodeOutput{
		"research_run_id": researchRunID,
		"query":           query,
		"answer":          payloadString(payload, "answer"),
		"summary":         summary,
		"evidence":        evidence,
		"citations":       evidence,
		"stats":           stats,
	}
}

func workflowResearchProgressMessage(event researchrun.Event) string {
	switch event.Type {
	case "research.query.started":
		query := payloadString(event.Payload, "query")
		if query == "" {
			return "research query started"
		}
		return "research query started: " + query
	case "research.evidence.accepted":
		title := payloadString(event.Payload, "title")
		if title == "" {
			title = payloadString(event.Payload, "url")
		}
		if title == "" {
			return "research evidence accepted"
		}
		return "research evidence accepted: " + title
	default:
		return ""
	}
}

func (s *Server) executeWorkflowAgentNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := s.ensureExecutorReady(ctx); err != nil {
		return nil, err
	}
	if s.agentSessions == nil {
		return nil, errString("agent session manager is not configured")
	}
	executor := workflowNodeConfigString(req, "executor")
	if executor == "" {
		return nil, errString("executor is required")
	}
	prompt := workflowNodeConfigString(req, "prompt")
	if prompt == "" {
		return nil, errString("prompt is required")
	}
	workdir := workflowNodeConfigString(req, "workdir")

	session, err := s.StartAgentSessionSnapshot(agenthost.StartRequest{
		Executor: executor,
		Prompt:   prompt,
		Workdir:  workdir,
		Mode:     agenthost.ModeHeadless,
	})
	if err != nil {
		return nil, err
	}
	emitNodeLog(emit, "created agent session "+session.ID, map[string]any{
		"agent_session_id": session.ID,
	})

	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		snapshot, ok, err := s.GetAgentSessionSnapshot(session.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("agent session %q not found", session.ID)
		}
		switch snapshot.Status {
		case agenthost.StatusCompleted:
			transcript := snapshot.Transcript
			if strings.TrimSpace(transcript) == "" {
				transcript = buildSessionTranscript(snapshot)
			}
			return workflow.NodeOutput{
				"agent_session_id": snapshot.ID,
				"executor":         snapshot.Executor,
				"status":           string(snapshot.Status),
				"result":           lastAgentResultText(snapshot),
				"transcript":       transcript,
				"messages":         snapshot.Messages,
			}, nil
		case agenthost.StatusFailed:
			return nil, fmt.Errorf("agent session %q failed: %s", snapshot.ID, firstNonEmpty(snapshot.Error, "agent session failed"))
		case agenthost.StatusCancelled:
			return nil, fmt.Errorf("agent session %q cancelled", snapshot.ID)
		}

		select {
		case <-ctx.Done():
			_, _ = s.StopAgentSessionSnapshot(session.ID)
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Server) executeWorkflowLLMNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil || s.llmClient == nil {
		return nil, errString("llm client is not configured")
	}

	prompt := workflowNodeConfigString(req, "prompt")
	if prompt == "" {
		return nil, errString("prompt is required")
	}
	system := workflowNodeConfigString(req, "system")
	provider := workflowNodeConfigString(req, "provider")
	model := workflowNodeConfigString(req, "model")

	// Fall back to the configured default agent provider/model when the node
	// does not pin its own.
	s.cfgMu.RLock()
	cfg := s.cfg
	s.cfgMu.RUnlock()
	if provider == "" && cfg != nil {
		if name, _, defaultModel := configuredAgentProvider(cfg.Agent, cfg.Providers); name != "" {
			provider = name
			if model == "" {
				model = defaultModel
			}
		}
	}
	if provider == "" {
		return nil, errString("provider is required (configure a default agent provider or set one on the node)")
	}

	maxTokens := 800
	if n := workflowNodeConfigInt(req, "max_tokens"); n > 0 {
		maxTokens = n
	}

	emitNodeLog(emit, fmt.Sprintf("calling %s/%s", provider, firstNonEmpty(model, "default")), map[string]any{
		"provider": provider,
		"model":    model,
	})

	images, err := parseWorkflowImages(req)
	if err != nil {
		return nil, fmt.Errorf("invalid images: %w", err)
	}

	var text string
	if len(images) > 0 {
		emitNodeLog(emit, fmt.Sprintf("received %d image(s)", len(images)), map[string]any{
			"provider": provider,
			"model":    model,
		})
		if s.llmClient.IsMultimodal(provider) {
			text, err = s.llmClient.ChatWithImages(ctx, provider, model, system, prompt, maxTokens, images)
		} else {
			if s.screenCaptureAdapter == nil {
				return nil, errString("images require OCR but screen capture adapter is not configured")
			}
			var ocrParts []string
			for i, img := range images {
				ocrText, ocrErr := s.screenCaptureAdapter.RecognizeImage(ctx, img.Data, []string{"zh-Hans", "en-US"})
				if ocrErr != nil {
					return nil, fmt.Errorf("OCR failed for image %d: %w", i+1, ocrErr)
				}
				ocrParts = append(ocrParts, fmt.Sprintf("[Image %d OCR text]\n%s", i+1, ocrText))
			}
			augmentedPrompt := prompt
			if len(ocrParts) > 0 {
				augmentedPrompt = augmentedPrompt + "\n\n" + strings.Join(ocrParts, "\n\n")
			}
			text, err = s.llmClient.Chat(ctx, provider, model, system, augmentedPrompt, maxTokens)
		}
	} else {
		text, err = s.llmClient.Chat(ctx, provider, model, system, prompt, maxTokens)
	}
	if err != nil {
		return nil, err
	}
	return workflow.NodeOutput{
		"text":     text,
		"content":  text,
		"answer":   text,
		"provider": provider,
		"model":    model,
	}, nil
}

func parseWorkflowImages(req workflow.NodeExecuteRequest) ([]discussion.ImageContent, error) {
	var rawImages []any
	if req.Input != nil {
		if v, ok := req.Input["images"]; ok {
			rawImages = toSliceAny(v)
		}
	}
	if len(rawImages) == 0 && req.Node.Config != nil {
		if v, ok := req.Node.Config["images"]; ok {
			rawImages = toSliceAny(v)
		}
	}
	if len(rawImages) == 0 {
		return nil, nil
	}

	var images []discussion.ImageContent
	for _, raw := range rawImages {
		img, err := parseWorkflowImage(raw)
		if err != nil {
			return nil, err
		}
		images = append(images, img)
	}
	return images, nil
}

func toSliceAny(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		out := make([]any, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	default:
		return nil
	}
}

func parseWorkflowImage(raw any) (discussion.ImageContent, error) {
	switch v := raw.(type) {
	case string:
		mime := "image/png"
		data := v
		if strings.HasPrefix(v, "data:") {
			comma := strings.Index(v, ",")
			if comma == -1 {
				return discussion.ImageContent{}, fmt.Errorf("invalid data URL")
			}
			header := v[:comma]
			data = v[comma+1:]
			if idx := strings.Index(header, ";"); idx != -1 {
				mime = strings.TrimPrefix(header[:idx], "data:")
			} else {
				mime = strings.TrimPrefix(header, "data:")
			}
		}
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return discussion.ImageContent{}, fmt.Errorf("invalid base64 image: %w", err)
		}
		return discussion.ImageContent{MIMEType: mime, Data: decoded}, nil
	case map[string]any:
		data := ""
		if d, ok := v["data"].(string); ok {
			data = d
		}
		if data == "" {
			if d, ok := v["image"].(string); ok {
				data = d
			}
		}
		mime := "image/png"
		if m, ok := v["mime_type"].(string); ok && m != "" {
			mime = m
		}
		if m, ok := v["mimeType"].(string); ok && m != "" {
			mime = m
		}
		if data == "" {
			return discussion.ImageContent{}, fmt.Errorf("image entry missing data")
		}
		decoded, err := base64.StdEncoding.DecodeString(data)
		if err != nil {
			return discussion.ImageContent{}, fmt.Errorf("invalid base64 image: %w", err)
		}
		return discussion.ImageContent{MIMEType: mime, Data: decoded}, nil
	default:
		return discussion.ImageContent{}, fmt.Errorf("unsupported image entry type %T", raw)
	}
}

func (s *Server) executeWorkflowCallNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := s.ensureExecutorReady(ctx); err != nil {
		return nil, err
	}
	targetWorkflowID := workflowNodeConfigString(req, "workflow_id")
	if targetWorkflowID == "" {
		return nil, errString("workflow_id is required")
	}
	currentWorkflowID := workflowContextString(req.Context, "workflow.id")
	callStack := workflowCallStack(req.Context, currentWorkflowID)
	if workflowCallStackContains(callStack, targetWorkflowID) {
		return nil, fmt.Errorf("workflow call cycle detected: %s -> %s", strings.Join(callStack, " -> "), targetWorkflowID)
	}
	wf, ok, err := s.GetWorkflow(ctx, targetWorkflowID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("workflow %q not found", targetWorkflowID)
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return nil, err
	}
	childInput := workflowCallChildInput(req.Context, append(callStack, targetWorkflowID))
	childRun := store.CreateRun(workflow.CreateRunRequest{Workflow: wf, Trigger: workflow.RunTriggerSubWorkflow, Input: childInput})
	store.AppendEvent(childRun.ID, workflow.RunEvent{Type: workflow.RunEventRunQueued, Payload: map[string]any{
		"workflow_id":    targetWorkflowID,
		"parent_run_id":  req.RunID,
		"parent_node_id": req.Node.ID,
	}})
	emitNodeLog(emit, "created child workflow run "+childRun.ID, map[string]any{"child_run_id": childRun.ID})
	engine := s.newWorkflowRunEngine(store)
	if err := engine.Run(ctx, childRun.ID); err != nil {
		if snapshot, ok := store.GetRun(childRun.ID); ok {
			return nil, fmt.Errorf("child workflow %q failed with status %q: %s", targetWorkflowID, snapshot.Status, firstNonEmpty(snapshot.Error, err.Error()))
		}
		return nil, err
	}
	snapshot, ok := store.GetRun(childRun.ID)
	if !ok {
		return nil, fmt.Errorf("child workflow run %q not found", childRun.ID)
	}
	return workflow.NodeOutput{
		"child_run_id": childRun.ID,
		"workflow_id":  targetWorkflowID,
		"status":       string(snapshot.Status),
		"succeeded":    snapshot.Status == workflow.RunStatusSucceeded,
		"summary":      snapshot.Summary,
		"nodes":        workflowCallNodeOutputs(snapshot),
	}, nil
}

// executeWorkflowForEachNode runs a real subgraph (a child workflow) once per
// item in the normalized items array, binding the current item/index into the
// child run input. When no workflow_id is configured it falls back to the pure
// normalization behavior so existing for-each nodes keep working. Iterations run
// sequentially by default, or concurrently (bounded by max_parallel) when
// parallel is enabled.
func (s *Server) executeWorkflowForEachNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := s.ensureExecutorReady(ctx); err != nil {
		return nil, err
	}
	items, err := workflow.NormalizeForEachItems(req.Input["items"])
	if err != nil {
		return nil, err
	}

	targetWorkflowID := workflowNodeConfigString(req, "workflow_id")
	if targetWorkflowID == "" {
		// Backward-compatible data-expansion mode: no subgraph to run.
		indexed := make([]map[string]any, len(items))
		for i, item := range items {
			indexed[i] = map[string]any{"index": i, "value": item}
		}
		return workflow.NodeOutput{
			"count":         len(items),
			"items":         items,
			"indexed_items": indexed,
		}, nil
	}

	currentWorkflowID := workflowContextString(req.Context, "workflow.id")
	callStack := workflowCallStack(req.Context, currentWorkflowID)
	if workflowCallStackContains(callStack, targetWorkflowID) {
		return nil, fmt.Errorf("workflow call cycle detected: %s -> %s", strings.Join(callStack, " -> "), targetWorkflowID)
	}
	wf, ok, err := s.GetWorkflow(ctx, targetWorkflowID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("workflow %q not found", targetWorkflowID)
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return nil, err
	}
	engine := s.newWorkflowRunEngine(store)
	childStack := append(callStack, targetWorkflowID)
	continueOnError := workflowNodeConfigBool(req, "continue_on_error")

	results := make([]map[string]any, len(items))
	runChild := func(index int, item any) error {
		childInput := workflowCallChildInput(req.Context, childStack)
		childInput["item"] = item
		childInput["value"] = item
		childInput["index"] = index
		childRun := store.CreateRun(workflow.CreateRunRequest{Workflow: wf, Trigger: workflow.RunTriggerSubWorkflow, Input: childInput})
		store.AppendEvent(childRun.ID, workflow.RunEvent{Type: workflow.RunEventRunQueued, Payload: map[string]any{
			"workflow_id":    targetWorkflowID,
			"parent_run_id":  req.RunID,
			"parent_node_id": req.Node.ID,
			"foreach_index":  index,
		}})
		emitNodeLog(emit, fmt.Sprintf("for-each item %d → child run %s", index, childRun.ID), map[string]any{
			"child_run_id":  childRun.ID,
			"foreach_index": index,
		})
		runErr := engine.Run(ctx, childRun.ID)
		snapshot, snapOK := store.GetRun(childRun.ID)
		result := map[string]any{
			"index":        index,
			"item":         item,
			"child_run_id": childRun.ID,
		}
		if snapOK {
			result["status"] = string(snapshot.Status)
			result["succeeded"] = snapshot.Status == workflow.RunStatusSucceeded
			result["summary"] = snapshot.Summary
			result["nodes"] = workflowCallNodeOutputs(snapshot)
		}
		results[index] = result
		if runErr != nil {
			result["error"] = runErr.Error()
			if snapOK {
				return fmt.Errorf("for-each item %d (child %q) failed with status %q: %s", index, childRun.ID, snapshot.Status, firstNonEmpty(snapshot.Error, runErr.Error()))
			}
			return fmt.Errorf("for-each item %d (child %q) failed: %w", index, childRun.ID, runErr)
		}
		return nil
	}

	maxParallel := forEachConcurrency(req, len(items))
	var runErr error
	if maxParallel > 1 {
		runErr = runForEachParallel(ctx, items, maxParallel, continueOnError, runChild)
	} else {
		runErr = runForEachSequential(ctx, items, continueOnError, runChild)
	}
	if runErr != nil {
		return nil, runErr
	}

	succeeded := 0
	failed := 0
	for _, result := range results {
		if result == nil {
			continue
		}
		if ok, _ := result["succeeded"].(bool); ok {
			succeeded++
		} else {
			failed++
		}
	}
	return workflow.NodeOutput{
		"count":     len(items),
		"items":     items,
		"results":   results,
		"succeeded": succeeded,
		"failed":    failed,
	}, nil
}

// forEachConcurrency resolves the worker count for a for-each node. Parallel
// execution is opt-in via the parallel flag; max_parallel caps the worker pool
// (default 4) and is clamped to the item count.
func forEachConcurrency(req workflow.NodeExecuteRequest, itemCount int) int {
	if itemCount <= 1 || !workflowNodeConfigBool(req, "parallel") {
		return 1
	}
	maxParallel := workflowNodeConfigInt(req, "max_parallel")
	if maxParallel <= 0 {
		maxParallel = 4
	}
	if maxParallel > itemCount {
		maxParallel = itemCount
	}
	return maxParallel
}

func runForEachSequential(ctx context.Context, items []any, continueOnError bool, runChild func(int, any) error) error {
	var firstErr error
	for index, item := range items {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := runChild(index, item); err != nil {
			if !continueOnError {
				return err
			}
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

func runForEachParallel(ctx context.Context, items []any, maxParallel int, continueOnError bool, runChild func(int, any) error) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	semaphore := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	for index, item := range items {
		if runCtx.Err() != nil {
			break
		}
		index, item := index, item
		semaphore <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-semaphore }()
			if runCtx.Err() != nil {
				return
			}
			if err := runChild(index, item); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				if !continueOnError {
					cancel()
				}
			}
		}()
	}
	wg.Wait()
	if continueOnError {
		// Surface a failure only if the context wasn't externally cancelled.
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return firstErr
	}
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

func workflowContextString(ctx map[string]any, path string) string {
	if ctx == nil || strings.TrimSpace(path) == "" {
		return ""
	}
	var current any = ctx
	for _, part := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = m[part]
	}
	text, _ := current.(string)
	return strings.TrimSpace(text)
}

func workflowCallStack(ctx map[string]any, currentWorkflowID string) []string {
	stack := []string{}
	if value, ok := workflowContextValueForAPI(ctx, "input.__workflow_call_stack"); ok {
		switch typed := value.(type) {
		case []any:
			for _, item := range typed {
				if text := strings.TrimSpace(fmt.Sprint(item)); text != "" {
					stack = append(stack, text)
				}
			}
		case []string:
			for _, item := range typed {
				if text := strings.TrimSpace(item); text != "" {
					stack = append(stack, text)
				}
			}
		}
	}
	if currentWorkflowID != "" && !workflowCallStackContains(stack, currentWorkflowID) {
		stack = append(stack, currentWorkflowID)
	}
	return stack
}

func workflowCallStackContains(stack []string, workflowID string) bool {
	workflowID = strings.TrimSpace(workflowID)
	if workflowID == "" {
		return false
	}
	for _, item := range stack {
		if item == workflowID {
			return true
		}
	}
	return false
}

func workflowCallChildInput(ctx map[string]any, stack []string) map[string]any {
	input := map[string]any{}
	if value, ok := workflowContextValueForAPI(ctx, "input"); ok {
		if existing, ok := value.(map[string]any); ok {
			for key, item := range existing {
				if key != "__workflow_call_stack" {
					input[key] = item
				}
			}
		}
	}
	items := make([]any, len(stack))
	for i, item := range stack {
		items[i] = item
	}
	input["__workflow_call_stack"] = items
	return input
}

func workflowContextValueForAPI(ctx map[string]any, path string) (any, bool) {
	if ctx == nil || strings.TrimSpace(path) == "" {
		return nil, false
	}
	var current any = ctx
	for _, part := range strings.Split(path, ".") {
		m, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		value, ok := m[part]
		if !ok {
			return nil, false
		}
		current = value
	}
	return current, true
}

func workflowCallNodeOutputs(run workflow.Run) map[string]any {
	out := map[string]any{}
	for _, node := range run.Nodes {
		out[node.NodeID] = map[string]any{
			"status": string(node.Status),
			"output": node.Output,
			"error":  node.Error,
		}
	}
	return out
}

func lastAgentResultText(session agenthost.SessionSnapshot) string {
	for index := len(session.Messages) - 1; index >= 0; index-- {
		message := session.Messages[index]
		if message.Kind != agenthost.MessageResult && message.Kind != agenthost.MessageText {
			continue
		}
		if text := strings.TrimSpace(message.Text); text != "" {
			return text
		}
	}
	return strings.TrimSpace(session.Transcript)
}

func emitNodeLog(emit workflow.NodeEventSink, message string, payload map[string]any) {
	if emit == nil || strings.TrimSpace(message) == "" {
		return
	}
	eventPayload := map[string]any{"message": message}
	for key, value := range payload {
		eventPayload[key] = value
	}
	emit(workflow.RunEventNodeLog, eventPayload)
}

func workflowNodeConfigString(req workflow.NodeExecuteRequest, key string) string {
	if req.Input != nil {
		if value, ok := req.Input[key]; ok {
			return payloadStringValue(value)
		}
	}
	return payloadString(req.Node.Config, key)
}

func workflowNodeConfigInt(req workflow.NodeExecuteRequest, key string) int {
	raw := strings.TrimSpace(workflowNodeConfigString(req, key))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

func workflowNodeConfigBool(req workflow.NodeExecuteRequest, key string) bool {
	if req.Input != nil {
		if value, ok := req.Input[key]; ok {
			switch typed := value.(type) {
			case bool:
				return typed
			case string:
				parsed, _ := strconv.ParseBool(strings.TrimSpace(typed))
				return parsed
			}
		}
	}
	if value, ok := req.Node.Config[key]; ok {
		switch typed := value.(type) {
		case bool:
			return typed
		case string:
			parsed, _ := strconv.ParseBool(strings.TrimSpace(typed))
			return parsed
		}
	}
	return false
}

func workflowAutomationParameters(input map[string]any) map[string]string {
	if input == nil {
		return nil
	}
	params := map[string]string{}
	for key, value := range input {
		if value == nil || isWorkflowAutomationControlKey(key) {
			continue
		}
		if key == "parameters" {
			mergeWorkflowAutomationParameters(params, value)
			continue
		}
		params[key] = fmt.Sprint(value)
	}
	if len(params) == 0 {
		return nil
	}
	return params
}

func isWorkflowAutomationControlKey(key string) bool {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "capability", "internal_action", "target", "device_id", "device":
		return true
	default:
		return false
	}
}

func mergeWorkflowAutomationParameters(params map[string]string, value any) {
	switch typed := value.(type) {
	case map[string]string:
		for key, item := range typed {
			if strings.TrimSpace(key) != "" {
				params[key] = item
			}
		}
	case map[string]any:
		for key, item := range typed {
			if item == nil || strings.TrimSpace(key) == "" {
				continue
			}
			params[key] = fmt.Sprint(item)
		}
	}
}

func payloadString(payload map[string]any, key string) string {
	if payload == nil {
		return ""
	}
	value, ok := payload[key]
	if !ok || value == nil {
		return ""
	}
	return payloadStringValue(value)
}

func payloadStringValue(value any) string {
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func payloadValue(payload map[string]any, key string) any {
	if payload == nil {
		return nil
	}
	return payload[key]
}
