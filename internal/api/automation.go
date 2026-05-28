package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ruzenie/lazy-tool/internal/automation"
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
	preview, err := s.automationBridge.Preview(req.Intent)
	if err != nil {
		http.Error(w, err.Error(), statusForAutomationError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]automation.Preview{"preview": preview})
}

func (s *Server) ExecuteAutomation(w http.ResponseWriter, r *http.Request) {
	var req automationExecuteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	receipt, err := s.automationBridge.Execute(context.Background(), automation.ExecuteRequest{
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
