package router

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

type fakeClassifier struct {
	decision contract.AgentRoute
	ok       bool
}

func (f fakeClassifier) Classify(context.Context, contract.AgentTurnRequest, HeuristicHint) (contract.AgentRoute, bool) {
	return f.decision, f.ok
}

func TestHeuristicStrongSignals(t *testing.T) {
	cases := []struct {
		message string
		kind    contract.IntentKind
		name    string
	}{
		{"打开 https://example.com", contract.IntentKindAction, contract.IntentNameOpenURL},
		{"终止 PID 1234", contract.IntentKindAction, contract.IntentNameKillProcess},
		{"联网搜索 agent 如何落地", contract.IntentKindResearch, contract.IntentNameWebResearch},
		{"找一下我电脑里的 xxx", contract.IntentKindSearch, contract.IntentNameLocalMachineSearch},
	}
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			hint := PreClassify(contract.AgentTurnRequest{Message: tc.message})
			if hint.Kind != tc.kind || hint.Name != tc.name {
				t.Fatalf("hint = %#v, want kind=%s name=%s", hint, tc.kind, tc.name)
			}
		})
	}
}

func TestRouterGoldenRoutes(t *testing.T) {
	cases := []struct {
		message string
		kind    contract.IntentKind
		name    string
	}{
		{"agent 如何落地", contract.IntentKindQA, contract.IntentNameGeneralQA},
		{"什么是 RAG", contract.IntentKindQA, contract.IntentNameGeneralQA},
		{"联网搜索 agent 如何落地", contract.IntentKindResearch, contract.IntentNameWebResearch},
		{"找一下我电脑里的 xxx", contract.IntentKindSearch, contract.IntentNameLocalMachineSearch},
		{"我上次的任务结果在哪", contract.IntentKindSearch, contract.IntentNameTaskHistorySearch},
		{"搜索最近讨论里的索引方案", contract.IntentKindSearch, contract.IntentNameDiscussionHistorySearch},
		{"打开飞书", contract.IntentKindAction, contract.IntentNameOpenApp},
		{"帮我讨论这个方案", contract.IntentKindDiscussion, contract.IntentNameStartDiscussionProposal},
	}
	r := New(fakeClassifier{ok: false})
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
			if route.Kind != tc.kind || route.Name != tc.name {
				t.Fatalf("route = %#v, want kind=%s name=%s", route, tc.kind, tc.name)
			}
		})
	}
}

func TestRouterRoutesExplicitWorkflowDraftRequests(t *testing.T) {
	r := New(nil)
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message: "帮我生成一个每天开始工作时准备环境的工作流",
	})
	if route.Kind != contract.IntentKindWorkflow {
		t.Fatalf("kind = %q, want workflow", route.Kind)
	}
	if route.Name != contract.IntentNameCreateWorkflowDraft {
		t.Fatalf("name = %q, want create_workflow_draft", route.Name)
	}
}

func TestLocalHistorySignalsBeatActionAndFreshness(t *testing.T) {
	cases := []struct {
		message string
		name    string
	}{
		{"查一下任务执行记录", contract.IntentNameTaskHistorySearch},
		{"查一下任务运行记录", contract.IntentNameTaskHistorySearch},
		{"查一下我今年的任务结果", contract.IntentNameTaskHistorySearch},
		{"找今年的讨论记录", contract.IntentNameDiscussionHistorySearch},
	}
	r := New(fakeClassifier{ok: false})
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
			if route.Kind != contract.IntentKindSearch || route.Name != tc.name {
				t.Fatalf("route = %#v, want search/%s", route, tc.name)
			}
		})
	}
}

func TestGenericTaskQueriesDoNotRouteToTaskHistory(t *testing.T) {
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "查一下今年有什么任务管理工具"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("generic task tool route = %#v, want qa/general_qa", route)
	}

	route = r.Route(context.Background(), contract.AgentTurnRequest{Message: "查一下任务怎么运行"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("task explanation route = %#v, want qa/general_qa", route)
	}
}

