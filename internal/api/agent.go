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
	SessionID string             `json:"session_id,omitempty"`
	Message   string             `json:"message"`
	History   []AgentChatMessage `json:"history"`
	Memory    AgentSessionMemory `json:"memory,omitempty"`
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
	Title        string `json:"title"`
	Content      string `json:"content"`
	URI          string `json:"uri,omitempty"`
	SourceTitle  string `json:"source_title,omitempty"`
	SourceType   string `json:"source_type,omitempty"`
	RelativePath string `json:"relative_path,omitempty"`
	ParentPath   string `json:"parent_path,omitempty"`
}

type AgentChatResponse struct {
	Message         string                `json:"message"`
	Actions         []AgentAction         `json:"actions"`
	Knowledge       []AgentKnowledgeItem  `json:"knowledge"`
	Provider        string                `json:"provider,omitempty"`
	SearchPerformed bool                  `json:"search_performed"`
	ResearchRunID   string                `json:"research_run_id,omitempty"`
	NeedsSelection  bool                  `json:"needs_selection"`
	SearchChoices   []search.SearchChoice `json:"search_choices,omitempty"`
	Pipeline        string                `json:"pipeline,omitempty"`
	Plan            []AgentPipelineStep   `json:"plan,omitempty"`
	SearchSteps     []agentSearchStep     `json:"search_steps,omitempty"`
	Memory          AgentSessionMemory    `json:"memory,omitempty"`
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

	knowledge := s.safeAgentKnowledge()
	routeMessage, forceSearchRoute := resolveAgentFollowupMessage(req)
	route := RouteAgentRequest(routeMessage)
	if forceSearchRoute {
		route.Intent = AgentIntentSearch
		route.Steps = nil
	}
	route = s.refineResearchRouteWithLLM(r.Context(), req.Message, route)
	switch route.Intent {
	case AgentIntentResearch:
		response := s.startAgentResearchResponse(r.Context(), req)
		writeJSON(w, http.StatusOK, response)
		return
	case AgentIntentAction:
		if response, ok := s.localProcessControlResponse(req.Message); ok {
			response.Knowledge = knowledge
			response.SearchPerformed = false
			response.Pipeline = string(AgentIntentAction)
			response.Memory = memoryForAgentResponse(req, response)
			writeJSON(w, http.StatusOK, response)
			return
		}
		response := heuristicAgentResponse(req.Message)
		response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
		response.Knowledge = knowledge
		response.SearchPerformed = false
		response.Pipeline = string(AgentIntentAction)
		response.Memory = memoryForAgentResponse(req, response)
		writeJSON(w, http.StatusOK, response)
		return
	case AgentIntentSearch:
		if s.shouldRouteToResearch(req.Message, route) {
			response := s.startAgentResearchResponse(r.Context(), req)
			writeJSON(w, http.StatusOK, response)
			return
		}
		if response, ok := s.agentSearchResponseForRoute(route); ok {
			response.Pipeline = string(AgentIntentSearch)
			response.Memory = memoryForAgentResponse(req, response)
			writeJSON(w, http.StatusOK, response)
			return
		}
	case AgentIntentWorkflow:
		response := heuristicAgentResponse(req.Message)
		response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
		response.Knowledge = knowledge
		response.SearchPerformed = false
		response.Pipeline = string(AgentIntentWorkflow)
		response.Memory = memoryForAgentResponse(req, response)
		writeJSON(w, http.StatusOK, response)
		return
	case AgentIntentMixed:
		if response, ok := s.agentMixedResponse(req, route, knowledge); ok {
			response.Memory = memoryForAgentResponse(req, response)
			writeJSON(w, http.StatusOK, response)
			return
		}
	}

	if s.shouldRouteToResearch(req.Message, route) {
		response := s.startAgentResearchResponse(r.Context(), req)
		writeJSON(w, http.StatusOK, response)
		return
	}

	response, ok := s.llmAgentResponse(r.Context(), req, knowledge)
	if !ok {
		response = heuristicAgentResponse(req.Message)
	}
	response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
	response.Knowledge = knowledge
	response.SearchPerformed = false
	response.Pipeline = string(AgentIntentQA)
	response.Memory = memoryForAgentResponse(req, response)
	writeJSON(w, http.StatusOK, response)
}

func resolveAgentFollowupMessage(req AgentChatRequest) (string, bool) {
	message := strings.TrimSpace(req.Message)
	if message == "" || !isShortAgentFollowup(message) {
		return message, false
	}
	if context := agentMemorySearchContext(req.Memory); context != "" {
		return strings.TrimSpace(context + " " + message), true
	}
	if context := latestSearchContext(req.History); context != "" {
		return strings.TrimSpace(context + " " + message), true
	}
	return message, false
}

