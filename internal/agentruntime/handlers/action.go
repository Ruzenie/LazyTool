package handlers

import (
	"context"
	"errors"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/automation"
)

const actionPreviewCreatedEvent = "action.preview.created"

type ActionPreviewer interface {
	PreviewAutomationAction(context.Context, automation.Intent) (automation.Preview, error)
}

type ActionHandler struct {
	previewer ActionPreviewer
}

func NewActionHandler(previewer ActionPreviewer) ActionHandler {
	return ActionHandler{previewer: previewer}
}

func (h ActionHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if emit != nil {
		emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindAction), "handler": "action_preview"})
	}
	intent := actionIntentForTurn(turn)
	if actionIntentNeedsTarget(intent) {
		proposal := contract.AgentProposal{
			Type:  "action.select_target",
			ID:    actionProposalID(turn.Request.TurnID, "action-select-target"),
			Title: "选择操作目标",
			Payload: map[string]any{
				"capability": intent.Capability,
				"query":      turn.Route.Query,
			},
		}
		return contract.AgentTurnResult{
			Message:   "需要先选择要操作的目标。",
			Proposals: []contract.AgentProposal{proposal},
			Trace:     []contract.TraceItem{{Component: "action", Message: "missing action target", Data: map[string]any{"capability": intent.Capability}}},
		}, nil
	}
	preview, err := h.previewAction(ctx, intent)
	if err != nil {
		return contract.AgentTurnResult{
			Message: "无法创建操作预览。",
			Error:   actionPreviewError(err),
			Trace:   []contract.TraceItem{{Component: "action", Message: "action preview failed", Data: map[string]any{"capability": intent.Capability, "error": err.Error()}}},
		}, nil
	}
	payload := actionPreviewPayload(preview)
	artifact := contract.AgentArtifact{
		Type:    "action.preview",
		ID:      preview.ID,
		Title:   preview.Summary,
		Payload: payload,
	}
	proposal := contract.AgentProposal{
		Type:    "action.execute",
		ID:      actionProposalID(turn.Request.TurnID, "action-execute"),
		Title:   "确认执行",
		Payload: payload,
	}
	if emit != nil {
		emit(actionPreviewCreatedEvent, map[string]any{"preview": preview, "proposal": proposal})
		emit(contract.EventArtifactCreated, map[string]any{"artifact": artifact})
		emit(contract.EventProposalCreated, map[string]any{"proposal": proposal})
	}
	return contract.AgentTurnResult{
		Message:   "请确认是否执行这个操作。",
		Artifacts: []contract.AgentArtifact{artifact},
		Proposals: []contract.AgentProposal{proposal},
		Trace: []contract.TraceItem{{
			Component: "action",
			Message:   "action preview created",
			Data: map[string]any{
				"preview_id":            preview.ID,
				"capability":            preview.Action,
				"risk":                  string(preview.Risk),
				"requires_confirmation": true,
			},
		}},
	}, nil
}

func (h ActionHandler) previewAction(ctx context.Context, intent automation.Intent) (automation.Preview, error) {
	if h.previewer == nil {
		return automation.Preview{}, automation.ErrBridgeNotConfigured
	}
	return h.previewer.PreviewAutomationAction(ctx, intent)
}

func actionIntentForTurn(turn pipeline.Turn) automation.Intent {
	capability := firstNonEmptyActionValue(actionTurnParam(turn, "capability"), capabilityForActionRoute(turn.Route))
	target := firstNonEmptyActionValue(actionTurnParam(turn, "target"), actionTargetForQuery(capability, turn.Route.Query))
	params := map[string]string{}
	if urlValue := firstNonEmptyActionValue(actionTurnParam(turn, "url"), actionURLForQuery(turn.Route.Query)); urlValue != "" {
		params["url"] = urlValue
	}
	if workdir := actionTurnParam(turn, "workdir"); workdir != "" {
		params["workdir"] = workdir
	}
	if prompt := actionTurnParam(turn, "prompt"); prompt != "" {
		params["prompt"] = prompt
	}
	if capability == "process.kill" {
		if pid := firstNonEmptyActionValue(actionTurnParam(turn, "pid"), target); pid != "" {
			params["pid"] = pid
			target = pid
		}
		if force := actionTurnParam(turn, "force"); force != "" {
			params["force"] = force
		}
		if name := actionTurnParam(turn, "name"); name != "" {
			params["name"] = name
		}
	}
	return automation.Intent{
		Capability: capability,
		Target:     target,
		DeviceID:   firstNonEmptyActionValue(actionTurnParam(turn, "device_id"), "local-mac"),
		Parameters: params,
	}
}