func TestLocalHistoryFalsePositivesFallBackToQA(t *testing.T) {
	messages := []string{
		"查一下我的任务怎么安排",
		"最近讨论一下这个方案",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestBroadActionTextFallsBackToQA(t *testing.T) {
	messages := []string{
		"解释一下运行机制",
		"制定执行计划",
		"open source vector databases",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestAbstractOpenAppTextFallsBackToQA(t *testing.T) {
	messages := []string{
		"帮我打开思路",
		"启动增长计划",
		"切到正题",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestYearOnlyFreshnessFallsBackToQA(t *testing.T) {
	messages := []string{
		"今年我的学习计划怎么写",
		"今年预算怎么规划",
		"查一下今年有什么任务管理工具",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestBareNetworkAndResearchWordsFallBackToQA(t *testing.T) {
	messages := []string{
		"上网课怎么保持专注",
		"网上购物安全吗",
		"调研方法怎么写",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestExplicitNetworkResearchSignals(t *testing.T) {
	messages := []string{
		"联网搜索 agent 如何落地",
		"上网查 agent 如何落地",
		"网上搜索 agent 如何落地",
		"调研一下 agent 如何落地",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindResearch || route.Name != contract.IntentNameWebResearch || route.Scope != contract.ScopeNetwork || !route.AllowNetwork {
				t.Fatalf("route = %#v, want research/web_research with network", route)
			}
		})
	}
}

func TestPrivateLocalSignalsBeatExplicitNetwork(t *testing.T) {
	cases := []struct {
		message  string
		wantName string
	}{
		{"联网搜索我上次的任务结果", contract.IntentNameTaskHistorySearch},
		{"联网搜索我电脑里的预算文件", contract.IntentNameLocalMachineSearch},
	}
	r := New(fakeClassifier{ok: false})
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
			if route.Kind != contract.IntentKindSearch || route.Name != tc.wantName || route.Scope != contract.ScopeLocal || route.AllowNetwork {
				t.Fatalf("route = %#v, want search/%s local without network", route, tc.wantName)
			}
		})
	}
}

func TestEnglishNetworkQuestionsFallBackToQA(t *testing.T) {
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "what is web search ranking?"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("route = %#v, want qa/general_qa", route)
	}
}

func TestEnglishNetworkCommandsRouteToResearch(t *testing.T) {
	messages := []string{
		"web search agent architecture",
		"online search agent architecture",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindResearch || route.Name != contract.IntentNameWebResearch || route.Scope != contract.ScopeNetwork || !route.AllowNetwork {
				t.Fatalf("route = %#v, want research/web_research with network", route)
			}
		})
	}
}

func TestLocalMachineSearchBeatsFreshness(t *testing.T) {
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "找一下我电脑里今年的预算文件"})
	if route.Kind != contract.IntentKindSearch || route.Name != contract.IntentNameLocalMachineSearch {
		t.Fatalf("local freshness route = %#v, want search/local_machine_search", route)
	}
}

func TestLocalSearchHintsCannotBeOverriddenByClassifierResearch(t *testing.T) {
	cases := []struct {
		message  string
		wantName string
	}{
		{"找一下我电脑里的文件", contract.IntentNameLocalMachineSearch},
		{"我上次的任务结果在哪", contract.IntentNameTaskHistorySearch},
		{"找今年的讨论记录", contract.IntentNameDiscussionHistorySearch},
	}
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:         contract.IntentKindResearch,
			Name:         contract.IntentNameWebResearch,
			Query:        "external query",
			Scope:        contract.ScopeNetwork,
			AllowNetwork: true,
			Confidence:   0.95,
		},
	})
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
			if route.Kind != contract.IntentKindSearch || route.Name != tc.wantName || route.Scope != contract.ScopeLocal || route.AllowNetwork {
				t.Fatalf("route = %#v, want search/%s local without network", route, tc.wantName)
			}
		})
	}
}

func TestLocalSearchHintsCannotBeOverriddenByClassifierAction(t *testing.T) {
	cases := []struct {
		message  string
		wantName string
	}{
		{"找一下我电脑里的文件", contract.IntentNameLocalMachineSearch},
		{"我上次的任务结果在哪", contract.IntentNameTaskHistorySearch},
		{"搜索最近讨论里的索引方案", contract.IntentNameDiscussionHistorySearch},
	}
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:       contract.IntentKindAction,
			Name:       contract.IntentNameOpenApp,
			Query:      "飞书",
			Confidence: 0.95,
		},
	})
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
			if route.Kind != contract.IntentKindSearch || route.Name != tc.wantName || route.Scope != contract.ScopeLocal || route.AllowNetwork {
				t.Fatalf("route = %#v, want search/%s local without network", route, tc.wantName)
			}
		})
	}
}

