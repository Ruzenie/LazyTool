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
