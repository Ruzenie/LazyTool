package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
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

func (s *Server) llmAgentResponse(ctx context.Context, req AgentChatRequest, knowledge []AgentKnowledgeItem) (AgentChatResponse, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return AgentChatResponse{}, false
	}

	system := `你是 LazyTool 的应用驱动 AI。你的任务是理解用户意图，并返回可以驱动整个应用的结构化动作。

必须只返回 JSON，不要 Markdown，不要解释 JSON 外的内容。格式：
{"message":"给用户看的简短回复","actions":[{"type":"navigate","target":"home|devices|rules|discussion|tasks|settings"},{"type":"open_settings","target":"general|api|backend|notifications|about"},{"type":"start_rule"},{"type":"start_discussion","payload":{"topic":"讨论主题","max_rounds":"3"}},{"type":"confirm_kill_process","payload":{"pid":"1234","name":"进程名","device_id":"local-mac","force":"false"}},{"type":"run_executor","payload":{"executor":"codex|claude-code|opencode|script","prompt":"要交给执行器的任务","workdir":""}},{"type":"automation_request","payload":{"capability":"macos.open_app|browser.open_url|dev.run_cli_task|lark.open_search|shortcut.run|macos.read_frontmost_context","target":"目标应用或工具","url":"https://example.com","prompt":"任务内容","query":"搜索关键词","shortcut":"快捷指令名称","device_id":"local-mac"}},{"type":"refresh","target":"devices|tasks"}]}

约束：
- 只能直接执行 LazyTool 内部页面和工作流；外部动作只能返回 automation_request 预览请求，等待用户确认。
- 不要编造已经执行的外部操作。
- 用户想控制外部应用、打开 URL、运行快捷指令、读取当前窗口上下文或驱动开发 CLI 时，用 automation_request。
- automation_request 只描述 capability 和参数，不要生成脚本，不要声称已经执行。
- automation_request 的 target 字段必须使用用户原文中的应用名称，不要自行推断或补充后缀。
- 外部应用动作必须等待 LazyTool 展示预览并由用户确认。
- 用户想配置模型/API 时，用 navigate settings + open_settings api。
- 用户想自动化或创建规则时，用 navigate rules + start_rule。
- 用户想看设备或状态时，用 navigate devices + refresh devices。
- 用户想看任务历史时，用 navigate tasks + refresh tasks。
- 用户想讨论方案，或明确说创建/新建/开始/发起讨论时，用 navigate discussion + start_discussion；start_discussion 必须在 payload.topic 填入从用户输入提炼出的讨论主题。
- 只有用户明确要求终止/杀死进程时，才可以返回 confirm_kill_process；必须使用已知 PID，并等待用户点击确认。
- 用户明确要求调用 Codex、Claude Code、OpenCode 或脚本执行时，用 run_executor；不要替用户编造执行结果。
- 如果只是闲聊或问题不明确，可以不返回 actions。`

	prompt := buildAgentPrompt(req, knowledge)
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 700)
	if err != nil {
		return AgentChatResponse{}, false
	}
	response, err := parseAgentJSON(text)
	if err != nil || strings.TrimSpace(response.Message) == "" {
		return AgentChatResponse{}, false
	}
	response.Provider = providerName
	response.Actions = normalizeAgentActions(response.Actions)
	return response, true
}

func buildAgentPrompt(req AgentChatRequest, knowledge []AgentKnowledgeItem) string {
	var b strings.Builder
	b.WriteString("当前应用知识：\n")
	for _, item := range knowledge {
		b.WriteString("- ")
		b.WriteString(item.Title)
		b.WriteString(": ")
		b.WriteString(item.Content)
		b.WriteString("\n")
	}
	if len(req.History) > 0 {
		b.WriteString("\n最近对话：\n")
		start := len(req.History) - 8
		if start < 0 {
			start = 0
		}
		for _, item := range req.History[start:] {
			b.WriteString(item.Role)
			b.WriteString(": ")
			b.WriteString(item.Content)
			b.WriteString("\n")
		}
	}
	b.WriteString("\n用户当前输入：")
	b.WriteString(req.Message)
	return b.String()
}

func parseAgentJSON(text string) (AgentChatResponse, error) {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		text = text[start : end+1]
	}
	var response AgentChatResponse
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		return AgentChatResponse{}, err
	}
	return response, nil
}

func firstConfiguredProvider(providers map[string]config.Provider) (string, config.Provider) {
	names := make([]string, 0, len(providers))
	for name, provider := range providers {
		if strings.TrimSpace(provider.APIKey) != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "", config.Provider{}
	}
	return names[0], providers[names[0]]
}

func configuredAgentProvider(agent config.AgentConfig, providers map[string]config.Provider) (string, config.Provider, string) {
	providerName := strings.TrimSpace(agent.Provider)
	if providerName == "" {
		return "", config.Provider{}, ""
	}
	provider, ok := providers[providerName]
	if !ok || strings.TrimSpace(provider.APIKey) == "" {
		return "", config.Provider{}, ""
	}
	model := strings.TrimSpace(agent.Model)
	if model == "" {
		return "", config.Provider{}, ""
	}
	return providerName, provider, model
}

func agentConfigResponse(agent config.AgentConfig, providers map[string]config.Provider) AgentConfigResponse {
	providerName, _, model := configuredAgentProvider(agent, providers)
	return AgentConfigResponse{
		Provider: strings.TrimSpace(agent.Provider),
		Model:    strings.TrimSpace(agent.Model),
		Ready:    providerName != "" && model != "",
	}
}
