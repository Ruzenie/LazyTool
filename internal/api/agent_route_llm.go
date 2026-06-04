package api

import (
	"context"
	"encoding/json"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"strings"
)

// intentRouteDecision is the JSON returned by the routing LLM call.
type intentRouteDecision struct {
	Intent string `json:"intent"`
	Query  string `json:"query"`
	Reason string `json:"reason"`
}

// agentRouteSystemPrompt keeps the routing instruction short and direction-only.
// It deliberately avoids long keyword lists — the model decides intent from
// meaning, and a few examples anchor the four categories.
const agentRouteSystemPrompt = `你是 LazyTool 的意图路由器。只返回 JSON，不要 Markdown，不要解释。
格式：{"intent":"qa|search|action|research","query":"用于下游处理的原始或改写问题","reason":"简短原因"}

四类意图：
- action：用户想操作 LazyTool 或本机（打开/关闭/切换页面、改设置、终止进程、运行执行器、打开外部应用或网址、运行快捷指令）。
- search：用户想查自己在 LazyTool 里的数据（历史任务、讨论记录、设备状态、应用内信息），或明确指向本机已配置的文件/目录。
- research：需要外部、联网、最新或第三方资料（产品/技术/论文/竞品调研、GitHub、网页来源）。
- qa：解释概念、知识问答、写作、闲聊，或仅凭模型自身知识就能回答、不需要查本地数据也不需要联网的问题。

判断要点：
- 拿不准、问题偏知识性或开放性时，选 qa，不要默认 search。
- 只有用户明确要查"自己的数据/历史/文件"时才选 search。
- 用户明确说"联网搜索/上网查/网上搜/网络调研/网页搜索/web search"时必须选 research，即使问题本身也可以直接回答。
- 只有明确需要外部最新资料或用户明确要求联网时才选 research。

示例：
输入：什么是 RAG，agent 如何落地 → {"intent":"qa","query":"什么是 RAG，agent 如何落地","reason":"知识性解释，无需查本地或联网"}
输入：联网搜索 agent 如何落地 → {"intent":"research","query":"agent 如何落地","reason":"用户明确要求联网搜索"}
输入：我上周派发的任务结果 → {"intent":"search","query":"上周派发的任务结果","reason":"查应用内任务历史"}
输入：打开飞书 → {"intent":"action","query":"打开飞书","reason":"操作外部应用"}
输入：调研下业界主流的向量数据库 → {"intent":"research","query":"业界主流向量数据库","reason":"需要联网调研外部资料"}`

// classifyAgentIntent asks the configured agent LLM to route the message into
// one of qa/search/action/research. Recent history is provided so the model can
// resolve short follow-ups ("在哪里？") into a self-contained query. Returns
// ok=false when no LLM is available or the call fails, so the caller can fall
// back to a minimal structural route.
func (s *Server) classifyAgentIntent(ctx context.Context, message string, history []agentapi.ChatMessage) (AgentRoute, bool) {
	message = strings.TrimSpace(message)
	if message == "" {
		return AgentRoute{}, false
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return AgentRoute{}, false
	}

	text, err := llmClient.Chat(ctx, providerName, model, agentRouteSystemPrompt, buildRoutePrompt(message, history), 160)
	if err != nil {
		return AgentRoute{}, false
	}
	var decision intentRouteDecision
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &decision); err != nil {
		return AgentRoute{}, false
	}
	intent := normalizeRoutedIntent(decision.Intent)
	if intent == "" {
		return AgentRoute{}, false
	}
	query := strings.TrimSpace(decision.Query)
	if query == "" {
		query = message
	}
	return AgentRoute{Intent: intent, Query: query}, true
}

// buildRoutePrompt includes a little recent context so the router can rewrite
// short follow-ups into a standalone query.
func buildRoutePrompt(message string, history []agentapi.ChatMessage) string {
	var b strings.Builder
	if n := len(history); n > 0 {
		start := n - 4
		if start < 0 {
			start = 0
		}
		b.WriteString("最近对话：\n")
		for _, item := range history[start:] {
			content := strings.TrimSpace(item.Content)
			if content == "" {
				continue
			}
			if len([]rune(content)) > 200 {
				content = string([]rune(content)[:200])
			}
			b.WriteString(item.Role)
			b.WriteString("：")
			b.WriteString(content)
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("用户输入：")
	b.WriteString(message)
	return b.String()
}

// normalizeRoutedIntent maps the LLM's intent string to a known pipeline.
func normalizeRoutedIntent(value string) AgentPipelineIntent {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "action":
		return AgentIntentAction
	case "search":
		return AgentIntentSearch
	case "research":
		return AgentIntentResearch
	case "qa":
		return AgentIntentQA
	default:
		return ""
	}
}

// heuristicFallbackRoute is the offline path used only when no LLM can classify
// the message. It is deliberately conservative: only explicit operation verbs
// become actions. Everything else defaults to qa so ordinary questions that
// mention words like "方案" or "讨论" do not surface app-action buttons.
func heuristicFallbackRoute(message string) AgentRoute {
	trimmed := strings.TrimSpace(message)
	if hasExplicitOfflineActionIntent(trimmed) {
		return AgentRoute{Intent: AgentIntentAction, Query: trimmed}
	}
	return AgentRoute{Intent: AgentIntentQA, Query: trimmed}
}

func hasExplicitOfflineActionIntent(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	if firstURL(lower) != "" || extractPID(lower) > 0 {
		return true
	}
	return containsAny(lower,
		"打开", "关闭", "关掉", "退出", "杀死", "终止", "强杀",
		"启动", "运行", "执行", "跳转", "刷新", "切到",
		"open ", "close ", "kill ",
		"新建讨论", "创建讨论", "发起讨论", "开始讨论", "开一个讨论", "建一个讨论",
		"新建规则", "创建规则", "添加规则", "加个规则", "创建自动化", "新建自动化",
	)
}
