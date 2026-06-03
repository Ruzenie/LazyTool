package router

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

type HeuristicHint struct {
	Kind         contract.IntentKind
	Name         string
	Scope        string
	Tags         []string
	AllowNetwork bool
	Strong       bool
	Reason       string
}

var urlPattern = regexp.MustCompile(`https?://[^\s]+`)

func PreClassify(req contract.AgentTurnRequest) HeuristicHint {
	message := strings.TrimSpace(req.Message)
	lower := strings.ToLower(message)
	if firstURL(message) != "" {
		return HeuristicHint{Kind: contract.IntentKindAction, Name: contract.IntentNameOpenURL, Tags: []string{contract.TagApp}, Strong: true, Reason: "valid URL"}
	}
	if extractPID(lower) > 0 && containsAny(lower, "kill", "终止", "杀死", "结束", "强杀") {
		return HeuristicHint{Kind: contract.IntentKindAction, Name: contract.IntentNameKillProcess, Tags: []string{contract.TagDevice}, Strong: true, Reason: "process id action"}
	}
	if containsAny(lower, "联网", "上网", "网上", "网页搜索", "web search", "online search", "internet search", "调研", "最新", "当前价格", "今年", "最近版本") {
		return HeuristicHint{Kind: contract.IntentKindResearch, Name: contract.IntentNameWebResearch, Scope: contract.ScopeNetwork, Tags: []string{contract.TagNetwork, contract.TagFreshness}, AllowNetwork: true, Strong: true, Reason: "network or freshness signal"}
	}
	if containsAny(lower, "打开", "启动", "运行", "执行", "切到", "open ") {
		return HeuristicHint{Kind: contract.IntentKindAction, Name: contract.IntentNameOpenApp, Tags: []string{contract.TagApp}, Strong: true, Reason: "explicit action verb"}
	}
	if containsAny(lower, "讨论一下", "讨论下", "帮我讨论", "评估方案", "设计方案", "推演") {
		return HeuristicHint{Kind: contract.IntentKindDiscussion, Name: contract.IntentNameStartDiscussionProposal, Tags: []string{contract.TagDiscussion}, Reason: "discussion wording"}
	}
	if containsAny(lower, "任务", "执行记录", "任务结果") && containsAny(lower, "找", "搜索", "搜", "查", "在哪", "哪里") {
		return HeuristicHint{Kind: contract.IntentKindSearch, Name: contract.IntentNameTaskHistorySearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagTask, contract.TagHistory, contract.TagLocal}, Reason: "task history search"}
	}
	if containsAny(lower, "讨论") && containsAny(lower, "找", "搜索", "搜", "查", "最近", "历史") {
		return HeuristicHint{Kind: contract.IntentKindSearch, Name: contract.IntentNameDiscussionHistorySearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagDiscussion, contract.TagHistory, contract.TagLocal}, Reason: "discussion history search"}
	}
	if containsAny(lower, "找", "搜索", "搜", "查", "在哪", "哪里", "我电脑", "本机") {
		return HeuristicHint{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagLocal, contract.TagFile}, Reason: "local search wording"}
	}
	return HeuristicHint{}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

func firstURL(value string) string {
	for _, candidate := range urlPattern.FindAllString(value, -1) {
		cleaned := strings.TrimRight(candidate, "，。,.!?！？\"'”’)]}>")
		parsed, err := url.Parse(cleaned)
		if err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" {
			return cleaned
		}
	}
	return ""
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