func TestBareComputerSignalFallsBackToQA(t *testing.T) {
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "查电脑配置推荐"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("route = %#v, want qa/general_qa", route)
	}

	route = r.Route(context.Background(), contract.AgentTurnRequest{Message: "查一下 JSON 文件格式是什么"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("route = %#v, want qa/general_qa", route)
	}
}

func TestStrongLocalComputerSignalsRouteToLocalSearch(t *testing.T) {
	messages := []string{
		"找一下我电脑里的文件",
		"本机文件在哪",
		"查一下我的文件在哪",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindSearch || route.Name != contract.IntentNameLocalMachineSearch || route.Scope != contract.ScopeLocal || route.AllowNetwork {
				t.Fatalf("route = %#v, want search/local_machine_search without network", route)
			}
		})
	}
}

func TestForceKindOverridesClassifier(t *testing.T) {
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:  contract.IntentKindQA,
			Name:  contract.IntentNameGeneralQA,
			Query: "agent 如何落地",
		},
	})
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message:   "agent 如何落地",
		ForceKind: contract.IntentKindResearch,
	})
	if route.Kind != contract.IntentKindResearch || route.Name != contract.IntentNameWebResearch {
		t.Fatalf("forced route = %#v", route)
	}
}

func TestForceKindNormalizesCasingAndWhitespace(t *testing.T) {
	cases := []contract.IntentKind{
		contract.IntentKind(" Research "),
		contract.IntentKind("RESEARCH"),
	}
	r := New(fakeClassifier{ok: false})
	for _, forceKind := range cases {
		t.Run(string(forceKind), func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{
				Message:   "agent 如何落地",
				ForceKind: forceKind,
			})
			if route.Kind != contract.IntentKindResearch || route.Name != contract.IntentNameWebResearch {
				t.Fatalf("forced route = %#v, want research/web_research", route)
			}
		})
	}
}

func TestRoutingControlsOverrideDefaultRoute(t *testing.T) {
	cases := []struct {
		name        string
		req         contract.AgentTurnRequest
		wantKind    contract.IntentKind
		wantName    string
		wantScope   string
		wantNetwork bool
	}{
		{
			name: "control supplement with research",
			req: contract.AgentTurnRequest{
				Message:       "agent 如何落地",
				ControlAction: contract.ControlSupplementWithResearch,
			},
			wantKind:    contract.IntentKindResearch,
			wantName:    contract.IntentNameWebResearch,
			wantScope:   contract.ScopeNetwork,
			wantNetwork: true,
		},
		{
			name: "force network scope",
			req: contract.AgentTurnRequest{
				Message:    "agent 如何落地",
				ForceScope: contract.ScopeNetwork,
			},
			wantKind:    contract.IntentKindResearch,
			wantName:    contract.IntentNameWebResearch,
			wantScope:   contract.ScopeNetwork,
			wantNetwork: true,
		},
		{
			name: "control continue local search",
			req: contract.AgentTurnRequest{
				Message:       "预算文件",
				ControlAction: contract.ControlContinueLocalSearch,
			},
			wantKind:    contract.IntentKindSearch,
			wantName:    contract.IntentNameLocalMachineSearch,
			wantScope:   contract.ScopeLocal,
			wantNetwork: false,
		},
		{
			name: "force local scope",
			req: contract.AgentTurnRequest{
				Message:    "预算文件",
				ForceScope: contract.ScopeLocal,
			},
			wantKind:    contract.IntentKindSearch,
			wantName:    contract.IntentNameLocalMachineSearch,
			wantScope:   contract.ScopeLocal,
			wantNetwork: false,
		},
		{
			name: "control start discussion",
			req: contract.AgentTurnRequest{
				Message:       "这个方案",
				ControlAction: contract.ControlStartDiscussion,
			},
			wantKind:    contract.IntentKindDiscussion,
			wantName:    contract.IntentNameStartDiscussionProposal,
			wantScope:   "",
			wantNetwork: false,
		},
		{
			name: "control select search target",
			req: contract.AgentTurnRequest{
				Message:       "选这个结果",
				ControlAction: contract.ControlSelectSearchTarget,
			},
			wantKind:    contract.IntentKindSearch,
			wantName:    contract.IntentNameLocalMachineSearch,
			wantScope:   contract.ScopeLocal,
			wantNetwork: false,
		},
		{
			name: "force kind wins over force scope",
			req: contract.AgentTurnRequest{
				Message:    "agent 如何落地",
				ForceKind:  contract.IntentKindSearch,
				ForceScope: contract.ScopeNetwork,
			},
			wantKind:    contract.IntentKindSearch,
			wantName:    contract.IntentNameLocalMachineSearch,
			wantScope:   contract.ScopeLocal,
			wantNetwork: false,
		},
	}
	r := New(fakeClassifier{ok: false})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			route := r.Route(context.Background(), tc.req)
			if route.Kind != tc.wantKind || route.Name != tc.wantName || route.Scope != tc.wantScope || route.AllowNetwork != tc.wantNetwork {
				t.Fatalf("route = %#v, want kind=%s name=%s scope=%s allow_network=%t", route, tc.wantKind, tc.wantName, tc.wantScope, tc.wantNetwork)
			}
		})
	}
}

