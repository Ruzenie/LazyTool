package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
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
	Message         string               `json:"message"`
	Actions         []AgentAction        `json:"actions"`
	Knowledge       []AgentKnowledgeItem `json:"knowledge"`
	Provider        string               `json:"provider,omitempty"`
	SearchPerformed bool                 `json:"search_performed"`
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
	searchPerformed := shouldPerformAgentSearch(req.Message)
	if searchPerformed {
		if response, ok := s.agentSearchResponse(req.Message); ok {
			writeJSON(w, http.StatusOK, response)
			return
		}
	}
	if response, ok := s.localProcessControlResponse(req.Message); ok {
		response.Knowledge = knowledge
		response.SearchPerformed = false
		writeJSON(w, http.StatusOK, response)
		return
	}
	response, ok := s.llmAgentResponse(r.Context(), req, knowledge)
	if !ok {
		response = heuristicAgentResponse(req.Message)
	}
	response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
	response.Knowledge = knowledge
	response.SearchPerformed = searchPerformed && len(response.Actions) == 0
	writeJSON(w, http.StatusOK, response)
}

func shouldPerformAgentSearch(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	if containsAny(lower, "打开", "关闭", "关掉", "退出", "杀死", "终止", "设置", "配置", "新建", "创建", "启动", "运行", "执行", "跳转", "刷新", "open ", "close ", "kill ") {
		return false
	}
	return containsAny(lower, "搜索", "查找", "查询", "查一下", "查找一下", "找一下", "资料", "引用", "来源", "最近", "什么", "为什么", "怎么", "如何", "where", "what", "why", "how", "search", "find", "lookup")
}

func (s *Server) agentSearchResponse(message string) (AgentChatResponse, bool) {
	if s.searchStore == nil {
		return AgentChatResponse{}, false
	}
	if source, err := s.ensureDefaultAppSearchSource(s.searchStore); err == nil {
		_, _ = s.indexAppSearchSource(context.Background(), s.searchStore, source)
	}
	result, err := s.searchStore.Query(context.Background(), search.QueryRequest{Query: message, Limit: 8})
	if err != nil || len(result.Hits) == 0 {
		return AgentChatResponse{
			Message:         "没有找到足够证据，无法可靠回答这个问题。",
			Actions:         []AgentAction{},
			Knowledge:       []AgentKnowledgeItem{},
			SearchPerformed: true,
		}, true
	}
	citations := make([]SearchCitation, 0, len(result.Hits))
	knowledge := make([]AgentKnowledgeItem, 0, len(result.Hits))
	for _, hit := range result.Hits {
		citations = append(citations, SearchCitation{
			CitationID: hit.CitationID,
			Title:      hit.Title,
			URI:        hit.URI,
			Snippet:    hit.Snippet,
		})
		knowledge = append(knowledge, AgentKnowledgeItem{
			Title:   hit.Title,
			Content: hit.Snippet,
		})
	}
	return AgentChatResponse{
		Message:         groundedAnswer(message, citations),
		Actions:         []AgentAction{},
		Knowledge:       knowledge,
		SearchPerformed: true,
	}, true
}