func capabilityForActionRoute(route contract.AgentRoute) string {
	if strings.Contains(route.Name, ".") {
		return route.Name
	}
	switch route.Name {
	case contract.IntentNameOpenApp:
		return "macos.open_app"
	case contract.IntentNameOpenURL:
		return "browser.open_url"
	case contract.IntentNameRunWorkflow:
		return "shortcut.run"
	case contract.IntentNameKillProcess:
		return "process.kill"
	default:
		return route.Name
	}
}

func actionTargetForQuery(capability, query string) string {
	query = strings.TrimSpace(query)
	if capability == "browser.open_url" {
		return ""
	}
	lowerQuery := strings.ToLower(query)
	for _, prefix := range []string{"打开", "启动", "切换到", "切到", "运行", "执行", "open "} {
		lowerPrefix := strings.ToLower(prefix)
		if strings.HasPrefix(lowerQuery, lowerPrefix) {
			return strings.TrimSpace(query[len(prefix):])
		}
	}
	return query
}

func actionURLForQuery(query string) string {
	for _, field := range strings.Fields(query) {
		if strings.HasPrefix(field, "http://") || strings.HasPrefix(field, "https://") {
			return strings.TrimRight(field, "，。,.!?！？\"'”’)]}>")
		}
	}
	return ""
}

func actionIntentNeedsTarget(intent automation.Intent) bool {
	switch intent.Capability {
	case "macos.open_app", "shortcut.run", "dev.run_cli_task", "lark.open_search":
		return strings.TrimSpace(intent.Target) == ""
	case "browser.open_url":
		return strings.TrimSpace(intent.Parameters["url"]) == ""
	default:
		return false
	}
}

func actionPreviewPayload(preview automation.Preview) map[string]any {
	payload := contract.ActionPreviewParams{
		PreviewID:            preview.ID,
		Capability:           preview.Action,
		Target:               preview.Target,
		Risk:                 string(preview.Risk),
		RequiresConfirmation: true,
	}.ToMap()
	payload["summary"] = preview.Summary
	payload["device_id"] = preview.DeviceID
	payload["allow_whitelist"] = preview.AllowWhitelist
	payload["whitelisted"] = preview.Whitelisted
	payload["created_at"] = preview.CreatedAt
	payload["expires_at"] = preview.ExpiresAt
	if len(preview.Permissions) > 0 {
		permissions := make([]string, 0, len(preview.Permissions))
		for _, permission := range preview.Permissions {
			permissions = append(permissions, string(permission))
		}
		payload["permissions"] = permissions
	}
	payload["execute"] = contract.ActionExecuteParams{PreviewID: preview.ID, Confirmed: true}.ToMap()
	return payload
}

func actionPreviewError(err error) *contract.AgentError {
	code := "action_preview_failed"
	if errors.Is(err, automation.ErrUnsupportedCapability) {
		code = "unsupported_action"
	} else if errors.Is(err, automation.ErrInvalidInput) {
		code = "invalid_action_input"
	} else if errors.Is(err, automation.ErrPermissionRequired) {
		code = "permission_required"
	}
	return &contract.AgentError{Code: code, Message: err.Error()}
}

func actionTurnParam(turn pipeline.Turn, key string) string {
	if value := actionStringMapValue(turn.Route.Params, key); value != "" {
		return value
	}
	if turn.Request.Context != nil {
		return actionStringMapValue(turn.Request.Context.Params, key)
	}
	return ""
}

func actionStringMapValue(raw map[string]any, key string) string {
	value, ok := raw[key]
	if !ok || value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func actionProposalID(turnID, suffix string) string {
	turnID = strings.TrimSpace(turnID)
	suffix = strings.TrimSpace(suffix)
	if turnID == "" {
		return suffix
	}
	if suffix == "" {
		return turnID
	}
	return turnID + "-" + suffix
}

func firstNonEmptyActionValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
