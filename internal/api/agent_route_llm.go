package api

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

// intentRouteDecision is the JSON returned by the routing LLM call. It is
// thicker than before: scope/allow_network/confidence let downstream pipelines
// stop re-guessing the same constraints.
type intentRouteDecision struct {
	Intent       string  `json:"intent"`
	Query        string  `json:"query"`
	Scope        string  `json:"scope"`
	AllowNetwork bool    `json:"allow_network"`
	Confidence   float64 `json:"confidence"`
	Reason       string  `json:"reason"`
}

// buildAgentRouteSystemPrompt generates the routing instruction from the
// registered pipelines so a newly registered pipeline becomes routable without
// editing this file. The intent list, descriptions, and few-shot examples all
// come from the registry.
func buildAgentRouteSystemPrompt() string {
	pipelines := orderedAgentPipelines()
	intents := make([]string, 0, len(pipelines))
	for _, p := range pipelines {
		intents = append(intents, string(p.Intent))
	}

	var b strings.Builder
	b.WriteString("你是 LazyTool 的意图路由器。只返回 JSON，不要 Markdown，不要解释。\n")
	b.WriteString("格式：{\"intent\":\"")
	b.WriteString(strings.Join(intents, "|"))
	b.WriteString("\",\"query\":\"用于下游处理的原始或改写问题\",\"scope\":\"local|project|global\",\"allow_network\":true|false,\"confidence\":0~1,\"reason\":\"简短原因\"}\n\n")

	b.WriteString("可选意图：\n")
	for _, p := range pipelines {
		if strings.TrimSpace(p.RouterHint) == "" {
			continue
		}
		b.WriteString("- ")
		b.WriteString(p.RouterHint)
		b.WriteString("\n")
	}

	b.WriteString("\n字段说明：\n")
	b.WriteString("- scope：search/research 的范围。local=LazyTool 自身数据或本机；project=当前项目工作目录；global=不限范围；拿不准留空。\n")
	b.WriteString("- allow_network：仅当用户明确允许或要求联网时为 true；research 通常为 true，其它意图一般为 false。\n")
	b.WriteString("- confidence：你对该判定的把握，0~1。\n\n")

	b.WriteString("判断要点：\n")
	b.WriteString("- 拿不准、问题偏知识性或开放性时，选 qa，不要默认 search。\n")
	b.WriteString("- 只有用户明确要查\"自己的数据/历史/文件\"时才选 search。\n")
	b.WriteString("- 用户明确说\"联网搜索/上网查/网上搜/网络调研/网页搜索/web search\"时必须选 research 且 allow_network=true。\n")
	b.WriteString("- 只有明确需要外部最新资料或用户明确要求联网时才选 research。\n")
	b.WriteString("- 用户想多角色讨论/共识/头脑风暴某个方案时选 discussion。\n")

	examples := make([]agentRouteExample, 0)
	for _, p := range pipelines {
		examples = append(examples, p.Examples...)
	}
	if len(examples) > 0 {
		b.WriteString("\n示例：\n")
		for _, ex := range examples {
			decision := intentRouteDecision{
				Intent:     string(ex.Intent),
				Query:      ex.Query,
				Reason:     ex.Reason,
				Confidence: 0.9,
			}
			if ex.Intent == AgentIntentResearch {
				decision.AllowNetwork = true
			}
			encoded, _ := json.Marshal(decision)
			b.WriteString("输入：")
			b.WriteString(ex.Input)
			b.WriteString(" → ")
			b.Write(encoded)
			b.WriteString("\n")
		}
	}

	return b.String()
}

// classifyAgentIntent asks the configured agent LLM to route the message into
// one of the registered pipelines. A pre-classifier (heuristicPreClassify) runs
// first: unambiguous structural signals short-circuit and skip the LLM; weaker
// signals become a hint that is fed into the prompt but can still be overridden
// by the model. Recent history is provided so the model can resolve short
// follow-ups into a self-contained query. Returns ok=false when no LLM is
// available or the call fails, so the caller can fall back to a structural route.
func (s *Server) classifyAgentIntent(ctx context.Context, message string, history []agentapi.ChatMessage) (AgentRoute, bool) {
	message = strings.TrimSpace(message)
	if message == "" {
		return AgentRoute{}, false
	}

	pre := heuristicPreClassify(message)
	if pre.ShortCircuit {
		return pre.Route, true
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

	text, err := llmClient.Chat(ctx, providerName, model, buildAgentRouteSystemPrompt(), buildRoutePrompt(message, history, pre.Hint), 220)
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
	route := AgentRoute{
		Intent:       intent,
		Query:        query,
		Scope:        normalizeAgentScope(decision.Scope),
		AllowNetwork: decision.AllowNetwork,
		Confidence:   decision.Confidence,
		Source:       "llm",
	}
	if intent == AgentIntentResearch {
		// Research is inherently networked; never let a stray false downgrade it.
		route.AllowNetwork = true
	}
	return route, true
}

// buildRoutePrompt includes a little recent context so the router can rewrite
// short follow-ups into a standalone query, plus an optional pre-classifier hint.
func buildRoutePrompt(message string, history []agentapi.ChatMessage, hint string) string {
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
	if strings.TrimSpace(hint) != "" {
		b.WriteString("启发式提示（可参考，但以你的判断为准）：")
		b.WriteString(hint)
		b.WriteString("\n\n")
	}
	b.WriteString("用户输入：")
	b.WriteString(message)
	return b.String()
}

// normalizeRoutedIntent maps the LLM's intent string to a registered pipeline.
// Intents that are not registered are rejected (returns "").
func normalizeRoutedIntent(value string) AgentPipelineIntent {
	intent := AgentPipelineIntent(strings.ToLower(strings.TrimSpace(value)))
	if knownAgentIntents()[intent] {
		return intent
	}
	return ""
}

// heuristicFallbackRoute is the offline path used only when no LLM can classify
// the message. It is deliberately conservative: only explicit operation verbs
// become actions. Everything else defaults to qa so ordinary questions that
// mention words like "方案" or "讨论" do not surface app-action buttons.
func heuristicFallbackRoute(message string) AgentRoute {
	trimmed := strings.TrimSpace(message)
	if hasExplicitOfflineActionIntent(trimmed) {
		return AgentRoute{Intent: AgentIntentAction, Query: trimmed, Source: "fallback"}
	}
	return AgentRoute{Intent: AgentIntentQA, Query: trimmed, Source: "fallback"}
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