func isShortAgentFollowup(message string) bool {
	compact := compactSemanticText(message)
	if compact == "" || len([]rune(compact)) > 12 {
		return false
	}
	return containsAny(compact,
		"在哪里", "在哪", "哪里", "位置", "路径", "哪个文件", "哪一个", "哪个", "展开", "继续", "详细点", "说清楚",
	)
}

func latestSearchContext(history []AgentChatMessage) string {
	for i := len(history) - 1; i >= 0; i-- {
		item := history[i]
		content := strings.TrimSpace(item.Content)
		if content == "" {
			continue
		}
		if strings.EqualFold(item.Role, "user") && likelySearchContext(content) {
			return content
		}
		if strings.EqualFold(item.Role, "assistant") {
			if context := searchContextFromAssistant(content); context != "" {
				return context
			}
		}
	}
	return ""
}

func likelySearchContext(content string) bool {
	lower := strings.ToLower(content)
	return shouldPerformAgentSearch(content) || containsAny(lower, "internal/", "/api/", "lazytool")
}

func searchContextFromAssistant(content string) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	parts := []string{}
	for _, token := range strings.Fields(content) {
		token = strings.Trim(token, "，。；;：:,.!?！？[]()（）“”\"'")
		if strings.HasPrefix(token, "internal/") || strings.HasPrefix(token, "/api/") || strings.Contains(token, ".go") || strings.Contains(token, ".swift") {
			parts = append(parts, token)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(uniqueStrings(parts), " ")
}

func shouldPerformAgentSearch(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	if containsAny(lower, "打开", "关闭", "关掉", "退出", "杀死", "终止", "设置", "配置", "新建", "创建", "启动", "运行", "执行", "跳转", "刷新", "open ", "close ", "kill ") {
		return false
	}
	return containsAny(lower, "搜索", "查找", "查询", "查一下", "查找一下", "找一下", "找下", "看下", "看看", "在哪", "在哪里", "哪里", "位置", "哪个", "哪台", "有没有", "资料", "引用", "来源", "最近", "什么", "为什么", "怎么", "如何", "where", "what", "why", "how", "search", "find", "lookup")
}

func (s *Server) agentSearchResponse(message string) (AgentChatResponse, bool) {
	return s.agentSearchResponseWithSource(message, "")
}

func (s *Server) agentSearchResponseForRoute(route AgentRoute) (AgentChatResponse, bool) {
	return s.agentSearchResponseWithSource(route.SearchQuery(), "")
}

func (s *Server) agentSearchResponseWithSource(message string, sourceID string) (AgentChatResponse, bool) {
	return s.agentSearchResponseImpl(message, sourceID, nil)
}

func (s *Server) agentSearchResponseImpl(message string, sourceID string, onStep func(agentSearchStep)) (AgentChatResponse, bool) {
	if s.searchStore == nil {
		return AgentChatResponse{}, false
	}
	if source, err := s.ensureDefaultAppSearchSource(s.searchStore); err == nil {
		_, _ = s.indexAppSearchSource(context.Background(), s.searchStore, source)
	}
	if onStep != nil {
		onStep(agentSearchStep{Kind: "thought", Summary: "正在检索「" + message + "」", OK: true})
	}
	req := search.QueryRequest{Query: message, Limit: 8, SourceID: sourceID}
	if sourceID == "" && isLocalFileSearchIntent(message) {
		req.SourceType = search.SourceFolder
		req.PathOnly = true
	}
	result, err := s.querySearch(context.Background(), s.searchStore, req)
	if err != nil || len(result.Hits) == 0 {
		// Literal/indexed search found nothing. Fall back to the agentic loop,
		// which reasons step-by-step over the live filesystem (sandboxed).
		deep := s.deepSearchEnabled()
		if agentic, ok := s.agenticSearchFallbackWithSteps(context.Background(), message, deep, onStep); ok {
			return agentic, true
		}
		if sourceID == "" && !s.hasEnabledFolderSearchSource() {
			return AgentChatResponse{
				Message:         "我只搜索了 LazyTool 内部数据，没有可检索的本机目录。请先添加要搜索的本机目录（例如某个项目文件夹）再试。",
				Actions:         []AgentAction{},
				Knowledge:       []AgentKnowledgeItem{},
				SearchPerformed: true,
			}, true
		}
		return AgentChatResponse{
			Message:         "没有找到足够证据，无法可靠回答这个问题。",
			Actions:         []AgentAction{},
			Knowledge:       []AgentKnowledgeItem{},
			SearchPerformed: true,
		}, true
	}
	if result.NeedsSelection {
		knowledge := make([]AgentKnowledgeItem, 0, len(result.Choices))
		for _, choice := range result.Choices {
			knowledge = append(knowledge, AgentKnowledgeItem{
				Title:        choice.RelativePath,
				Content:      choice.Snippet,
				SourceTitle:  choice.SourceTitle,
				SourceType:   string(search.SourceFolder),
				RelativePath: choice.RelativePath,
				ParentPath:   choice.ParentPath,
			})
		}
		return AgentChatResponse{
			Message:         "找到多个可能位置，请先选择一个文件或目录。",
			Actions:         []AgentAction{},
			Knowledge:       knowledge,
			SearchPerformed: true,
			NeedsSelection:  true,
			SearchChoices:   result.Choices,
		}, true
	}
	hits := pruneAgentSearchHits(message, result.Hits)
	if len(hits) == 0 {
		return AgentChatResponse{
			Message:         "没有找到足够具体的证据，无法可靠回答这个问题。",
			Actions:         []AgentAction{},
			Knowledge:       []AgentKnowledgeItem{},
			SearchPerformed: true,
		}, true
	}
	citations := make([]SearchCitation, 0, len(hits))
	knowledge := make([]AgentKnowledgeItem, 0, len(hits))
	for _, hit := range hits {
		citations = append(citations, SearchCitation{
			CitationID: hit.CitationID,
			Title:      hit.Title,
			URI:        hit.URI,
			Snippet:    hit.Snippet,
		})
		knowledge = append(knowledge, AgentKnowledgeItem{
			Title:        hit.Title,
			Content:      hit.Snippet,
			URI:          hit.URI,
			SourceTitle:  hit.SourceTitle,
			SourceType:   hit.SourceType,
			RelativePath: hit.RelativePath,
			ParentPath:   hit.ParentPath,
		})
	}
	if onStep != nil {
		onStep(agentSearchStep{Kind: "thought", Summary: "正在综合答案", OK: true})
	}
	return AgentChatResponse{
		Message:         s.synthesizeSearchAnswer(context.Background(), message, citations, s.deepSearchEnabled(), onStep),
		Actions:         []AgentAction{},
		Knowledge:       knowledge,
		SearchPerformed: true,
	}, true
}

func isLocalFileSearchIntent(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	if containsAny(lower, "lazytool", "模块", "设置", "讨论", "agent", "api", "任务", "设备", "规则") {
		return false
	}
	return containsAny(lower,
		"文件夹", "文件", "目录", "路径", "素材", "图片", "视频", "地图", "渲染", "prefab", "scene", "texture", "asset", ".png", ".jpg", ".jpeg", ".mp4", ".mov", ".unity",
	)
}

func (s *Server) agentMixedResponse(req AgentChatRequest, route AgentRoute, knowledge []AgentKnowledgeItem) (AgentChatResponse, bool) {
	response := AgentChatResponse{
		Message:   "我会按步骤处理：先查证据，再准备需要确认的动作。",
		Actions:   []AgentAction{},
		Knowledge: []AgentKnowledgeItem{},
		Pipeline:  string(AgentIntentMixed),
		Plan:      route.Steps,
	}
	for _, step := range route.Steps {
		switch step.Intent {
		case AgentIntentSearch:
			if searchResponse, ok := s.agentSearchResponseForRoute(route); ok {
				response.Knowledge = searchResponse.Knowledge
				response.SearchPerformed = searchResponse.SearchPerformed
				response.NeedsSelection = searchResponse.NeedsSelection
				response.SearchChoices = searchResponse.SearchChoices
				if strings.TrimSpace(searchResponse.Message) != "" {
					response.Message = searchResponse.Message + "\n\n下一步我可以继续处理需要确认的动作。"
				}
			}
		case AgentIntentAction:
			actionResponse := heuristicAgentResponse(req.Message)
			response.Actions = append(response.Actions, nonDestructiveActions(actionResponse.Actions)...)
		case AgentIntentWorkflow:
			workflowResponse := heuristicAgentResponse(req.Message)
			response.Actions = append(response.Actions, nonDestructiveActions(ensureAgentIntentActions(req.Message, workflowResponse.Actions))...)
		}
	}
	if len(response.Knowledge) == 0 {
		response.Knowledge = knowledge
	}
	response.Actions = filterAgentActionsForMessage(req.Message, response.Actions)
	return response, true
}

func nonDestructiveActions(actions []AgentAction) []AgentAction {
	out := []AgentAction{}
	for _, action := range normalizeAgentActions(actions) {
		switch action.Type {
		case "confirm_kill_process", "automation_request", "run_executor":
			continue
		default:
			out = append(out, action)
		}
	}
	return out
}

func pruneAgentSearchHits(query string, hits []search.Hit) []search.Hit {
	if len(hits) <= 1 {
		return pruneOverbroadProjectStructureHits(query, hits)
	}
	hits = pruneOperationalSearchNoise(query, hits)
	if len(hits) <= 1 {
		return pruneOverbroadProjectStructureHits(query, hits)
	}
	first := hits[0]
	if first.SourceType != string(search.SourceApp) || !strings.HasPrefix(first.URI, "lazytool://knowledge/") {
		return pruneOverbroadProjectStructureHits(query, hits)
	}
	if strongKnowledgeHit(query, first, hits[1]) {
		return pruneOverbroadProjectStructureHits(query, hits[:1])
	}
	return pruneOverbroadProjectStructureHits(query, hits)
}

func pruneOperationalSearchNoise(query string, hits []search.Hit) []search.Hit {
	if len(hits) <= 1 {
		return hits
	}
	keepDevices := isDeviceSearchIntent(query)
	keepTasks := isTaskSearchIntent(query)
	filtered := make([]search.Hit, 0, len(hits))
	for _, hit := range hits {
		if !keepDevices && isDeviceSearchHit(hit) {
			continue
		}
		if !keepTasks && isTaskSearchHit(hit) {
			continue
		}
		filtered = append(filtered, hit)
	}
	if len(filtered) == 0 {
		return hits
	}
	return filtered
}

func isDeviceSearchHit(hit search.Hit) bool {
	return strings.HasPrefix(hit.URI, "lazytool://devices/") ||
		strings.HasPrefix(hit.URI, "lazytool://knowledge/") && compactSemanticText(hit.Title) == "设备状态"
}

func isTaskSearchHit(hit search.Hit) bool {
	titleKey := compactSemanticText(hit.Title)
	return strings.HasPrefix(hit.URI, "lazytool://tasks/") ||
		strings.HasPrefix(hit.URI, "lazytool://knowledge/") && (titleKey == "最近任务" || titleKey == "任务历史")
}

func pruneOverbroadProjectStructureHits(query string, hits []search.Hit) []search.Hit {
	if len(hits) == 0 {
		return hits
	}
	specific := make([]search.Hit, 0, len(hits))
	for _, hit := range hits {
		if isOverbroadProjectStructureHit(query, hit) {
			continue
		}
		specific = append(specific, hit)
	}
	if len(specific) == 0 {
		return hits
	}
	return specific
}

func isOverbroadProjectStructureHit(query string, hit search.Hit) bool {
	if !strings.HasPrefix(hit.URI, "lazytool://project-structure/") {
		return false
	}
	if strings.TrimSpace(hit.RelativePath) != "" {
		return false
	}
	return !containsAny(strings.ToLower(query), "项目结构", "目录结构", "所有目录", "结构", "project structure")
}

func isDeviceSearchIntent(query string) bool {
	lower := strings.ToLower(strings.TrimSpace(query))
	if lower == "" {
		return false
	}
	return containsAny(lower,
		"设备", "电脑", "状态", "监控", "进程", "运行应用", "前台", "后台", "在线", "离线", "关闭", "停止", "杀死", "终止", "哪台", "pid", "ppid", "device", "process",
	)
}

func isTaskSearchIntent(query string) bool {
	lower := strings.ToLower(strings.TrimSpace(query))
	if lower == "" {
		return false
	}
	return containsAny(lower,
		"任务", "历史", "执行记录", "执行结果", "输出", "失败", "成功", "冒烟", "日志", "task", "history", "result", "output", "log",
	)
}

func strongKnowledgeHit(query string, first, second search.Hit) bool {
	queryKey := compactSemanticText(query)
	titleKey := compactSemanticText(first.Title)
	if titleKey != "" && strings.Contains(queryKey, titleKey) {
		return true
	}
	return first.Score < -8 && second.Score-first.Score > 5
}

func compactSemanticText(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(" ", "", "\t", "", "\n", "", "　", "", "-", "", "_", "")
	return replacer.Replace(value)
}

func (s *Server) hasEnabledFolderSearchSource() bool {
	if s == nil || s.searchStore == nil {
		return false
	}
	sources, err := s.searchStore.ListSources()
	if err != nil {
		return false
	}
	for _, source := range sources {
		if source.Type == search.SourceFolder && source.Enabled && strings.TrimSpace(source.Path) != "" {
			return true
		}
	}
	return false
}
