package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

type AgentTurnRunner interface {
	RunAgentTurn(context.Context, contract.AgentTurnRequest, func(contract.AgentTurnEvent)) (contract.AgentTurnResult, error)
}

func AgentTurnStreamHandler(runner AgentTurnRunner) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if runner == nil {
			http.Error(w, "agent turn runner unavailable", http.StatusInternalServerError)
			return
		}
		var req contract.AgentTurnRequest
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
		if err := decoder.Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if err := decoder.Decode(&struct{}{}); err != io.EOF {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if req.ProtocolVersion != "" && req.ProtocolVersion != contract.ProtocolVersionV2 {
			http.Error(w, "unsupported protocol_version", http.StatusBadRequest)
			return
		}
		req.Message = strings.TrimSpace(req.Message)
		req.ControlAction = strings.TrimSpace(req.ControlAction)
		if req.Message == "" && !agentTurnControlAllowsBlankMessage(req.ControlAction) {
			http.Error(w, "message is required", http.StatusBadRequest)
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
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		var writeMu sync.Mutex
		var writeErr error
		_, _ = runner.RunAgentTurn(ctx, req, func(event contract.AgentTurnEvent) {
			writeMu.Lock()
			defer writeMu.Unlock()
			if writeErr != nil {
				return
			}
			if err := encoder.Encode(event); err != nil {
				writeErr = err
				cancel()
				return
			}
			flusher.Flush()
		})
	}
}

func agentTurnControlAllowsBlankMessage(controlAction string) bool {
	switch strings.TrimSpace(controlAction) {
	case contract.ControlContinueLocalSearch,
		contract.ControlSupplementWithResearch,
		contract.ControlStartDiscussion,
		contract.ControlRetryPipeline,
		contract.ControlSelectSearchTarget:
		return true
	default:
		return false
	}
}
