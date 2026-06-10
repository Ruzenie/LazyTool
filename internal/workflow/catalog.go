package workflow

import "strings"

type ExecutionKind string

const (
	ExecutionTrigger    ExecutionKind = "trigger"
	ExecutionControl    ExecutionKind = "control"
	ExecutionAutomation ExecutionKind = "automation"
	ExecutionTool       ExecutionKind = "tool"
	ExecutionAgent      ExecutionKind = "agent"
	ExecutionAppAction  ExecutionKind = "app_action"
	ExecutionHTTP       ExecutionKind = "http"
	ExecutionLLM        ExecutionKind = "llm"
	ExecutionOutput     ExecutionKind = "output"
)

type NodeTemplate struct {
	ID             string
	Category       string
	NodeType       NodeType
	Title          string
	Summary        string
	RequiredFields []string
	RequiredAny    [][]string
	Execution      ExecutionKind
}

var catalogTemplates = []NodeTemplate{
	{ID: "trigger.manual", Category: "trigger", NodeType: NodeTriggerManual, Title: "手动开始", Summary: "手动触发这个工作流", Execution: ExecutionTrigger},
	{ID: "trigger.webhook", Category: "trigger", NodeType: NodeTriggerManual, Title: "Webhook 触发", Summary: "通过 HTTP POST 触发这个工作流", Execution: ExecutionTrigger},
	{ID: "trigger.cron", Category: "trigger", NodeType: NodeTriggerManual, Title: "定时触发", Summary: "由外部调度器按 cron 表达式触发", RequiredFields: []string{"cron"}, Execution: ExecutionTrigger},
	{ID: "control.condition", Category: "control", NodeType: NodeConditionIf, Title: "条件判断", Summary: "根据条件选择下一步", RequiredFields: []string{"expression"}, Execution: ExecutionControl},
	{ID: "control.human_confirm", Category: "control", NodeType: NodeHumanConfirm, Title: "人工确认", Summary: "执行前由用户确认", RequiredFields: []string{"message"}, Execution: ExecutionControl},
	{ID: "control.switch", Category: "control", NodeType: NodeSwitch, Title: "多分支", Summary: "按多个条件选择分支", Execution: ExecutionControl},
	{ID: "control.delay", Category: "control", NodeType: NodeDelay, Title: "延时等待", Summary: "等待指定秒数后继续", RequiredFields: []string{"seconds"}, Execution: ExecutionControl},
	{ID: "control.foreach", Category: "control", NodeType: NodeForEach, Title: "For Each", Summary: "展开数组供下游处理", RequiredFields: []string{"items"}, Execution: ExecutionControl},
	{ID: "data.set", Category: "data", NodeType: NodeDataSet, Title: "变量赋值", Summary: "设置可被下游引用的变量", Execution: ExecutionTool},
	{ID: "llm.chat", Category: "ai", NodeType: NodeLLM, Title: "LLM 对话", Summary: "调用大模型生成内容", RequiredFields: []string{"prompt"}, Execution: ExecutionLLM},
	{ID: "workflow.call", Category: "workflow", NodeType: NodeWorkflowCall, Title: "调用工作流", Summary: "运行另一个工作流并返回结果", RequiredFields: []string{"workflow_id"}, Execution: ExecutionControl},
	{ID: "macos.open_app", Category: "macos", NodeType: NodeAutomationAction, Title: "打开应用", Summary: "打开指定 macOS 应用", RequiredFields: []string{"capability", "target"}, Execution: ExecutionAutomation},
	{ID: "macos.read_frontmost_context", Category: "macos", NodeType: NodeAutomationAction, Title: "读取前台上下文", Summary: "读取当前前台应用和窗口信息", RequiredFields: []string{"capability"}, Execution: ExecutionTool},
	{ID: "browser.open_url", Category: "browser", NodeType: NodeAutomationAction, Title: "打开 URL", Summary: "在浏览器打开指定链接", RequiredFields: []string{"capability", "url"}, Execution: ExecutionAutomation},
	{ID: "shortcut.run", Category: "macos", NodeType: NodeAutomationAction, Title: "运行快捷指令", Summary: "运行指定 macOS 快捷指令", RequiredFields: []string{"capability"}, RequiredAny: [][]string{{"target", "shortcut"}}, Execution: ExecutionAutomation},
	{ID: "search.local", Category: "search", NodeType: NodeSearchStep, Title: "本地检索", Summary: "检索 LazyTool 和本机内容", RequiredFields: []string{"query"}, Execution: ExecutionTool},
	{ID: "search.web", Category: "search", NodeType: NodeSearchStep, Title: "联网调研", Summary: "联网检索并综合回答", RequiredFields: []string{"query"}, Execution: ExecutionTool},
	{ID: "http.request", Category: "integration", NodeType: NodeHTTPRequest, Title: "HTTP 请求", Summary: "调用外部 HTTP/REST 接口", RequiredFields: []string{"method", "url"}, Execution: ExecutionHTTP},
	{ID: "agent.codex", Category: "development", NodeType: NodeAgentStep, Title: "Codex", Summary: "用 Codex 执行开发任务", RequiredFields: []string{"executor", "prompt"}, Execution: ExecutionAgent},
	{ID: "agent.claude_code", Category: "development", NodeType: NodeAgentStep, Title: "Claude Code", Summary: "用 Claude Code 执行开发任务", RequiredFields: []string{"executor", "prompt"}, Execution: ExecutionAgent},
	{ID: "agent.opencode", Category: "development", NodeType: NodeAgentStep, Title: "OpenCode", Summary: "用 OpenCode 执行开发任务", RequiredFields: []string{"executor", "prompt"}, Execution: ExecutionAgent},
	{ID: "dev.run_cli_task", Category: "development", NodeType: NodeAutomationAction, Title: "通用 CLI 任务", Summary: "派发开发任务给执行器", RequiredFields: []string{"capability", "prompt"}, Execution: ExecutionAutomation},
	{ID: "internal.create_discussion", Category: "internal", NodeType: NodeAutomationAction, Title: "创建讨论", Summary: "创建多 Agent 讨论", RequiredFields: []string{"internal_action", "topic"}, Execution: ExecutionAppAction},
	{ID: "internal.refresh_devices", Category: "internal", NodeType: NodeAutomationAction, Title: "刷新设备", Summary: "刷新设备和进程状态", RequiredFields: []string{"internal_action"}, Execution: ExecutionAppAction},
	{ID: "internal.refresh_tasks", Category: "internal", NodeType: NodeAutomationAction, Title: "刷新任务", Summary: "刷新任务列表", RequiredFields: []string{"internal_action"}, Execution: ExecutionAppAction},
	{ID: "internal.kill_process", Category: "internal", NodeType: NodeAutomationAction, Title: "终止进程", Summary: "确认后终止指定 PID", RequiredFields: []string{"internal_action", "pid"}, Execution: ExecutionAppAction},
	{ID: "output.notification", Category: "output", NodeType: NodeOutputNotify, Title: "通知输出", Summary: "在应用内显示通知", RequiredFields: []string{"message"}, Execution: ExecutionOutput},
}

