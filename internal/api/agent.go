package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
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
	response, ok := s.llmAgentResponse(r.Context(), req, knowledge)
	if !ok {
		response = heuristicAgentResponse(req.Message)
	}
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
{"message":"给用户看的简短回复","actions":[{"type":"navigate","target":"home|devices|rules|discussion|tasks|settings"},{"type":"open_settings","target":"general|api|backend|notifications|about"},{"type":"start_rule"},{"type":"start_discussion"},{"type":"kill_process","payload":{"pid":"1234","force":"false"}},{"type":"run_executor","payload":{"executor":"codex|claude-code|opencode|script","prompt":"要交给执行器的任务","workdir":""}},{"type":"refresh","target":"devices|tasks"}]}

约束：
- 只能控制 LazyTool 内部页面和工作流。
- 不要编造已经执行的外部操作。
- 用户想配置模型/API 时，用 navigate settings + open_settings api。
- 用户想自动化或创建规则时，用 navigate rules + start_rule。
- 用户想看设备或状态时，用 navigate devices + refresh devices。
- 用户想看任务历史时，用 navigate tasks + refresh tasks。
- 用户想讨论方案时，用 navigate discussion + start_discussion。
- 只有用户明确要求终止/杀死进程时，才可以返回 kill_process；必须使用已知 PID。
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

func normalizeAgentActions(actions []AgentAction) []AgentAction {
	cleaned := make([]AgentAction, 0, len(actions))
	for _, action := range actions {
		action.Type = strings.ToLower(strings.TrimSpace(action.Type))
		action.Target = strings.ToLower(strings.TrimSpace(action.Target))
		if action.Payload == nil {
			action.Payload = map[string]string{}
		}
		switch action.Type {
		case "navigate", "open_settings", "start_rule", "start_discussion", "kill_process", "run_executor", "refresh":
			cleaned = append(cleaned, action)
		}
	}
	return cleaned
}

func (s *Server) agentKnowledge() []AgentKnowledgeItem {
	items := []AgentKnowledgeItem{
		{Title: "导航页面", Content: "首页、设备监控、规则管理、讨论室、任务历史、设置。"},
		{Title: "设置分类", Content: "通用设置、API 设置、后端服务、通知设置、关于。"},
		{Title: "应用控制动作", Content: "可跳转页面、打开设置分类、刷新设备/任务、进入规则创建、进入新建讨论、按 PID 终止进程、派发任务给 codex/claude-code/opencode/script。"},
		{Title: "讨论室工作流", Content: "讨论室可新建讨论，为多个 AI 分配名称、职责、provider、model 和 system prompt，运行后展示多轮观点、共识分数和执行方案。"},
		{Title: "文档知识系统", Content: "当前版本使用应用状态和内置功能说明作为检索上下文；后续可接入文件索引、向量库和权限系统。"},
	}

	if devices, err := s.store.ListDevices(); err == nil {
		items = append(items, AgentKnowledgeItem{
			Title:   "设备状态",
			Content: summarizeDevices(devices),
		})
	}
	if tasks, err := s.store.ListTaskResults(8); err == nil {
		items = append(items, AgentKnowledgeItem{
			Title:   "最近任务",
			Content: summarizeTasks(tasks),
		})
	}

	s.cfgMu.RLock()
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if providerName == "" {
		items = append(items, AgentKnowledgeItem{Title: "模型配置", Content: "尚未单独配置应用驱动 AI，系统会使用本地规则执行基础应用控制。"})
	} else {
		items = append(items, AgentKnowledgeItem{Title: "模型配置", Content: fmt.Sprintf("应用驱动 AI 使用 provider：%s，model：%s。", providerName, model)})
	}
	return items
}

