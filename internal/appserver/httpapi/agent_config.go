package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
)

type AgentConfigBackend interface {
	AgentConfigSelection() (provider string, model string, ready bool)
	UpdateAgentConfigSelection(provider, model string) (selectedProvider string, selectedModel string, ready bool, err error)
}

type agentConfigRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type agentConfigResponse struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Ready    bool   `json:"ready"`
}

func GetAgentConfigHandler(backend AgentConfigBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		provider, model, ready := backend.AgentConfigSelection()
		writeHTTPJSON(w, http.StatusOK, agentConfigResponse{Provider: provider, Model: model, Ready: ready})
	}
}

func UpdateAgentConfigHandler(backend AgentConfigBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req agentConfigRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		provider, model, ready, err := backend.UpdateAgentConfigSelection(strings.TrimSpace(req.Provider), strings.TrimSpace(req.Model))
		if err != nil {
			http.Error(w, err.Error(), statusForAgentConfigError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, agentConfigResponse{Provider: provider, Model: model, Ready: ready})
	}
}

func statusForAgentConfigError(err error) int {
	switch err.Error() {
	case "agent provider not found", "agent provider has no API key", "agent model is required":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
