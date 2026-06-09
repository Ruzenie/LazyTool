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
var commandLikeKillPattern = regexp.MustCompile(`(?:^|\s)kill\s+(?:-\d+\s+)?\d+(?:\s|$)`)

func PreClassify(req contract.AgentTurnRequest) HeuristicHint {
	message := strings.TrimSpace(req.Message)
	lower := strings.ToLower(message)
	if urlValue := firstURL(message); urlValue != "" && shouldOpenURL(message, lower, urlValue) {
		return HeuristicHint{Kind: contract.IntentKindAction, Name: contract.IntentNameOpenURL, Tags: []string{contract.TagApp}, Strong: true, Reason: "valid URL"}
	}
	if isKillProcessRequest(lower) {
		return HeuristicHint{Kind: contract.IntentKindAction, Name: contract.IntentNameKillProcess, Tags: []string{contract.TagDevice}, Strong: true, Reason: "process id action"}
	}
	if isTaskHistorySearch(lower) {
		return HeuristicHint{Kind: contract.IntentKindSearch, Name: contract.IntentNameTaskHistorySearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagTask, contract.TagHistory, contract.TagLocal}, Reason: "task history search"}
	}
	if isDiscussionHistorySearch(lower) {
		return HeuristicHint{Kind: contract.IntentKindSearch, Name: contract.IntentNameDiscussionHistorySearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagDiscussion, contract.TagHistory, contract.TagLocal}, Reason: "discussion history search"}
	}
	if containsAny(lower, "找", "搜索", "搜", "查", "在哪", "哪里") && hasLocalMachineSignal(lower) {
		return HeuristicHint{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagLocal, contract.TagFile}, Reason: "local search wording"}
	}
	if hasExplicitNetworkSignal(lower) {
		return HeuristicHint{Kind: contract.IntentKindResearch, Name: contract.IntentNameWebResearch, Scope: contract.ScopeNetwork, Tags: []string{contract.TagNetwork, contract.TagFreshness}, AllowNetwork: true, Strong: true, Reason: "network or freshness signal"}
	}
	if hasFreshnessSignal(lower) {
		return HeuristicHint{Kind: contract.IntentKindResearch, Name: contract.IntentNameWebResearch, Scope: contract.ScopeNetwork, Tags: []string{contract.TagNetwork, contract.TagFreshness}, AllowNetwork: true, Strong: true, Reason: "network or freshness signal"}
	}
	if isWorkflowDraftRequest(lower) {
		return HeuristicHint{Kind: contract.IntentKindWorkflow, Name: contract.IntentNameCreateWorkflowDraft, Tags: []string{contract.TagWorkflow}, Strong: true, Reason: "workflow draft request"}
	}
	if isOpenAppCommand(lower) {
		return HeuristicHint{Kind: contract.IntentKindAction, Name: contract.IntentNameOpenApp, Tags: []string{contract.TagApp}, Strong: true, Reason: "explicit action verb"}
	}
	if isDiscussionProposal(lower) {
		return HeuristicHint{Kind: contract.IntentKindDiscussion, Name: contract.IntentNameStartDiscussionProposal, Tags: []string{contract.TagDiscussion}, Reason: "discussion wording"}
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

func hasExplicitNetworkSignal(lower string) bool {
	if containsAny(lower, "web search", "online search", "internet search") {
		return !looksLikeQuestion(lower)
	}
	return containsAny(lower, "联网搜索", "联网查询", "联网查", "联网搜", "上网查询", "上网查", "上网搜", "网上搜索", "网上查询", "网上搜", "网上查", "网页搜索")
}

func hasFreshnessSignal(lower string) bool {
	return containsAny(lower, "调研一下", "帮我调研", "请调研", "最新版本", "当前价格", "最近版本")
}

func isTaskHistorySearch(lower string) bool {
	return containsAny(lower, "任务") &&
		containsAny(lower, "结果", "记录", "历史", "执行记录", "运行记录", "上次", "之前") &&
		containsAny(lower, "找", "搜索", "搜", "查", "在哪", "哪里")
}

func isDiscussionHistorySearch(lower string) bool {
	return containsAny(lower, "讨论") &&
		containsAny(lower, "找", "搜索", "搜", "查", "在哪", "哪里") &&
		containsAny(lower, "最近", "历史", "记录", "上次", "之前")
}

func isOpenAppCommand(lower string) bool {
	if looksLikeQuestion(lower) {
		return false
	}
	trimmed := strings.TrimSpace(lower)
	for _, prefix := range []string{"切换到", "打开", "启动", "切到"} {
		if strings.HasPrefix(trimmed, prefix) {
			target := strings.TrimSpace(strings.TrimPrefix(trimmed, prefix))
			return target != "" && !isAbstractOpenTarget(target)
		}
	}
	if strings.HasPrefix(trimmed, "open ") {
		target := strings.TrimSpace(strings.TrimPrefix(trimmed, "open "))
		return target != "" && !strings.HasPrefix(target, "source ") && !isAbstractOpenTarget(target)
	}
	return false
}

func isDiscussionProposal(lower string) bool {
	if strings.HasPrefix(strings.TrimSpace(lower), "最近") {
		return false
	}
	return containsAny(lower, "讨论一下", "讨论下", "帮我讨论", "评估方案", "设计方案", "推演")
}

func isWorkflowDraftRequest(lower string) bool {
	if looksLikeQuestion(lower) {
		return false
	}
	if containsAny(lower, "工作流") && containsAny(lower, "生成", "创建", "新建", "编排", "配置") {
		return true
	}
	return containsAny(lower, "生成工作流", "创建工作流", "编排工作流", "工作流草案", "配置工作流", "自动化流程", "编排流程")
}

func isAbstractOpenTarget(target string) bool {
	return containsAny(target, "思路", "计划", "方案", "正题", "话题", "方法", "机制", "流程", "想法", "方向")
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

func shouldOpenURL(message, lower, urlValue string) bool {
	if isEssentiallyURL(message, urlValue) {
		return true
	}
	if looksLikeQuestion(lower) {
		return false
	}
	return containsAny(lower, "打开", "访问", "浏览", "进入", "跳转", "open ", "navigate ", "go to ")
}

func isEssentiallyURL(message, urlValue string) bool {
	remainder := strings.Replace(strings.TrimSpace(message), urlValue, "", 1)
	remainder = strings.TrimSpace(remainder)
	remainder = strings.Trim(remainder, "，。,.!?！？\"'“”‘’()[]{}<>")
	return strings.TrimSpace(remainder) == ""
}

func isKillProcessRequest(lower string) bool {
	if looksLikeQuestion(lower) || extractPID(lower) == 0 || !containsAny(lower, "kill", "终止", "杀死", "结束", "强杀") {
		return false
	}
	return containsAny(lower, "pid", "进程", "进程号") || commandLikeKillPattern.MatchString(lower)
}

func looksLikeQuestion(lower string) bool {
	return containsAny(lower,
		"?", "？", "什么", "怎么", "如何", "为何", "为什么", "怎么办", "是否", "能不能", "可以吗", "啥意思", "什么意思",
		"how to ", "what is ", "what does ", "why ", "when ", "where ", "which ",
	)
}

func hasLocalMachineSignal(lower string) bool {
	if containsAny(lower, "我电脑", "本机", "本地", "我的文件", "电脑里", "lazytool") {
		return true
	}
	return containsAny(lower, "之前", "上次") && containsAny(lower, "我", "我的", "电脑", "本机", "本地", "文件", "任务", "讨论", "lazytool")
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
