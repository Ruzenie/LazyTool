package api

import "strings"

// preClassification is the result of the cheap, deterministic pass that runs
// before the routing LLM. When ShortCircuit is true the Route is final and the
// LLM is skipped. Otherwise Hint (possibly empty) is fed into the LLM prompt as
// a soft suggestion the model may override.
type preClassification struct {
	ShortCircuit bool
	Route        AgentRoute
	Hint         string
}

// heuristicPreClassify inspects the raw message for signals strong enough to
// route deterministically, or weak enough to merely hint. The contract:
//   - Unambiguous STRUCTURAL signals (a real URL, a real PID) short-circuit to
//     action. These already routed to action in the offline fallback, so doing
//     it on the hot path is a latency win with no behavior change.
//   - An EXPLICIT network-search request ("联网搜/上网查/web search/...") short
//     circuits to research with allow_network, because the user stated intent
//     outright and the LLM occasionally second-guesses it.
//   - Softer lexical signals ("找一下/在哪/本机/项目里" -> search+local;
//     "讨论/头脑风暴" -> discussion) become a HINT only; the LLM still decides.
func heuristicPreClassify(message string) preClassification {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return preClassification{}
	}
	lower := strings.ToLower(trimmed)

	// Strong structural signals -> deterministic action route.
	if firstURL(lower) != "" || extractPID(lower) > 0 {
		return preClassification{
			ShortCircuit: true,
			Route: AgentRoute{
				Intent:     AgentIntentAction,
				Query:      trimmed,
				Confidence: 0.95,
				Source:     "preclassify",
			},
		}
	}

	// Explicit network-search request -> deterministic research route.
	if containsAny(lower,
		"联网搜", "联网查", "上网搜", "上网查", "网上搜", "网上查",
		"网络搜索", "网络调研", "网页搜索", "联网搜索", "web search", "search the web",
	) {
		return preClassification{
			ShortCircuit: true,
			Route: AgentRoute{
				Intent:       AgentIntentResearch,
				Query:        trimmed,
				AllowNetwork: true,
				Scope:        AgentScopeGlobal,
				Confidence:   0.9,
				Source:       "preclassify",
			},
		}
	}

	// Weak lexical signals -> hint only (LLM may override).
	switch {
	case containsAny(lower, "本机", "本地文件", "项目里", "工作目录", "我的历史", "历史任务", "任务历史", "讨论记录", "找一下", "在哪", "在哪里"):
		return preClassification{Hint: "用户疑似想检索本机/应用内自有数据，倾向 search，scope 偏 local 或 project。"}
	case containsAny(lower, "讨论", "头脑风暴", "一起聊聊", "多角色", "达成共识"):
		return preClassification{Hint: "用户疑似想发起多角色讨论，倾向 discussion。"}
	case containsAny(lower, "调研", "竞品", "最新", "论文", "github", "业界"):
		return preClassification{Hint: "用户疑似需要外部最新资料，倾向 research，allow_network=true。"}
	}

	return preClassification{}
}
