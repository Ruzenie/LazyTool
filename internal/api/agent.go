package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type AgentChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type AgentChatRequest struct {
	Message string             `json:"message"`
	History []AgentChatMessage `json:"history"`
}

type AgentConfigRequest struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

type AgentConfigResponse struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Ready    bool   `json:"ready"`
}

type AgentAction struct {
	Type    string            `json:"type"`
	Target  string            `json:"target,omitempty"`
	Payload map[string]string `json:"payload,omitempty"`
}

type AgentKnowledgeItem struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

type AgentChatResponse struct {
	Message   string               `json:"message"`
	Actions   []AgentAction        `json:"actions"`
	Knowledge []AgentKnowledgeItem `json:"knowledge"`
	Provider  string               `json:"provider,omitempty"`
}

func (s *Server) GetAgentConfig(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	writeJSON(w, http.StatusOK, agentConfigResponse(s.cfg.Agent, s.cfg.Providers))
}

func (s *Server) UpdateAgentConfig(w http.ResponseWriter, r *http.Request) {
	var req AgentConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	req.Provider = strings.TrimSpace(req.Provider)
	req.Model = strings.TrimSpace(req.Model)

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	if req.Provider != "" {
		provider, ok := s.cfg.Providers[req.Provider]
		if !ok {
			http.Error(w, "agent provider not found", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(provider.APIKey) == "" {
			http.Error(w, "agent provider has no API key", http.StatusBadRequest)
			return
		}
		if req.Model == "" {
			http.Error(w, "agent model is required", http.StatusBadRequest)
			return
		}
	}

	s.cfg.Agent = config.AgentConfig{
		Provider: req.Provider,
		Model:    req.Model,
	}
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, agentConfigResponse(s.cfg.Agent, s.cfg.Providers))
}

func (s *Server) AgentChat(w http.ResponseWriter, r *http.Request) {
	var req AgentChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		http.Error(w, "message is required", http.StatusBadRequest)
		return
	}

	knowledge := s.agentKnowledge()
	if response, ok := s.localProcessControlResponse(req.Message); ok {
		response.Knowledge = knowledge
		writeJSON(w, http.StatusOK, response)
		return
	}
	response, ok := s.llmAgentResponse(r.Context(), req, knowledge)
	if !ok {
		response = heuristicAgentResponse(req.Message)
	}
	response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
	response.Knowledge = knowledge
	writeJSON(w, http.StatusOK, response)
}

