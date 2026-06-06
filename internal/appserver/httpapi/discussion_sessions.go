package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

const maxDiscussionBodyBytes = 1 << 20

type DiscussionSessionsBackend interface {
	ListDiscussionSessions() []discussion.DiscussionSession
	GetDiscussionSession(id string) (discussion.DiscussionSession, bool)
	DeleteDiscussionSession(id string) (bool, error)
	PostDiscussionMessage(id string, req discussion.MessageRequest) (discussion.MessageResponse, bool, error)
	PostDiscussionStageAction(id string, req discussion.StageActionRequest) (discussion.StageActionResponse, bool, error)
	DiscussionRunEvents(id, runID string) []discussion.DiscussionRunEvent
}

func ListDiscussionSessionsHandler(backend DiscussionSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, backend.ListDiscussionSessions())
	}
}

func GetDiscussionSessionHandler(backend DiscussionSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok := backend.GetDiscussionSession(chi.URLParam(r, "id"))
		if !ok {
			http.Error(w, "discussion session not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, session)
	}
}

func DeleteDiscussionSessionHandler(backend DiscussionSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		deleted, err := backend.DeleteDiscussionSession(id)
		if err != nil {
			http.Error(w, err.Error(), statusForDiscussionSessionError(err))
			return
		}
		if !deleted {
			http.Error(w, "discussion session not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": strings.TrimSpace(id)})
	}
}

func PostDiscussionMessageHandler(backend DiscussionSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req discussion.MessageRequest
		if err := decodeDiscussionHTTPBody(w, r, &req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		response, ok, err := backend.PostDiscussionMessage(chi.URLParam(r, "id"), req)
		if err != nil {
			http.Error(w, err.Error(), statusForDiscussionSessionError(err))
			return
		}
		if !ok {
			http.Error(w, "discussion session not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func PostDiscussionStageActionHandler(backend DiscussionSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req discussion.StageActionRequest
		if err := decodeDiscussionHTTPBody(w, r, &req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		response, ok, err := backend.PostDiscussionStageAction(chi.URLParam(r, "id"), req)
		if err != nil {
			http.Error(w, err.Error(), statusForDiscussionSessionError(err))
			return
		}
		if !ok {
			http.Error(w, "discussion session not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func StreamDiscussionSessionHandler(backend DiscussionSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		session, ok := backend.GetDiscussionSession(id)
		if !ok {
			http.Error(w, "discussion session not found", http.StatusNotFound)
			return
		}
		runID := strings.TrimSpace(r.URL.Query().Get("run_id"))
		if runID == "" {
			runID = session.ActiveRunID
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Accel-Buffering", "no")
		encoder := json.NewEncoder(w)
		flusher, _ := w.(http.Flusher)
		sent := 0
		deadline := time.NewTimer(10 * time.Minute)
		defer deadline.Stop()
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			events := backend.DiscussionRunEvents(id, runID)
			for sent < len(events) {
				event := events[sent]
				if err := encoder.Encode(event); err != nil {
					return
				}
				if flusher != nil {
					flusher.Flush()
				}
				sent++
				if event.Type == "final" || event.Type == "error" {
					return
				}
			}
			select {
			case <-r.Context().Done():
				return
			case <-deadline.C:
				return
			case <-ticker.C:
			}
		}
	}
}

func decodeDiscussionHTTPBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxDiscussionBodyBytes)
	return json.NewDecoder(r.Body).Decode(dst)
}

func statusForDiscussionSessionError(err error) int {
	switch err.Error() {
	case "discussion session id is required", "content is required", "action is required", "unsupported discussion stage action":
		return http.StatusBadRequest
	case "discussion session is running", "discussion session is already running":
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}