func TestControlRetryPipelineUsesPreviousRoute(t *testing.T) {
	previous := contract.AgentRoute{
		Kind:         contract.IntentKindSearch,
		Name:         contract.IntentNameLocalMachineSearch,
		Query:        "预算文件",
		Scope:        contract.ScopeNetwork,
		AllowNetwork: true,
		Confidence:   0.8,
	}
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message:       "重试",
		ControlAction: contract.ControlRetryPipeline,
		Context:       &contract.AgentTurnContext{PreviousRoute: &previous},
	})
	if route.Kind != contract.IntentKindSearch || route.Name != contract.IntentNameLocalMachineSearch || route.Query != "预算文件" || route.Scope != contract.ScopeLocal || route.AllowNetwork || route.Reason != "retry pipeline" {
		t.Fatalf("retry route = %#v, want sanitized previous route", route)
	}
}

func TestControlRetryPipelineMissingPreviousRouteFallsBackToQA(t *testing.T) {
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message:       "重试",
		ControlAction: contract.ControlRetryPipeline,
	})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA || route.Reason != "missing previous route" {
		t.Fatalf("retry without previous route = %#v, want qa/general_qa", route)
	}
}

func TestControlSelectSearchTargetPreservesPreviousSearch(t *testing.T) {
	previous := contract.AgentRoute{
		Kind:       contract.IntentKindSearch,
		Name:       contract.IntentNameDiscussionHistorySearch,
		Query:      "索引方案",
		Scope:      contract.ScopeLocal,
		Confidence: 0.7,
	}
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message:       "选这个结果",
		ControlAction: contract.ControlSelectSearchTarget,
		Context:       &contract.AgentTurnContext{PreviousRoute: &previous},
	})
	if route.Kind != contract.IntentKindSearch || route.Name != contract.IntentNameDiscussionHistorySearch || route.Query != "索引方案" || route.Scope != contract.ScopeLocal || route.AllowNetwork {
		t.Fatalf("select target route = %#v, want previous search route", route)
	}
}

func TestControlContinueLocalSearchPreservesPreviousSearchRoute(t *testing.T) {
	previous := contract.AgentRoute{
		Kind:       contract.IntentKindSearch,
		Name:       contract.IntentNameLocalMachineSearch,
		Query:      "original search query",
		Scope:      contract.ScopeLocal,
		Confidence: 0.7,
		Params:     map[string]any{"source_id": "app-local"},
	}
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message:       "continue",
		ControlAction: contract.ControlContinueLocalSearch,
		ForceKind:     contract.IntentKindSearch,
		Context:       &contract.AgentTurnContext{PreviousRoute: &previous},
	})
	if route.Kind != contract.IntentKindSearch || route.Name != contract.IntentNameLocalMachineSearch || route.Query != "original search query" || route.Scope != contract.ScopeLocal || route.AllowNetwork {
		t.Fatalf("continue local route = %#v, want previous search route", route)
	}
	if route.Params["source_id"] != "app-local" {
		t.Fatalf("continue local route params = %#v", route.Params)
	}
}

