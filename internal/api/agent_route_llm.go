package api

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	agrouter "github.com/ruzenie/lazy-tool/internal/agentruntime/router"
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
// classifyAgentIntent routes the message into one of the registered v1
// pipelines by delegating to the shared v2 router (internal/agentruntime/router)
// — the single source of truth for both the v1 sync endpoints and the v2 turn
// stream. The v2 router runs the shared heuristic pre-classifier, then the LLM
// classifier, then conservative normalization/QA-fallback; the resulting
// contract.AgentRoute is mapped back onto the v1 AgentRoute shape. Returns
// ok=false only when there is no usable message, so callers still have a
// minimal offline fallback.
func (s *Server) classifyAgentIntent(ctx context.Context, message string, history []agentapi.ChatMessage) (AgentRoute, bool) {
	message = strings.TrimSpace(message)
	if message == "" {
		return AgentRoute{}, false
	}
	router := agrouter.New(newAgentTurnClassifier(s))
	decided := router.Route(ctx, contract.AgentTurnRequest{Message: message})
	route := agentRouteFromContract(decided, message)
	return route, route.Intent != ""
}

// agentRouteFromContract maps a v2 contract.AgentRoute back onto the v1
// AgentRoute used by the legacy pipeline registry.
func agentRouteFromContract(decided contract.AgentRoute, fallbackQuery string) AgentRoute {
	intent := v1IntentForContractKind(decided.Kind)
	if intent == "" {
		intent = AgentIntentQA
	}
	query := strings.TrimSpace(decided.Query)
	if query == "" {
		query = strings.TrimSpace(fallbackQuery)
	}
	route := AgentRoute{
		Intent:       intent,
		Query:        query,
		Scope:        normalizeAgentScope(decided.Scope),
		AllowNetwork: decided.AllowNetwork,
		Confidence:   decided.Confidence,
		Source:       "router",
	}
	if intent == AgentIntentResearch {
		route.AllowNetwork = true
	}
	return route
}

func v1IntentForContractKind(kind contract.IntentKind) AgentPipelineIntent {
	switch kind {
	case contract.IntentKindQA:
		return AgentIntentQA
	case contract.IntentKindSearch:
		return AgentIntentSearch
	case contract.IntentKindResearch:
		return AgentIntentResearch
	case contract.IntentKindAction:
		return AgentIntentAction
	case contract.IntentKindDiscussion:
		return AgentIntentDiscussion
	case contract.IntentKindWorkflow:
		return AgentIntentWorkflow
	default:
		return ""
	}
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
