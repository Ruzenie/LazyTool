package api

import (
	"context"
	"encoding/json"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"sort"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type searchQueryExpansion struct {
	Queries []string `json:"queries"`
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

func (s *Server) llmAgentResponse(ctx context.Context, req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem) (agentapi.ChatResponse, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" {
		return agentapi.ChatResponse{}, false
	}

	system := `你是 LazyTool 的应用驱动 AI。你的任务是理解用户意图，并返回可以驱动整个应用的结构化动作。

必须只返回 JSON，不要 Markdown，不要解释 JSON 外的内容。格式：
{"message":"给用户看的简短回复","actions":[{"type":"navigate","target":"home|devices|workflows|discussion|agents|tasks|settings"},{"type":"open_settings","target":"general|api|agent-library|backend|notifications|about"},{"type":"start_discussion","payload":{"topic":"讨论主题","max_rounds":"3"}},{"type":"confirm_kill_process","payload":{"pid":"1234","name":"进程名","device_id":"local-mac","force":"false"}},{"type":"run_executor","payload":{"executor":"codex|claude-code|opencode","prompt":"要交给执行器的任务","workdir":""}},{"type":"automation_request","payload":{"capability":"macos.open_app|browser.open_url|dev.run_cli_task|lark.open_search|shortcut.run|macos.read_frontmost_context","target":"目标应用或工具","url":"https://example.com","prompt":"任务内容","query":"搜索关键词","shortcut":"快捷指令名称","device_id":"local-mac"}},{"type":"refresh","target":"devices|agents|tasks"}]}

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
- 用户想查看或手动配置工作流时，用 navigate workflows。用户明确要求生成、创建或编排工作流时，应走 v2 工作流草稿链路，不要在 v1 JSON 中伪造草稿。
- 用户想看设备或状态时，用 navigate devices + refresh devices。
- 用户想看任务历史时，用 navigate tasks + refresh tasks。
- 用户想讨论方案，或明确说创建/新建/开始/发起讨论时，用 navigate discussion + start_discussion；start_discussion 必须在 payload.topic 填入从用户输入提炼出的讨论主题。
- 只有用户明确要求终止/杀死进程时，才可以返回 confirm_kill_process；必须使用已知 PID，并等待用户点击确认。
- 用户明确要求调用 Codex、Claude Code 或 OpenCode 时，用 run_executor，这会启动 LazyTool 托管会话；不要替用户编造执行结果。
- 如果只是闲聊或问题不明确，可以不返回 actions。`

	prompt := buildAgentPrompt(req, knowledge)
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 700)
	if err != nil {
		return agentapi.ChatResponse{}, false
	}
	response, err := parseAgentJSON(text)
	if err != nil || strings.TrimSpace(response.Message) == "" {
		return agentapi.ChatResponse{}, false
	}
	response.Provider = providerName
	response.Actions = filterAgentActionsForMessage(req.Message, response.Actions)
	return response, true
}

func (s *Server) llmAgentQAResponse(ctx context.Context, req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem) (agentapi.ChatResponse, bool) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return agentapi.ChatResponse{}, false
	}

	useAppContext := qaNeedsAppContext(req)
	system := qaSystemPrompt(useAppContext)

	text, err := llmClient.Chat(ctx, providerName, model, system, buildAgentQAPrompt(req, knowledge, useAppContext), 900)
	if err != nil {
		return agentapi.ChatResponse{}, false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return agentapi.ChatResponse{}, false
	}
	if response, err := parseAgentJSON(text); err == nil && strings.TrimSpace(response.Message) != "" {
		text = strings.TrimSpace(response.Message)
	}
	return agentapi.ChatResponse{
		Message:  text,
		Actions:  []agentapi.Action{},
		Provider: providerName,
	}, true
}

func qaSystemPrompt(useAppContext bool) string {
	if useAppContext {
		return `你是 LazyTool 的普通问答助手。直接回答用户当前问题。

约束：
- 只输出自然语言答案，不要返回 JSON 或结构化动作。
- 可以使用简洁 Markdown；需要代码时使用 fenced code block。
- 可以结合提供的应用知识解释 LazyTool 的能力、页面、规则、任务、搜索、讨论或自动化流程。
- 不要声称已经创建、打开、发起或执行任何 LazyTool 页面和工作流；涉及执行时只说明用户可以怎么做。`
	}
	return `你是通用问答助手。直接回答用户当前问题。

约束：
- 只输出自然语言答案，不要返回 JSON 或结构化动作。
- 可以使用简洁 Markdown；需要代码时使用 fenced code block。
- 不要把普通概念题、架构题、写作题或闲聊自动套进某个具体产品、应用、本机工具、规则、任务或工作流。
- 历史回答如果曾把普通问题套进产品语境，除非用户当前输入明确要求，否则忽略这种套用。
- 用户问概念、架构、落地方法、写作或闲聊时，按问题本身给出简洁可执行的解释。`
}

func buildAgentQAPrompt(req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem, includeAppContext bool) string {
	if includeAppContext {
		return buildAgentPrompt(req, knowledge)
	}
	var b strings.Builder
	if len(req.History) > 0 {
		b.WriteString("最近对话（仅用于理解代词和追问，不要继承未被当前输入明确要求的产品或本机语境）：\n")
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

func qaNeedsAppContext(req agentapi.ChatRequest) bool {
	if hasExplicitAppContext(req.Message) {
		return true
	}
	message := strings.TrimSpace(req.Message)
	if message == "" || !isShortAgentFollowup(message) {
		return false
	}
	for i := len(req.History) - 1; i >= 0 && i >= len(req.History)-4; i-- {
		if hasExplicitAppContext(req.History[i].Content) {
			return true
		}
	}
	return false
}

func hasExplicitAppContext(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	compact := compactSemanticText(value)
	if lower == "" {
		return false
	}
	return containsAny(lower,
		"lazytool", "lazy tool", "偷懒工具",
		"这个软件", "这个应用", "这个 app", "这个app",
		"本软件", "本应用", "本 app", "本app",
		"应用内", "app 内", "app内",
	) || containsAny(compact,
		"你这个工具", "这个工具怎么用", "这款工具", "这款软件", "这个产品",
	)
}

func buildAgentPrompt(req agentapi.ChatRequest, knowledge []agentapi.KnowledgeItem) string {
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

func parseAgentJSON(text string) (agentapi.ChatResponse, error) {
	text = extractJSONObject(text)
	var response agentapi.ChatResponse
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		return agentapi.ChatResponse{}, err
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
	if config.NormalizeProviderKind(provider.Kind) != "text" {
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