func TestAllowNetworkDoesNotForceResearch(t *testing.T) {
	cases := []struct {
		name        string
		message     string
		wantKind    contract.IntentKind
		wantName    string
		wantScope   string
		wantNetwork bool
	}{
		{
			name:        "action remains action",
			message:     "打开飞书",
			wantKind:    contract.IntentKindAction,
			wantName:    contract.IntentNameOpenApp,
			wantScope:   "",
			wantNetwork: false,
		},
		{
			name:        "local search remains local",
			message:     "找一下我电脑里的文件",
			wantKind:    contract.IntentKindSearch,
			wantName:    contract.IntentNameLocalMachineSearch,
			wantScope:   contract.ScopeLocal,
			wantNetwork: false,
		},
		{
			name:        "qa remains qa",
			message:     "什么是 RAG",
			wantKind:    contract.IntentKindQA,
			wantName:    contract.IntentNameGeneralQA,
			wantScope:   "",
			wantNetwork: false,
		},
	}
	r := New(fakeClassifier{ok: false})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message, AllowNetwork: true})
			if route.Kind != tc.wantKind || route.Name != tc.wantName || route.Scope != tc.wantScope || route.AllowNetwork != tc.wantNetwork {
				t.Fatalf("route = %#v, want kind=%s name=%s scope=%s allow_network=%t", route, tc.wantKind, tc.wantName, tc.wantScope, tc.wantNetwork)
			}
		})
	}
}

func TestLowConfidenceNonQAFallsBackToQA(t *testing.T) {
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:       contract.IntentKindResearch,
			Name:       contract.IntentNameWebResearch,
			Query:      "agent 如何落地",
			Confidence: 0.2,
		},
	})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
	if route.Kind != contract.IntentKindQA {
		t.Fatalf("low confidence route = %#v, want qa", route)
	}
}

func TestURLQuestionDoesNotStrongRouteToAction(t *testing.T) {
	messages := []string{
		"总结 https://example.com",
		"这个链接讲了什么 https://example.com",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			hint := PreClassify(contract.AgentTurnRequest{Message: message})
			if hint.Kind == contract.IntentKindAction && hint.Name == contract.IntentNameOpenURL && hint.Strong {
				t.Fatalf("hint = %#v, want not strong open_url", hint)
			}
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestActionQuestionFallsBackToQA(t *testing.T) {
	messages := []string{
		"如何运行测试",
		"打开失败怎么办",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestGenericSearchQuestionFallsBackToQA(t *testing.T) {
	messages := []string{
		"查一下 RAG 是什么",
		"搜索算法是什么",
		"查一下上次世界杯冠军是谁",
	}
	r := New(fakeClassifier{ok: false})
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestClassifierNameIsCompatibleWithFallbackKind(t *testing.T) {
	cases := []struct {
		name  string
		route contract.AgentRoute
	}{
		{
			name: "empty kind with research name",
			route: contract.AgentRoute{
				Name:       contract.IntentNameWebResearch,
				Query:      "agent 如何落地",
				Confidence: 0.9,
			},
		},
		{
			name: "qa kind with research name",
			route: contract.AgentRoute{
				Kind:       contract.IntentKindQA,
				Name:       contract.IntentNameWebResearch,
				Query:      "agent 如何落地",
				Confidence: 0.9,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New(fakeClassifier{ok: true, decision: tc.route})
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa", route)
			}
		})
	}
}

func TestBuildPromptIncludesRecentTruncatedHistoryCurrentMessageAndHint(t *testing.T) {
	longHistory := strings.Repeat("历", historyItemRuneLimit+5)
	longMessage := strings.Repeat("问", currentMessageRuneLimit+5)
	prompt := BuildPrompt(contract.AgentTurnRequest{
		Message: longMessage,
		History: []contract.AgentMessage{
			{Role: "user", Content: "first-history-message"},
			{Role: "assistant", Content: "second-history-message"},
			{Role: "user", Content: longHistory},
			{Role: "assistant", Content: "fourth-history-message"},
			{Role: "user", Content: "fifth-history-message"},
		},
	}, HeuristicHint{
		Kind:   contract.IntentKindResearch,
		Name:   contract.IntentNameWebResearch,
		Reason: "network signal",
	})

	if strings.Contains(prompt, "first-history-message") {
		t.Fatalf("prompt included history outside the last 4 messages: %q", prompt)
	}
	for _, want := range []string{
		"assistant: second-history-message",
		strings.Repeat("历", historyItemRuneLimit) + "[truncated]",
		"assistant: fourth-history-message",
		"user: fifth-history-message",
		"- heuristic_kind: research",
		"- heuristic_name: web_research",
		"- heuristic_reason: network signal",
		"用户输入: " + strings.Repeat("问", currentMessageRuneLimit) + "[truncated]",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("prompt missing %q in %q", want, prompt)
		}
	}
	for _, notWant := range []string{
		strings.Repeat("历", historyItemRuneLimit+1),
		"用户输入: " + strings.Repeat("问", currentMessageRuneLimit+1),
	} {
		if strings.Contains(prompt, notWant) {
			t.Fatalf("prompt included over-limit content %q in %q", notWant, prompt)
		}
	}
}

func TestInvalidForceKindIsNotForcedQA(t *testing.T) {
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{
		Message:   "agent 如何落地",
		ForceKind: contract.IntentKind("invalid"),
	})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("invalid forced route = %#v, want qa/general_qa", route)
	}
	if route.Confidence == 1 || route.Reason == "forced by user" {
		t.Fatalf("invalid forced route = %#v, want distinguishable low-confidence fallback", route)
	}
}

func TestZeroConfidenceNonQAFallsBackToQA(t *testing.T) {
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:  contract.IntentKindResearch,
			Name:  contract.IntentNameWebResearch,
			Query: "agent 如何落地",
		},
	})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
	if route.Kind != contract.IntentKindQA {
		t.Fatalf("zero confidence route = %#v, want qa", route)
	}
}

