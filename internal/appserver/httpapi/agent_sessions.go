package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agenthost"
)

type AgentSessionsBackend interface {
	ListAgentSessionSnapshots() ([]agenthost.SessionSnapshot, error)
	StartAgentSessionSnapshot(agenthost.StartRequest) (agenthost.SessionSnapshot, error)
	GetAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, bool, error)
	SendAgentSessionInputText(id, text string) (agenthost.SessionSnapshot, error)
	StopAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, error)
	StopAllAgentSessionSnapshots() (int, error)
	RemoveAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, bool, error)
	ClearEndedAgentSessionSnapshots() (int, error)
}

type startAgentSessionRequest struct {
	Executor string `json:"executor"`
	Workdir  string `json:"workdir"`
	Prompt   string `json:"prompt"`
	Mode     string `json:"mode"`
}

type agentSessionInputRequest struct {
	Text string `json:"text"`
}

type agentSessionBulkResponse struct {
	Count int `json:"count"`
}

func ListAgentSessionsHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		sessions, err := backend.ListAgentSessionSnapshots()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, sessions)
	}
}

func StartAgentSessionHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req startAgentSessionRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		session, err := backend.StartAgentSessionSnapshot(agenthost.StartRequest{
			Executor: req.Executor,
			Workdir:  req.Workdir,
			Prompt:   req.Prompt,
			Mode:     agenthost.SessionMode(req.Mode),
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, session)
	}
}

func GetAgentSessionHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok, err := backend.GetAgentSessionSnapshot(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "agent session not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, session)
	}
}

func SendAgentSessionInputHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req agentSessionInputRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if req.Text == "" {
			http.Error(w, "input text is required", http.StatusBadRequest)
			return
		}
		session, err := backend.SendAgentSessionInputText(chi.URLParam(r, "id"), req.Text)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, session)
	}
}

func StopAgentSessionHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, err := backend.StopAgentSessionSnapshot(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, session)
	}
}

func StopAllAgentSessionsHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		count, err := backend.StopAllAgentSessionSnapshots()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, agentSessionBulkResponse{Count: count})
	}
}

func RemoveAgentSessionHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		session, ok, err := backend.RemoveAgentSessionSnapshot(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !ok {
			http.Error(w, "agent session not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, session)
	}
}

func ClearEndedAgentSessionsHandler(backend AgentSessionsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		count, err := backend.ClearEndedAgentSessionSnapshots()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, agentSessionBulkResponse{Count: count})
	}
}