func CatalogTemplates() []NodeTemplate {
	out := make([]NodeTemplate, len(catalogTemplates))
	for i, tmpl := range catalogTemplates {
		out[i] = cloneTemplate(tmpl)
	}
	return out
}

func TemplateByID(id string) (NodeTemplate, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return NodeTemplate{}, false
	}
	for _, tmpl := range catalogTemplates {
		if tmpl.ID == id {
			return cloneTemplate(tmpl), true
		}
	}
	return NodeTemplate{}, false
}

func TemplateForNode(node Node) (NodeTemplate, bool) {
	if tmpl, ok := TemplateByID(configString(node.Config, "template_id")); ok {
		return tmpl, true
	}
	switch node.Type {
	case NodeAutomationAction:
		if tmpl, ok := TemplateByID(configString(node.Config, "capability")); ok {
			return tmpl, true
		}
		return templateForInternalAction(configString(node.Config, "internal_action"))
	case NodeHTTPRequest:
		return TemplateByID("http.request")
	case NodeSwitch:
		return TemplateByID("control.switch")
	case NodeDataSet:
		return TemplateByID("data.set")
	case NodeDelay:
		return TemplateByID("control.delay")
	case NodeLLM:
		return TemplateByID("llm.chat")
	case NodeWorkflowCall:
		return TemplateByID("workflow.call")
	case NodeForEach:
		return TemplateByID("control.foreach")
	case NodeAgentStep:
		switch configString(node.Config, "executor") {
		case "codex":
			return TemplateByID("agent.codex")
		case "claude-code":
			return TemplateByID("agent.claude_code")
		case "opencode":
			return TemplateByID("agent.opencode")
		}
	case NodeSearchStep:
		if capability := configString(node.Config, "capability"); capability == "search.local" || capability == "search.web" {
			return TemplateByID(capability)
		}
		switch configString(node.Config, "scope") {
		case "web", "network":
			return TemplateByID("search.web")
		case "local", "project", "global":
			return TemplateByID("search.local")
		}
	case NodeOutputNotify:
		if configString(node.Config, "message") != "" {
			return TemplateByID("output.notification")
		}
	}
	return NodeTemplate{}, false
}

func RequiredFieldsMissing(tmpl NodeTemplate, config map[string]any) []string {
	var missing []string
	for _, field := range tmpl.RequiredFields {
		if configString(config, field) == "" {
			missing = append(missing, field)
		}
	}
	for _, group := range tmpl.RequiredAny {
		hasValue := false
		for _, field := range group {
			if configString(config, field) != "" {
				hasValue = true
				break
			}
		}
		if !hasValue {
			missing = append(missing, strings.Join(group, "|"))
		}
	}
	return missing
}

func templateForInternalAction(action string) (NodeTemplate, bool) {
	switch action {
	case "create_discussion":
		return TemplateByID("internal.create_discussion")
	case "refresh_devices":
		return TemplateByID("internal.refresh_devices")
	case "refresh_tasks":
		return TemplateByID("internal.refresh_tasks")
	case "kill_process":
		return TemplateByID("internal.kill_process")
	default:
		return NodeTemplate{}, false
	}
}

func cloneTemplate(tmpl NodeTemplate) NodeTemplate {
	tmpl.RequiredFields = append([]string(nil), tmpl.RequiredFields...)
	if tmpl.RequiredAny != nil {
		tmpl.RequiredAny = make([][]string, len(tmpl.RequiredAny))
		for i, group := range tmpl.RequiredAny {
			tmpl.RequiredAny[i] = append([]string(nil), group...)
		}
	}
	return tmpl
}