func TestInvalidClassifierKindFallsBackToQA(t *testing.T) {
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:       contract.IntentKind("invalid"),
			Name:       contract.IntentNameWebResearch,
			Query:      "agent 如何落地",
			Confidence: 0.9,
		},
	})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("invalid classifier kind route = %#v, want qa/general_qa", route)
	}
}

func TestClassifierNetworkFieldsMatchNormalizedKind(t *testing.T) {
	cases := []struct {
		name        string
		decision    contract.AgentRoute
		wantKind    contract.IntentKind
		wantName    string
		wantScope   string
		wantNetwork bool
	}{
		{
			name: "search cannot keep network fields",
			decision: contract.AgentRoute{
				Kind:         contract.IntentKindSearch,
				Name:         contract.IntentNameLocalMachineSearch,
				Query:        "预算文件",
				Scope:        contract.ScopeNetwork,
				AllowNetwork: true,
				Confidence:   0.9,
			},
			wantKind:    contract.IntentKindSearch,
			wantName:    contract.IntentNameLocalMachineSearch,
			wantScope:   contract.ScopeLocal,
			wantNetwork: false,
		},
		{
			name: "research enforces network fields",
			decision: contract.AgentRoute{
				Kind:         contract.IntentKindResearch,
				Name:         contract.IntentNameWebResearch,
				Query:        "agent latest",
				Scope:        contract.ScopeLocal,
				AllowNetwork: false,
				Confidence:   0.9,
			},
			wantKind:    contract.IntentKindResearch,
			wantName:    contract.IntentNameWebResearch,
			wantScope:   contract.ScopeNetwork,
			wantNetwork: true,
		},
		{
			name: "qa clears network fields",
			decision: contract.AgentRoute{
				Kind:         contract.IntentKindQA,
				Name:         contract.IntentNameGeneralQA,
				Query:        "解释一下 RAG",
				Scope:        contract.ScopeNetwork,
				AllowNetwork: true,
				Confidence:   0.9,
			},
			wantKind:    contract.IntentKindQA,
			wantName:    contract.IntentNameGeneralQA,
			wantScope:   "",
			wantNetwork: false,
		},
		{
			name: "action clears network fields",
			decision: contract.AgentRoute{
				Kind:         contract.IntentKindAction,
				Name:         contract.IntentNameOpenApp,
				Query:        "workflow action",
				Scope:        contract.ScopeNetwork,
				AllowNetwork: true,
				Confidence:   0.9,
			},
			wantKind:    contract.IntentKindAction,
			wantName:    contract.IntentNameOpenApp,
			wantScope:   "",
			wantNetwork: false,
		},
		{
			name: "discussion clears network fields",
			decision: contract.AgentRoute{
				Kind:         contract.IntentKindDiscussion,
				Name:         contract.IntentNameStartDiscussionProposal,
				Query:        "帮我讨论这个方案",
				Scope:        contract.ScopeNetwork,
				AllowNetwork: true,
				Confidence:   0.9,
			},
			wantKind:    contract.IntentKindDiscussion,
			wantName:    contract.IntentNameStartDiscussionProposal,
			wantScope:   "",
			wantNetwork: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New(fakeClassifier{ok: true, decision: tc.decision})
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.decision.Query})
			if route.Kind != tc.wantKind || route.Name != tc.wantName || route.Scope != tc.wantScope || route.AllowNetwork != tc.wantNetwork {
				t.Fatalf("route = %#v, want kind=%s name=%s scope=%s allow_network=%t", route, tc.wantKind, tc.wantName, tc.wantScope, tc.wantNetwork)
			}
		})
	}
}

