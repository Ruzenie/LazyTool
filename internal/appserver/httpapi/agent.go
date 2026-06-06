package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

type AgentBackend interface {
	RunAgentChat(context.Context, agentapi.ChatRequest) (agentapi.ChatResponse, error)
	RunAgentSearchStream(context.Context, agentapi.ChatRequest, func(agentapi.SearchStep)) (agentapi.ChatResponse, error)
}

func AgentChatHandler(backend AgentBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req agentapi.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		response, err := backend.RunAgentChat(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), statusForAgentError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func AgentSearchStreamHandler(backend AgentBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req agentapi.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		req.Message = strings.TrimSpace(req.Message)
		if req.Message == "" {
			http.Error(w, "empty query", http.StatusBadRequest)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")

		encoder := json.NewEncoder(w)
		var mu sync.Mutex
		writeEvent := func(event map[string]any) {
			mu.Lock()
			defer mu.Unlock()
			_ = encoder.Encode(event)
			flusher.Flush()
		}

		writeEvent(map[string]any{"type": "started", "query": req.Message})
		response, err := backend.RunAgentSearchStream(r.Context(), req, func(step agentapi.SearchStep) {
			writeEvent(map[string]any{"type": "step", "step": step})
		})
		if err != nil {
			writeEvent(map[string]any{"type": "error", "message": err.Error()})
			return
		}
		writeEvent(map[string]any{"type": "done", "response": response})
	}
}

func statusForAgentError(err error) int {
	switch err.Error() {
	case "message is required", "empty query":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
