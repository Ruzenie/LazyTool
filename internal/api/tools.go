package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

func (s *Server) ListTools(w http.ResponseWriter, r *http.Request) {
	if s.toolService == nil {
		writeToolError(w, tools.ErrBackendUnavailable, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]tools.PublicDefinition{"tools": s.toolService.List()})
}

func (s *Server) GetTool(w http.ResponseWriter, r *http.Request) {
	if s.toolService == nil {
		writeToolError(w, tools.ErrBackendUnavailable, nil)
		return
	}
	tool, ok := s.toolService.Get(chi.URLParam(r, "name"))
	if !ok {
		writeToolError(w, tools.ErrUnsupportedTool, nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]tools.PublicDefinition{"tool": tool})
}

func (s *Server) PreviewTool(w http.ResponseWriter, r *http.Request) {
	if s.toolService == nil {
		writeToolError(w, tools.ErrBackendUnavailable, nil)
		return
	}
	var req tools.PreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		toolErr := tools.ErrInvalidInput
		toolErr.Message = "invalid request"
		writeToolError(w, toolErr, nil)
		return
	}
	resp, toolErr := s.toolService.Preview(req)
	if toolErr != nil {
		writeToolError(w, *toolErr, nil)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) ExecuteTool(w http.ResponseWriter, r *http.Request) {
	if s.toolService == nil {
		writeToolError(w, tools.ErrBackendUnavailable, nil)
		return
	}
	var req tools.ExecuteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		toolErr := tools.ErrInvalidInput
		toolErr.Message = "invalid request"
		writeToolError(w, toolErr, nil)
		return
	}
	resp, toolErr := s.toolService.Execute(context.Background(), req)
	if toolErr != nil {
		writeToolError(w, *toolErr, &resp)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) ListToolAudit(w http.ResponseWriter, r *http.Request) {
	if s.toolService == nil {
		writeToolError(w, tools.ErrBackendUnavailable, nil)
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	entries, err := s.toolService.Audit(limit)
	if err != nil {
		writeToolError(w, toolErrorFromError(err), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]tools.AuditEntry{"audit": entries})
}

func writeToolError(w http.ResponseWriter, toolErr tools.ToolError, resp *tools.ExecuteResponse) {
	payload := map[string]any{"error": toolErr}
	if resp != nil && resp.Receipt.ID != "" {
		payload["receipt"] = resp.Receipt
	}
	writeJSON(w, statusForToolError(toolErr), payload)
}

func statusForToolError(toolErr tools.ToolError) int {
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

func toolErrorFromError(err error) tools.ToolError {
	var toolErr tools.ToolError
	if errors.As(err, &toolErr) {
		return toolErr
	}
	out := tools.ErrExecutionFailed
	out.Message = err.Error()
	return out
}
