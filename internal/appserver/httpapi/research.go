package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
)

type ResearchBackend interface {
	CreateResearchRun(context.Context, researchrun.CreateRequest) (researchrun.CreateResponse, error)
	GetResearchRun(runID string) (researchrun.Run, bool)
	WaitResearchRunEvents(context.Context, string, uint64) ([]researchrun.Event, bool)
	CancelResearchRun(runID string) bool
	RetryResearchSynthesis(context.Context, string) (researchrun.SynthesisRetryResponse, error)
}

func CreateResearchRunHandler(backend ResearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req researchrun.CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		response, err := backend.CreateResearchRun(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), statusForResearchError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func GetResearchRunHandler(backend ResearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, ok := backend.GetResearchRun(chi.URLParam(r, "id"))
		if !ok {
			http.Error(w, "research run not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, run)
	}
}

func StreamResearchRunEventsHandler(backend ResearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runID := chi.URLParam(r, "id")
		if _, ok := backend.GetResearchRun(runID); !ok {
			http.Error(w, "research run not found", http.StatusNotFound)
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
		var after uint64
		for {
			events, ok := backend.WaitResearchRunEvents(r.Context(), runID, after)
			if !ok {
				return
			}
			for _, event := range events {
				if err := encoder.Encode(event); err != nil {
					return
				}
				after = event.Sequence
				flusher.Flush()
				if isTerminalResearchEvent(event.Type) {
					return
				}
			}
			select {
			case <-r.Context().Done():
				return
			default:
			}
		}
	}
}

func CancelResearchRunHandler(backend ResearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok := backend.CancelResearchRun(chi.URLParam(r, "id")); !ok {
			http.Error(w, "research run not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]any{"cancelled": true})
	}
}

func RetryResearchSynthesisHandler(backend ResearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		response, err := backend.RetryResearchSynthesis(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), statusForResearchError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func isTerminalResearchEvent(eventType string) bool {
	return eventType == "research.done" || eventType == "research.cancelled" || eventType == "research.error"
}

func statusForResearchError(err error) int {
	switch err.Error() {
	case "query is required", "no accepted evidence for synthesis retry":
		return http.StatusBadRequest
	case "research run not found":
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}