func summarizeDevices(devices []core.Device) string {
	if len(devices) == 0 {
		return "暂无设备。"
	}
	parts := make([]string, 0, len(devices))
	for _, device := range devices {
		var meta struct {
			Apps []struct {
				Name    string
				PID     int
				IsFront bool
			}
			Processes []struct {
				Name    string
				PID     int
				IsAgent bool
			}
		}
		_ = json.Unmarshal([]byte(device.Meta), &meta)
		agents := []string{}
		for _, process := range meta.Processes {
			if process.IsAgent {
				agents = append(agents, fmt.Sprintf("%s(pid:%d)", process.Name, process.PID))
			}
		}
		frontApp := ""
		for _, app := range meta.Apps {
			if app.IsFront {
				frontApp = fmt.Sprintf("，前台:%s(pid:%d)", app.Name, app.PID)
				break
			}
		}
		agentText := ""
		if len(agents) > 0 {
			agentText = "，AI进程:" + strings.Join(agents, "、")
		}
		parts = append(parts, fmt.Sprintf("%s(%s%s，应用:%d，进程:%d%s)", device.Name, device.Status, frontApp, len(meta.Apps), len(meta.Processes), agentText))
	}
	return strings.Join(parts, "、")
}

func summarizeTasks(tasks []core.TaskResult) string {
	if len(tasks) == 0 {
		return "暂无任务。"
	}
	parts := make([]string, 0, len(tasks))
	for _, task := range tasks {
		parts = append(parts, fmt.Sprintf("%s:%s", task.TaskID, task.Status))
	}
	return strings.Join(parts, "、")
}

func heuristicAgentResponse(message string) AgentChatResponse {
	lower := strings.ToLower(message)
	actions := []AgentAction{}
	addNavigate := func(target string) {
		actions = append(actions, AgentAction{Type: "navigate", Target: target, Payload: map[string]string{}})
	}
	addSettings := func(category string) {
		addNavigate("settings")
		actions = append(actions, AgentAction{Type: "open_settings", Target: category, Payload: map[string]string{}})
	}

	switch {
	case containsAny(lower, "api", "模型", "provider", "供应商", "key", "密钥"):
		addSettings("api")
	case containsAny(lower, "通知", "铃铛", "消息"):
		addSettings("notifications")
	case containsAny(lower, "后端", "服务", "端口", "日志"):
		addSettings("backend")
	case containsAny(lower, "kill", "杀死", "终止", "结束进程", "强杀"):
		if pid := extractPID(lower); pid > 0 {
			force := "false"
			if containsAny(lower, "强制", "强杀", "force", "kill -9") {
				force = "true"
			}
			actions = append(actions, AgentAction{Type: "kill_process", Payload: map[string]string{"pid": strconv.Itoa(pid), "force": force}})
		} else {
			addNavigate("devices")
		}
	case containsAny(lower, "codex", "claude code", "opencode"):
		executor := "codex"
		if strings.Contains(lower, "opencode") {
			executor = "opencode"
		} else if strings.Contains(lower, "claude") {
			executor = "claude-code"
		}
		actions = append(actions, AgentAction{
			Type: "run_executor",
			Payload: map[string]string{
				"executor": executor,
				"prompt":   message,
				"workdir":  "",
			},
		})
		addNavigate("tasks")
	case containsAny(lower, "设置", "配置"):
		addNavigate("settings")
	case containsAny(lower, "设备", "电脑", "状态", "监控"):
		addNavigate("devices")
		actions = append(actions, AgentAction{Type: "refresh", Target: "devices", Payload: map[string]string{}})
	case containsAny(lower, "任务", "历史", "执行记录"):
		addNavigate("tasks")
		actions = append(actions, AgentAction{Type: "refresh", Target: "tasks", Payload: map[string]string{}})
	case containsAny(lower, "规则", "自动化", "懒人", "帮我做", "创建"):
		addNavigate("rules")
		actions = append(actions, AgentAction{Type: "start_rule", Payload: map[string]string{}})
	case containsAny(lower, "讨论", "方案", "共识"):
		addNavigate("discussion")
		actions = append(actions, AgentAction{Type: "start_discussion", Payload: map[string]string{}})
	default:
		addNavigate("home")
	}

	return AgentChatResponse{
		Message: "我已经理解你的意图，会先在应用内完成可控操作；需要外部执行时会进入规则创建或任务流程。",
		Actions: normalizeAgentActions(actions),
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

func extractPID(value string) int {
	cleaned := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return ' '
	}, value)
	for _, field := range strings.Fields(cleaned) {
		pid, err := strconv.Atoi(field)
		if err == nil && pid > 1 {
			return pid
		}
	}
	return 0
}
