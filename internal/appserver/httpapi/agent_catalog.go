package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agentcatalog"
)

type AgentCatalogBackend interface {
	ListAgentCatalogItems(enabledOnly bool, availableIn string) ([]agentcatalog.Item, error)
	SetAgentCatalogEnabled(id string, enabled bool) (agentcatalog.Item, error)
	CreateCustomAgentCatalog(req agentcatalog.CustomAgentRequest) (agentcatalog.Item, error)
	UpdateCustomAgentCatalog(id string, req agentcatalog.CustomAgentRequest) (agentcatalog.Item, error)
	DeleteCustomAgentCatalog(id string) error
}

type setAgentEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

func ListAgentsHandler(backend AgentCatalogBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := backend.ListAgentCatalogItems(r.URL.Query().Get("enabled") == "true", strings.TrimSpace(r.URL.Query().Get("available_in")))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, items)
	}
}

func SetAgentEnabledHandler(backend AgentCatalogBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req setAgentEnabledRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		item, err := backend.SetAgentCatalogEnabled(chi.URLParam(r, "id"), req.Enabled)
		if err != nil {
			http.Error(w, err.Error(), statusForAgentCatalogError(err, http.StatusInternalServerError))
			return
		}
		writeHTTPJSON(w, http.StatusOK, item)
	}
}

func CreateCustomAgentHandler(backend AgentCatalogBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req agentcatalog.CustomAgentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		item, err := backend.CreateCustomAgentCatalog(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusCreated, item)
	}
}

func UpdateCustomAgentHandler(backend AgentCatalogBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req agentcatalog.CustomAgentRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		item, err := backend.UpdateCustomAgentCatalog(chi.URLParam(r, "id"), req)
		if err != nil {
			http.Error(w, err.Error(), statusForAgentCatalogError(err, http.StatusBadRequest))
			return
		}
		writeHTTPJSON(w, http.StatusOK, item)
	}
}

func DeleteCustomAgentHandler(backend AgentCatalogBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if err := backend.DeleteCustomAgentCatalog(id); err != nil {
			http.Error(w, err.Error(), statusForAgentCatalogError(err, http.StatusBadRequest))
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
	}
}

func statusForAgentCatalogError(err error, defaultStatus int) int {
	if strings.Contains(err.Error(), "not found") {
		return http.StatusNotFound
	}
	return defaultStatus
}
