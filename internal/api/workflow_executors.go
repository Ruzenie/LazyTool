package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/core"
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
	}
}

func (s *Server) executeWorkflowAutomationNode(ctx context.Context, req workflow.NodeExecuteRequest, emit workflow.NodeEventSink) (workflow.NodeOutput, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errString("server is not configured")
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errString("server is not configured")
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

	created, err := s.CreateResearchRun(ctx, researchrun.CreateRequest{Query: query})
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
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s == nil {
		return nil, errString("server is not configured")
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
