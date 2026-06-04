package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type automationPreviewRequest struct {
	Intent automation.Intent `json:"intent"`
}

type automationExecuteRequest struct {
	PreviewID          string `json:"preview_id"`
	Confirmed          bool   `json:"confirmed"`
	RememberForLowRisk bool   `json:"remember_for_low_risk"`
}

func (s *Server) CreateAutomationPreview(w http.ResponseWriter, r *http.Request) {
	var req automationPreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if preview, handled, toolErr := s.previewAutomationTool(req.Intent); handled {
		if toolErr != nil {
			writeToolError(w, *toolErr, nil)
			return
		}
		writeJSON(w, http.StatusOK, map[string]automation.Preview{"preview": preview})
		return
	}
	preview, err := s.automationBridge.Preview(req.Intent)
	if err != nil {
		http.Error(w, err.Error(), statusForAutomationError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]automation.Preview{"preview": preview})
}

func (s *Server) PreviewAutomationAction(ctx context.Context, intent automation.Intent) (automation.Preview, error) {
	if s == nil {
		return automation.Preview{}, automation.ErrBridgeNotConfigured
	}
	if preview, handled, toolErr := s.previewAutomationTool(intent); handled {
		if toolErr != nil {
			return automation.Preview{}, toolErr
		}
		return preview, nil
	}
	if s.automationBridge == nil {
		return automation.Preview{}, automation.ErrBridgeNotConfigured
	}
	if err := ctx.Err(); err != nil {
		return automation.Preview{}, err
	}
	return s.automationBridge.Preview(intent)
}

func (s *Server) ExecuteAutomation(w http.ResponseWriter, r *http.Request) {
	var req automationExecuteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if resp, handled, toolErr := s.executeAutomationTool(r.Context(), req); handled {
		if toolErr != nil {
			payload := map[string]any{"error": toolErr.Error()}
			if resp.Receipt.ID != "" {
				payload["receipt"] = resp.Receipt
			}
			writeJSON(w, statusForToolError(*toolErr), payload)
			return
		}
		writeJSON(w, http.StatusOK, map[string]automation.Receipt{"receipt": resp.Receipt})
		return
	}
	receipt, err := s.automationBridge.Execute(r.Context(), automation.ExecuteRequest{
		PreviewID:          req.PreviewID,
		Confirmed:          req.Confirmed,
		RememberForLowRisk: req.RememberForLowRisk,
	})
	if err != nil {
		if receipt.ID != "" {
			writeJSON(w, statusForAutomationError(err), map[string]any{
				"receipt": receipt,
				"error":   err.Error(),
			})
			return
		}
		http.Error(w, err.Error(), statusForAutomationError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]automation.Receipt{"receipt": receipt})
}

func (s *Server) ListAutomationPermissions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string][]automation.PermissionStatus{"permissions": s.automationBridge.Permissions()})
}

func (s *Server) ListAutomationAudit(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	entries, err := s.automationBridge.Audit(limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	filtered := make([]automation.AuditEntry, 0, len(entries))
	for _, e := range entries {
		if e.Status != "failed" {
			filtered = append(filtered, e)
		}
	}
	writeJSON(w, http.StatusOK, map[string][]automation.AuditEntry{"audit": filtered})
}

func statusForAutomationError(err error) int {
	switch {
	case errors.Is(err, automation.ErrUnsupportedCapability):
		return http.StatusBadRequest
	case errors.Is(err, automation.ErrRemoteDeviceUnsupported):
		return http.StatusBadRequest
	case errors.Is(err, automation.ErrInvalidInput):
		return http.StatusBadRequest
	case errors.Is(err, automation.ErrPermissionRequired):
		return http.StatusForbidden
	case errors.Is(err, automation.ErrConfirmationRequired):
		return http.StatusConflict
	case errors.Is(err, automation.ErrPreviewNotFound):
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}

func (s *Server) previewAutomationTool(intent automation.Intent) (automation.Preview, bool, *tools.ToolError) {
	if s == nil || s.toolService == nil {
		return automation.Preview{}, false, nil
	}
	if _, ok := s.toolService.Get(strings.TrimSpace(intent.Capability)); !ok {
		return automation.Preview{}, false, nil
	}
	resp, toolErr := s.toolService.Preview(tools.PreviewRequest{
		ToolName: strings.TrimSpace(intent.Capability),
		Input:    automationIntentInput(intent),
		DeviceID: intent.DeviceID,
	})
	if toolErr != nil {
		return automation.Preview{}, true, toolErr
	}
	return resp.Preview, true, nil
}

func (s *Server) executeAutomationTool(ctx context.Context, req automationExecuteRequest) (tools.ExecuteResponse, bool, *tools.ToolError) {
	if s == nil || s.toolService == nil {
		return tools.ExecuteResponse{}, false, nil
	}
	resp, toolErr := s.toolService.Execute(ctx, tools.ExecuteRequest{
		PreviewID:          req.PreviewID,
		Confirmed:          req.Confirmed,
		RememberForLowRisk: req.RememberForLowRisk,
	})
	if toolErr != nil && toolErr.Code == tools.ErrUnsupportedTool.Code {
		return tools.ExecuteResponse{}, false, nil
	}
	return resp, true, toolErr
}

func automationIntentInput(intent automation.Intent) map[string]any {
	input := map[string]any{}
	if strings.TrimSpace(intent.Target) != "" {
		input["target"] = strings.TrimSpace(intent.Target)
	}
	for key, value := range intent.Parameters {
		input[key] = value
	}
	return input
}
