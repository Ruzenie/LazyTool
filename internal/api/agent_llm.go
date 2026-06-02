package api

import (
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type searchQueryExpansion struct {
	Queries []string `json:"queries"`
}

type researchRouteDecision struct {
	Intent     string  `json:"intent"`
	Query      string  `json:"query"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

func (s *Server) deepSearchEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled
}

// aiQueryExpansionEnabled reports whether the AI query-understanding step
// should run. It is no longer gated behind deep search: as long as an agent
// provider is configured, query understanding is on by default so that
// cross-language/semantic queries (e.g. "搜索模块" -> "search") can resolve.
// When no provider is available the search pipeline falls back to literal +
// n-gram matching automatically.
func (s *Server) aiQueryExpansionEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil || s.llmClient == nil {
		return false
	}
	providerName, _, model := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	return providerName != "" && model != ""
}

func (s *Server) aiRerankEnabled() bool {
	if s == nil || s.cfg == nil {
		return false
	}
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	return s.cfg != nil && s.cfg.Search.DeepSearchEnabled && s.cfg.Search.RerankEnabled
}

func (s *Server) refineResearchRouteWithLLM(ctx context.Context, message string, route AgentRoute) AgentRoute {
	if route.Intent == AgentIntentAction || route.Intent == AgentIntentWorkflow || route.Intent == AgentIntentMixed {
		return route
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return route
	}
	if s.shouldRouteToResearch(message, route) {
		route.Intent = AgentIntentResearch
		route.Query = message
		route.Steps = nil
		return route
	}

	lower := strings.ToLower(message)
	if route.Intent == AgentIntentSearch && (looksLikeLocalLazyToolSearch(lower) || isLocalFileSearchIntent(message)) {
		return route
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return route
	}

	system := `你是 LazyTool 的联网研究路由器。只返回 JSON，不要 Markdown，不要解释。
格式：{"intent":"research|keep","query":"用于联网研究的原始问题或改写问题","confidence":0.0,"reason":"简短原因"}
判断任务：识别用户是否需要联网研究。
必须返回 intent=research 的情况：
- 需要外部网页、当前资料、竞品/产品/技术/论文/学术调研、GitHub/开源项目对比、引用来源、方案调研。
必须返回 intent=keep 的情况：
- 打开/关闭/运行/终止应用或进程。
- 创建工作流、发起讨论、派发任务。
- 查 LazyTool、本地项目、本地文件、本地模块、设置、配置、历史讨论、任务记录的位置或内容。
- 普通闲聊或不需要外部资料的问题。
只有较确定需要联网资料时才返回 research。`
	prompt := "用户输入：" + message + "\n当前规则路由：" + string(route.Intent)
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 220)
	if err != nil {
		return route
	}
	var decision researchRouteDecision
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &decision); err != nil {
		return route
	}
	if strings.EqualFold(strings.TrimSpace(decision.Intent), string(AgentIntentResearch)) && decision.Confidence >= 0.55 {
		route.Intent = AgentIntentResearch
		route.Query = firstNonEmpty(decision.Query, message)
		route.Steps = nil
	}
	return route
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
- 普通“找一下/找下/搜索/查找 文件或资料”是 LazyTool 本地搜索，不要臆测成飞书、浏览器或其他外部应用动作。
- 只有用户明确说“飞书/Lark/多维表/云文档/妙记”时，才可以返回 capability=lark.open_search。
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
	response.Actions = filterAgentActionsForMessage(req.Message, response.Actions)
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
