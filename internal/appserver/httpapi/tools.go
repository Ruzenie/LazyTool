package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type ToolsBackend interface {
	ToolDefinitions() ([]tools.PublicDefinition, *tools.ToolError)
	ToolDefinition(string) (tools.PublicDefinition, *tools.ToolError)
	RunToolPreview(tools.PreviewRequest) (tools.PreviewResponse, *tools.ToolError)
	RunToolExecute(context.Context, tools.ExecuteRequest) (tools.ExecuteResponse, *tools.ToolError)
	ToolAudit(int) ([]tools.AuditEntry, *tools.ToolError)
}

func ListToolsHandler(backend ToolsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		defs, toolErr := backend.ToolDefinitions()
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, nil)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string][]tools.PublicDefinition{"tools": defs})
	}
}

func GetToolHandler(backend ToolsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		def, toolErr := backend.ToolDefinition(chi.URLParam(r, "name"))
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, nil)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]tools.PublicDefinition{"tool": def})
	}
}

func PreviewToolHandler(backend ToolsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req tools.PreviewRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			toolErr := tools.ErrInvalidInput
			toolErr.Message = "invalid request"
			writeHTTPToolError(w, toolErr, nil)
			return
		}
		resp, toolErr := backend.RunToolPreview(req)
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, nil)
			return
		}
		writeHTTPJSON(w, http.StatusOK, resp)
	}
}

func ExecuteToolHandler(backend ToolsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req tools.ExecuteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			toolErr := tools.ErrInvalidInput
			toolErr.Message = "invalid request"
			writeHTTPToolError(w, toolErr, nil)
			return
		}
		resp, toolErr := backend.RunToolExecute(r.Context(), req)
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, &resp.Receipt)
			return
		}
		writeHTTPJSON(w, http.StatusOK, resp)
	}
}

func ListToolAuditHandler(backend ToolsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 50
		if raw := r.URL.Query().Get("limit"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
				limit = parsed
			}
		}
		entries, toolErr := backend.ToolAudit(limit)
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, nil)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string][]tools.AuditEntry{"audit": entries})
	}
}
