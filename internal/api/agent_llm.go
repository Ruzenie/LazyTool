package api

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type agentIntentRoute struct {
	Intent string `json:"intent"`
	Query  string `json:"query"`
}

type searchQueryExpansion struct {
	Queries []string `json:"queries"`
}

func (s *Server) routeAgentSearchIntent(ctx context.Context, message string) (string, bool) {
	if s.aiQueryExpansionEnabled() {
		if query, ok := s.llmAgentSearchIntent(ctx, message); ok {
			return query, true
		}
	}
	if shouldPerformAgentSearch(message) {
		return message, true
	}
	return "", false
}

func (s *Server) deepSearchEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled
}

func (s *Server) aiQueryExpansionEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled && s.cfg.Search.QueryExpansionEnabled
}

func (s *Server) aiRerankEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled && s.cfg.Search.RerankEnabled
}

func (s *Server) llmAgentSearchIntent(ctx context.Context, message string) (string, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return "", false
	}

	system := `你是 LazyTool 首页 AI 的意图路由器。只返回 JSON，不要 Markdown，不要解释。
格式：{"intent":"search|app_action|chat|discussion|automation","query":"用于搜索的短查询"}
判定规则：
- 用户在问 LazyTool 内部已有信息、任务/讨论/设备/文件/记录/位置/来源/最近内容时，intent=search。
- 用户让你“定位/找/看下/帮我看/在哪/有没有”某个对象、材料、实验、记录、文件或内容时，即使没有出现“搜索/查找”二字，也先 intent=search，不要先反问。
- 用户要求打开页面、设置、启动/关闭应用、杀进程、运行执行器或创建规则时，intent=app_action 或 automation。
- 用户明确要发起多 Agent 讨论时，intent=discussion。
- 普通闲聊或无法判断时，intent=chat。
- 只有 intent=search 时填写 query；query 用用户问题中最适合检索的实体和目的，尽量短。`
	text, err := llmClient.Chat(ctx, providerName, model, system, "用户输入："+message, 120)
	if err != nil {
		return "", false
	}
	var route agentIntentRoute
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &route); err != nil {
		return "", false
	}
	if strings.ToLower(strings.TrimSpace(route.Intent)) != "search" {
		return "", false
	}
	query := strings.TrimSpace(route.Query)
	if query == "" {
		query = message
	}
	return query, true
}

func (s *Server) llmSearchQueryExpansion(ctx context.Context, query string) []string {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	s.cfgMu.RLock()
	llmClient := s.llmClient
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return nil
	}

	system := `你是 LazyTool 本地搜索引擎的查询理解器。只返回 JSON，不要 Markdown，不要解释。
格式：{"queries":["检索词1","检索词2","检索词3"]}
任务：把用户的自然语言问题改写成适合本地代码、文件路径、模块名、配置名和文档内容检索的短查询。
要求：
- 保留用户原始实体。
- 为中文产品词补充常见英文工程命名。
- 为“模块/功能/页面/设置/服务”等说法补充可能的目录、文件、类型或 API 名。
- 不要回答问题，只生成最多 5 条检索式。
- 每条检索式 2 到 8 个词，避免长句。`
	prompt := "用户查询：" + query
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 220)
	if err != nil {
		return nil
	}
	var expansion searchQueryExpansion
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &expansion); err != nil {
		return nil
	}
	return expansion.Queries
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
{"message":"给用户看的简短回复","actions":[{"type":"navigate","target":"home|devices|rules|discussion|agents|tasks|settings"},{"type":"open_settings","target":"general|api|agent-library|backend|notifications|about"},{"type":"start_rule"},{"type":"start_discussion","payload":{"topic":"讨论主题","max_rounds":"3"}},{"type":"confirm_kill_process","payload":{"pid":"1234","name":"进程名","device_id":"local-mac","force":"false"}},{"type":"run_executor","payload":{"executor":"codex|claude-code|opencode","prompt":"要交给执行器的任务","workdir":""}},{"type":"automation_request","payload":{"capability":"macos.open_app|browser.open_url|dev.run_cli_task|lark.open_search|shortcut.run|macos.read_frontmost_context","target":"目标应用或工具","url":"https://example.com","prompt":"任务内容","query":"搜索关键词","shortcut":"快捷指令名称","device_id":"local-mac"}},{"type":"refresh","target":"devices|agents|tasks"}]}

约束：
- 只能直接执行 LazyTool 内部页面和工作流；外部动作只能返回 automation_request 预览请求，等待用户确认。
- 不要编造已经执行的外部操作。
- 用户想控制外部应用、打开 URL、运行快捷指令、读取当前窗口上下文或驱动开发 CLI 时，用 automation_request。
- automation_request 只描述 capability 和参数，不要生成脚本，不要声称已经执行。
- automation_request 的 target 字段必须使用用户原文中的应用名称，不要自行推断或补充后缀。
- 外部应用动作必须等待 LazyTool 展示预览并由用户确认。
- 用户想配置模型/API 时，用 navigate settings + open_settings api；用户想管理、启停或自定义 Agent 时，用 navigate settings + open_settings agent-library。
- 用户想自动化或创建规则时，用 navigate rules + start_rule。
- 用户想看设备或状态时，用 navigate devices + refresh devices。
- 用户想看任务历史时，用 navigate tasks + refresh tasks。
- 用户想讨论方案，或明确说创建/新建/开始/发起讨论时，用 navigate discussion + start_discussion；start_discussion 必须在 payload.topic 填入从用户输入提炼出的讨论主题。
- 只有用户明确要求终止/杀死进程时，才可以返回 confirm_kill_process；必须使用已知 PID，并等待用户点击确认。
- 用户明确要求调用 Codex、Claude Code 或 OpenCode 时，用 run_executor，这会启动 LazyTool 托管会话；不要替用户编造执行结果。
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
	text = extractJSONObject(text)
	var response AgentChatResponse
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		return AgentChatResponse{}, err
	}
	return response, nil
}

func extractJSONObject(text string) string {
	text = strings.TrimSpace(text)
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		return text[start : end+1]
	}
	return text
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
