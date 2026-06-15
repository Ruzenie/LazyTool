package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type AutomationBackend interface {
	PreviewAutomation(context.Context, automation.Intent) (automation.Preview, *tools.ToolError, error)
	RunAutomation(context.Context, automation.ExecuteRequest) (automation.Receipt, *tools.ToolError, error)
	AutomationPermissions() []automation.PermissionStatus
	AutomationAudit(int) ([]automation.AuditEntry, error)
	HandleOCRCallback(ctx context.Context, body io.Reader) error
}

type automationPreviewRequest struct {
	Intent automation.Intent `json:"intent"`
}

func CreateAutomationPreviewHandler(backend AutomationBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req automationPreviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		preview, toolErr, err := backend.PreviewAutomation(r.Context(), req.Intent)
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, nil)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), statusForHTTPAutomationError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]automation.Preview{"preview": preview})
	}
}

func ExecuteAutomationHandler(backend AutomationBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req automation.ExecuteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		receipt, toolErr, err := backend.RunAutomation(r.Context(), req)
		if toolErr != nil {
			payload := map[string]any{"error": toolErr.Error()}
			if receipt.ID != "" {
				payload["receipt"] = receipt
			}
			writeHTTPJSON(w, statusForHTTPToolError(*toolErr), payload)
			return
		}
		if err != nil {
			if receipt.ID != "" {
				writeHTTPJSON(w, statusForHTTPAutomationError(err), map[string]any{
					"receipt": receipt,
					"error":   err.Error(),
				})
				return
			}
			http.Error(w, err.Error(), statusForHTTPAutomationError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]automation.Receipt{"receipt": receipt})
	}
}

func ListAutomationPermissionsHandler(backend AutomationBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, map[string][]automation.PermissionStatus{"permissions": backend.AutomationPermissions()})
	}
}

func ListAutomationAuditHandler(backend AutomationBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
				limit = parsed
			}
		}
		entries, err := backend.AutomationAudit(limit)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		filtered := make([]automation.AuditEntry, 0, len(entries))
		for _, entry := range entries {
			if entry.Status != "failed" {
				filtered = append(filtered, entry)
			}
		}
		writeHTTPJSON(w, http.StatusOK, map[string][]automation.AuditEntry{"audit": filtered})
	}
}

func statusForHTTPAutomationError(err error) int {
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

func writeHTTPToolError(w http.ResponseWriter, toolErr tools.ToolError, receipt *automation.Receipt) {
	payload := map[string]any{"error": toolErr}
	if receipt != nil && receipt.ID != "" {
		payload["receipt"] = *receipt
	}
	writeHTTPJSON(w, statusForHTTPToolError(toolErr), payload)
}

func statusForHTTPToolError(toolErr tools.ToolError) int {
	switch toolErr.Code {
	case tools.ErrUnsupportedTool.Code, tools.ErrInvalidInput.Code:
		return http.StatusBadRequest
	case tools.ErrPermissionRequired.Code:
		return http.StatusForbidden
	case tools.ErrConfirmationRequired.Code:
		return http.StatusConflict
	case tools.ErrPreviewNotFound.Code, tools.ErrPreviewExpired.Code:
		return http.StatusNotFound
	case tools.ErrBackendUnavailable.Code:
		return http.StatusServiceUnavailable
	case tools.ErrExecutionFailed.Code:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

func CreateOCRCallbackHandler(backend AutomationBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := backend.HandleOCRCallback(r.Context(), r.Body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	}
}

func writeHTTPJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
