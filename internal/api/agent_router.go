package api

import "strings"

type AgentPipelineIntent string

const (
	AgentIntentQA       AgentPipelineIntent = "qa"
	AgentIntentSearch   AgentPipelineIntent = "search"
	AgentIntentAction   AgentPipelineIntent = "action"
	AgentIntentWorkflow AgentPipelineIntent = "workflow"
	AgentIntentMixed    AgentPipelineIntent = "mixed"
)

type AgentPipelineStep struct {
	Intent AgentPipelineIntent `json:"intent"`
	Query  string              `json:"query,omitempty"`
}

type AgentRoute struct {
	Intent  AgentPipelineIntent `json:"intent"`
	Query   string              `json:"query,omitempty"`
	Modules []AppModule         `json:"-"`
	Steps   []AgentPipelineStep `json:"steps,omitempty"`
}

func RouteAgentRequest(message string) AgentRoute {
	trimmed := strings.TrimSpace(message)
	lower := strings.ToLower(trimmed)
	modules := ResolveAppModules(trimmed)
	hasSearch := isSearchRequest(lower, modules)
	hasAction := isActionRequest(lower)
	hasWorkflow := isWorkflowRequest(lower)

	if isMixedRequest(lower, hasSearch, hasAction, hasWorkflow) {
		return AgentRoute{
			Intent:  AgentIntentMixed,
			Query:   trimmed,
			Modules: modules,
			Steps:   buildMixedSteps(trimmed, hasSearch, hasAction, hasWorkflow),
		}
	}
	switch {
	case hasAction:
		return AgentRoute{Intent: AgentIntentAction, Query: trimmed, Modules: modules}
	case hasWorkflow:
		return AgentRoute{Intent: AgentIntentWorkflow, Query: trimmed, Modules: modules}
	case hasSearch:
		return AgentRoute{Intent: AgentIntentSearch, Query: trimmed, Modules: modules}
	default:
		return AgentRoute{Intent: AgentIntentQA, Query: trimmed, Modules: modules}
	}
}

func (r AgentRoute) SearchQuery() string {
	parts := []string{r.Query}
	for _, module := range r.Modules {
		parts = append(parts, module.Title)
		parts = append(parts, module.Aliases...)
		parts = append(parts, module.BackendFiles...)
		parts = append(parts, module.FrontendFiles...)
		parts = append(parts, module.APIRoutes...)
		parts = append(parts, module.SearchTerms...)
	}
	return strings.Join(uniqueStrings(parts), "\n")
}

func isSearchRequest(lower string, modules []AppModule) bool {
	if len(modules) > 0 && containsAny(lower, "看", "找", "查", "在哪", "哪里", "模块", "说明", "位置") {
		return true
	}
	return containsAny(lower,
		"搜索", "查找", "查询", "查一下", "找一下", "看下", "看看", "在哪", "在哪里", "哪里", "位置",
		"哪个", "哪台", "有没有", "资料", "引用", "来源", "最近", "记录", "文件", "目录", "模块",
		"定位", "search", "find", "lookup",
	)
}

func isActionRequest(lower string) bool {
	return containsAny(lower,
		"打开", "关闭", "关掉", "退出", "杀死", "终止", "停止", "结束进程", "强杀", "启动", "运行", "执行", "跳转", "刷新",
		"open ", "close ", "quit ", "kill ",
	)
}

func isWorkflowRequest(lower string) bool {
	return containsAny(lower, "讨论", "共识", "评审", "发起讨论", "创建讨论", "新建讨论", "开始讨论", "派发", "创建任务", "新建任务")
}

func isMixedRequest(lower string, hasSearch, hasAction, hasWorkflow bool) bool {
	kinds := 0
	for _, ok := range []bool{hasSearch, hasAction, hasWorkflow} {
		if ok {
			kinds++
		}
	}
	return kinds > 1 && containsAny(lower, "然后", "再", "并且", "顺便", "同时", "之后")
}

func buildMixedSteps(query string, hasSearch, hasAction, hasWorkflow bool) []AgentPipelineStep {
	steps := []AgentPipelineStep{}
	if hasSearch {
		steps = append(steps, AgentPipelineStep{Intent: AgentIntentSearch, Query: query})
	}
	if hasAction {
		steps = append(steps, AgentPipelineStep{Intent: AgentIntentAction, Query: query})
	}
	if hasWorkflow {
		steps = append(steps, AgentPipelineStep{Intent: AgentIntentWorkflow, Query: query})
	}
	if len(steps) > 3 {
		return steps[:3]
	}
	return steps
}