func TestClassifierKindNormalizesCasingAndWhitespace(t *testing.T) {
	cases := []struct {
		name     string
		decision contract.AgentRoute
		wantKind contract.IntentKind
		wantName string
	}{
		{
			name: "research whitespace",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKind(" Research "),
				Name:       contract.IntentNameWebResearch,
				Query:      "agent latest",
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindResearch,
			wantName: contract.IntentNameWebResearch,
		},
		{
			name: "search uppercase",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKind("SEARCH"),
				Name:       contract.IntentNameLocalMachineSearch,
				Query:      "预算文件",
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindSearch,
			wantName: contract.IntentNameLocalMachineSearch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New(fakeClassifier{ok: true, decision: tc.decision})
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.decision.Query})
			if route.Kind != tc.wantKind || route.Name != tc.wantName {
				t.Fatalf("route = %#v, want kind=%s name=%s", route, tc.wantKind, tc.wantName)
			}
		})
	}
}

func TestClassifierNameNormalizesCasingAndWhitespace(t *testing.T) {
	cases := []struct {
		name     string
		decision contract.AgentRoute
		wantName string
	}{
		{
			name: "mixed case",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindSearch,
				Name:       "Task_History_Search",
				Query:      "任务记录",
				Confidence: 0.9,
			},
			wantName: contract.IntentNameTaskHistorySearch,
		},
		{
			name: "trimmed",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindSearch,
				Name:       " task_history_search ",
				Query:      "任务记录",
				Confidence: 0.9,
			},
			wantName: contract.IntentNameTaskHistorySearch,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New(fakeClassifier{ok: true, decision: tc.decision})
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.decision.Query})
			if route.Kind != contract.IntentKindSearch || route.Name != tc.wantName {
				t.Fatalf("route = %#v, want search/%s", route, tc.wantName)
			}
		})
	}
}

func TestClassifierScopeNormalizesBeforeNetworkSanitization(t *testing.T) {
	r := New(fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:         contract.IntentKindQA,
			Name:         contract.IntentNameGeneralQA,
			Query:        "解释一下 RAG",
			Scope:        " Network ",
			AllowNetwork: true,
			Confidence:   0.9,
		},
	})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: "解释一下 RAG"})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA || route.Scope != "" || route.AllowNetwork {
		t.Fatalf("route = %#v, want qa/general_qa without network fields", route)
	}
}

func TestPIDQuestionDoesNotRouteToKillProcess(t *testing.T) {
	message := "kill -9 是什么意思"
	hint := PreClassify(contract.AgentTurnRequest{Message: message})
	if hint.Kind == contract.IntentKindAction && hint.Name == contract.IntentNameKillProcess {
		t.Fatalf("%q hint = %#v, want not kill_process", message, hint)
	}
	r := New(fakeClassifier{ok: false})
	route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("%q route = %#v, want qa/general_qa", message, route)
	}
}
