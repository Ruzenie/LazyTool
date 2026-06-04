package api

import (
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

func normalizeAgentActions(actions []agentapi.Action) []agentapi.Action {
	cleaned := make([]agentapi.Action, 0, len(actions))
	for _, action := range actions {
		action.Type = strings.ToLower(strings.TrimSpace(action.Type))
		action.Target = strings.ToLower(strings.TrimSpace(action.Target))
		if action.Payload == nil {
			action.Payload = map[string]string{}
		}
		switch action.Type {
		case "navigate", "open_settings", "start_rule", "start_discussion", "confirm_kill_process", "kill_process", "run_executor", "refresh", "automation_request":
			if action.Type == "kill_process" {
				action.Type = "confirm_kill_process"
			}
			cleaned = append(cleaned, action)
		}
	}
	return cleaned
}

func filterAgentActionsForMessage(message string, actions []agentapi.Action) []agentapi.Action {
	actions = normalizeAgentActions(actions)
	cleaned := make([]agentapi.Action, 0, len(actions))
	for _, action := range actions {
		if action.Type == "automation_request" && !automationRequestAllowedByMessage(message, action) {
			continue
		}
		cleaned = append(cleaned, action)
	}
	return cleaned
}

// automationRequestAllowedByMessage is a safety gate, not an intent classifier.
// The LLM router already decided this turn is an action; here we only refuse
// automation_requests that lack the data needed to execute safely. We do NOT
// require the message to contain matching keywords — re-deriving intent from
// phrasing is exactly what the unified router replaced.
func automationRequestAllowedByMessage(message string, action agentapi.Action) bool {
	_ = message
	capability := strings.ToLower(strings.TrimSpace(action.Payload["capability"]))
	switch capability {
	case "browser.open_url":
		// Never open a URL unless the payload carries a valid one.
		return firstURL(action.Payload["url"]) != ""
	case "macos.open_app":
		// An app target is required to act.
		return strings.TrimSpace(action.Payload["target"]) != ""
	default:
		return true
	}
}

// ensureAgentIntentActions applies the safety filter and fills in missing
// payload defaults for actions the router already produced. It does NOT
// synthesize new actions from message keywords: deciding that a turn wants a
// discussion is the router's job, not a phrasing heuristic here.
func ensureAgentIntentActions(message string, actions []agentapi.Action) []agentapi.Action {
	actions = filterAgentActionsForMessage(message, actions)
	for index := range actions {
		if actions[index].Type != "start_discussion" {
			continue
		}
		if actions[index].Payload == nil {
			actions[index].Payload = map[string]string{}
		}
		if strings.TrimSpace(actions[index].Payload["topic"]) == "" {
			actions[index].Payload["topic"] = inferDiscussionTopic(message)
		}
		if strings.TrimSpace(actions[index].Payload["max_rounds"]) == "" {
			actions[index].Payload["max_rounds"] = inferDiscussionMaxRounds(message)
		}
	}
	return filterAgentActionsForMessage(message, actions)
}

func inferDiscussionTopic(message string) string {
	topic := strings.TrimSpace(message)
	replacers := []string{
		"帮我", "请", "麻烦", "创建一个讨论", "新建一个讨论", "发起一个讨论", "开始一个讨论",
		"创建讨论", "新建讨论", "发起讨论", "开始讨论", "开一个讨论", "建一个讨论",
		"讨论一下", "讨论下", "讨论",
	}
	for _, old := range replacers {
		topic = strings.ReplaceAll(topic, old, "")
	}
	topic = strings.Trim(topic, " ：:，,。.!！?？\n\t")
	if topic == "" {
		return "新讨论"
	}
	if len([]rune(topic)) > 80 {
		runes := []rune(topic)
		return string(runes[:80])
	}
	return topic
}

func inferDiscussionMaxRounds(message string) string {
	for _, field := range strings.FieldsFunc(message, func(r rune) bool {
		return r < '0' || r > '9'
	}) {
		rounds, err := strconv.Atoi(field)
		if err != nil {
			continue
		}
		if rounds < 2 {
			return "2"
		}
		if rounds > 8 {
			return "8"
		}
		return strconv.Itoa(rounds)
	}
	return "3"
}

func heuristicAgentResponse(message string) agentapi.ChatResponse {
	lower := strings.ToLower(message)
	urlValue := firstURL(message)
	actions := []agentapi.Action{}
	addNavigate := func(target string) {
		actions = append(actions, agentapi.Action{Type: "navigate", Target: target, Payload: map[string]string{}})
	}
	addSettings := func(category string) {
		addNavigate("settings")
		actions = append(actions, agentapi.Action{Type: "open_settings", Target: category, Payload: map[string]string{}})
	}

	switch {
	case containsAny(lower, "打开") && urlValue != "":
		actions = append(actions, agentapi.Action{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "browser.open_url",
				"url":        urlValue,
				"device_id":  "local-mac",
			},
		})
	case containsAny(lower, "打开飞书", "切到飞书"):
		actions = append(actions, agentapi.Action{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "macos.open_app",
				"target":     "飞书",
				"device_id":  "local-mac",
			},
		})
	case containsAny(lower, "agent库", "agent 库", "agent市场", "agent 市场", "智能体库", "智能体市场"):
		addSettings("agent-library")
	case containsAny(lower, "api", "模型", "provider", "供应商", "key", "密钥"):
		addSettings("api")
	case containsAny(lower, "通知", "铃铛", "消息"):
		addSettings("notifications")
	case containsAny(lower, "后端", "服务", "端口", "日志"):
		addSettings("backend")
	case containsAny(lower, "kill", "杀死", "终止", "结束进程", "强杀"):
		if pid := extractPID(lower); pid > 0 {
			force := "false"
			if containsAny(lower, "强制", "强杀", "force", "kill -9") {
				force = "true"
			}
			actions = append(actions, agentapi.Action{Type: "confirm_kill_process", Payload: map[string]string{"pid": strconv.Itoa(pid), "force": force}})
		} else {
			addNavigate("devices")
		}
	case containsAny(lower, "codex", "claude code", "opencode"):
		executor := "codex"
		if strings.Contains(lower, "opencode") {
			executor = "opencode"
		} else if strings.Contains(lower, "claude") {
			executor = "claude-code"
		}
		actions = append(actions, agentapi.Action{
			Type: "run_executor",
			Payload: map[string]string{
				"executor": executor,
				"prompt":   message,
				"workdir":  "",
			},
		})
		addNavigate("agents")
	case containsAny(lower, "设置", "配置"):
		addNavigate("settings")
	case containsAny(lower, "设备", "电脑", "状态", "监控"):
		addNavigate("devices")
		actions = append(actions, agentapi.Action{Type: "refresh", Target: "devices", Payload: map[string]string{}})
	case containsAny(lower, "任务", "历史", "执行记录"):
		addNavigate("tasks")
		actions = append(actions, agentapi.Action{Type: "refresh", Target: "tasks", Payload: map[string]string{}})
	case containsAny(lower, "讨论", "方案", "共识"):
		addNavigate("discussion")
		actions = append(actions, agentapi.Action{Type: "start_discussion", Payload: map[string]string{
			"topic":      inferDiscussionTopic(message),
			"max_rounds": inferDiscussionMaxRounds(message),
		}})
	case containsAny(lower, "规则", "自动化", "懒人", "帮我做", "创建"):
		addNavigate("rules")
		actions = append(actions, agentapi.Action{Type: "start_rule", Payload: map[string]string{}})
	}

	return agentapi.ChatResponse{
		Message: "我已经理解你的意图，会先在应用内完成可控操作；需要外部执行时会进入规则创建或任务流程。",
		Actions: normalizeAgentActions(actions),
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

var firstURLPattern = regexp.MustCompile(`https?://[^\s]*`)

func firstURL(value string) string {
	for _, candidate := range firstURLPattern.FindAllString(value, -1) {
		cleaned := strings.TrimRight(candidate, "，。,.!?！？\"'”’)]}>")
		parsed, err := url.Parse(cleaned)
		if err != nil {
			continue
		}
		scheme := strings.ToLower(parsed.Scheme)
		if (scheme == "http" || scheme == "https") && parsed.Host != "" {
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
