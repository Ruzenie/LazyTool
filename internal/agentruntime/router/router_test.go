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
	hints    []HeuristicHint
	requests []contract.AgentTurnRequest
}

func (f *fakeClassifier) Classify(_ context.Context, req contract.AgentTurnRequest, hint HeuristicHint) (contract.AgentRoute, bool) {
	f.hints = append(f.hints, hint)
	f.requests = append(f.requests, req)
	return f.decision, f.ok
}

func TestHeuristicStrongSignalsAreStructuralOnly(t *testing.T) {
	structural := []struct {
		message string
		kind    contract.IntentKind
		name    string
	}{
		{"打开 https://example.com", contract.IntentKindAction, contract.IntentNameOpenURL},
		{"终止 PID 1234", contract.IntentKindAction, contract.IntentNameKillProcess},
	}
	for _, tc := range structural {
		t.Run(tc.message, func(t *testing.T) {
			hint := PreClassify(contract.AgentTurnRequest{Message: tc.message})
			if !hint.Strong || hint.Kind != tc.kind || hint.Name != tc.name {
				t.Fatalf("hint = %#v, want strong %s/%s", hint, tc.kind, tc.name)
			}
		})
	}

	ordinaryBusinessIntents := []string{
		"联网搜索 agent 如何落地",
		"找一下我电脑里的 xxx",
		"我上次的任务结果在哪",
		"搜索最近讨论里的索引方案",
		"打开飞书",
		"帮我讨论这个方案",
		"帮我生成一个整理日报的工作流",
		"生成一张小狗的照片",
	}
	for _, message := range ordinaryBusinessIntents {
		t.Run(message, func(t *testing.T) {
			hint := PreClassify(contract.AgentTurnRequest{Message: message})
			if hint.Kind != "" || hint.Name != "" || hint.Strong {
				t.Fatalf("hint = %#v, want no local intent hint", hint)
			}
		})
	}
}

func TestOrdinaryBusinessIntentsNeedClassifier(t *testing.T) {
	messages := []string{
		"联网搜索 agent 如何落地",
		"找一下我电脑里的 xxx",
		"打开飞书",
		"帮我讨论这个方案",
		"帮我生成一个整理日报的工作流",
		"生成一张小狗的照片",
	}
	r := New(nil)
	for _, message := range messages {
		t.Run(message, func(t *testing.T) {
			route := r.Route(context.Background(), contract.AgentTurnRequest{Message: message})
			if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
				t.Fatalf("route = %#v, want qa/general_qa without classifier", route)
			}
		})
	}
}

func TestClassifierRoutesRegisteredBusinessIntents(t *testing.T) {
	cases := []struct {
		name     string
		message  string
		decision contract.AgentRoute
		wantKind contract.IntentKind
		wantName string
	}{
		{
			name:    "research",
			message: "联网搜索 agent 如何落地",
			decision: contract.AgentRoute{
				Kind:         contract.IntentKindResearch,
				Name:         contract.IntentNameWebResearch,
				Query:        "agent 如何落地",
				AllowNetwork: true,
				Confidence:   0.9,
			},
			wantKind: contract.IntentKindResearch,
			wantName: contract.IntentNameWebResearch,
		},
		{
			name:    "search",
			message: "找一下我电脑里的 xxx",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindSearch,
				Name:       contract.IntentNameLocalMachineSearch,
				Query:      "xxx",
				Scope:      contract.ScopeLocal,
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindSearch,
			wantName: contract.IntentNameLocalMachineSearch,
		},
		{
			name:    "action",
			message: "打开飞书",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindAction,
				Name:       contract.IntentNameOpenApp,
				Query:      "飞书",
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindAction,
			wantName: contract.IntentNameOpenApp,
		},
		{
			name:    "discussion",
			message: "帮我讨论这个方案",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindDiscussion,
				Name:       contract.IntentNameStartDiscussionProposal,
				Query:      "这个方案",
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindDiscussion,
			wantName: contract.IntentNameStartDiscussionProposal,
		},
		{
			name:    "workflow",
			message: "帮我生成一个整理日报的工作流",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindWorkflow,
				Name:       contract.IntentNameCreateWorkflowDraft,
				Query:      "整理日报",
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindWorkflow,
			wantName: contract.IntentNameCreateWorkflowDraft,
		},
		{
			name:    "media",
			message: "生成一张小狗的照片",
			decision: contract.AgentRoute{
				Kind:       contract.IntentKindMedia,
				Name:       contract.IntentNameGenerateImage,
				Query:      "小狗的照片",
				Confidence: 0.9,
			},
			wantKind: contract.IntentKindMedia,
			wantName: contract.IntentNameGenerateImage,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			classifier := &fakeClassifier{ok: true, decision: tc.decision}
			route := New(classifier).Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
			if route.Kind != tc.wantKind || route.Name != tc.wantName {
				t.Fatalf("route = %#v, want %s/%s", route, tc.wantKind, tc.wantName)
			}
			if len(classifier.requests) != 1 || classifier.requests[0].Message != tc.message {
				t.Fatalf("classifier requests = %#v", classifier.requests)
			}
		})
	}
}

func TestStructuralSignalsShortCircuitClassifier(t *testing.T) {
	classifier := &fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:       contract.IntentKindQA,
			Name:       contract.IntentNameGeneralQA,
			Query:      "wrong",
			Confidence: 0.9,
		},
	}
	route := New(classifier).Route(context.Background(), contract.AgentTurnRequest{Message: "打开 https://example.com"})
	if route.Kind != contract.IntentKindAction || route.Name != contract.IntentNameOpenURL {
		t.Fatalf("route = %#v, want action/open_url", route)
	}
	if len(classifier.requests) != 0 {
		t.Fatalf("structural route should not call classifier: %#v", classifier.requests)
	}
}

func TestForceKindOverridesClassifier(t *testing.T) {
	classifier := &fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:  contract.IntentKindQA,
			Name:  contract.IntentNameGeneralQA,
			Query: "agent 如何落地",
		},
	}
	route := New(classifier).Route(context.Background(), contract.AgentTurnRequest{
		Message:   "agent 如何落地",
		ForceKind: contract.IntentKindResearch,
	})
	if route.Kind != contract.IntentKindResearch || route.Name != contract.IntentNameWebResearch {
		t.Fatalf("forced route = %#v", route)
	}
	if len(classifier.requests) != 0 {
		t.Fatalf("forced route should not call classifier: %#v", classifier.requests)
	}
}

func TestForceKindNormalizesCasingAndWhitespace(t *testing.T) {
	cases := []contract.IntentKind{
		contract.IntentKind(" Research "),
		contract.IntentKind("RESEARCH"),
	}
	r := New(nil)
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
	r := New(nil)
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
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{
		Message:       "重试",
		ControlAction: contract.ControlRetryPipeline,
		Context:       &contract.AgentTurnContext{PreviousRoute: &previous},
	})
	if route.Kind != contract.IntentKindSearch || route.Name != contract.IntentNameLocalMachineSearch || route.Query != "预算文件" || route.Scope != contract.ScopeLocal || route.AllowNetwork || route.Reason != "retry pipeline" {
		t.Fatalf("retry route = %#v, want sanitized previous route", route)
	}
}

func TestControlRetryPipelineMissingPreviousRouteFallsBackToQA(t *testing.T) {
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{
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
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{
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
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{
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
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{Message: "什么是 RAG", AllowNetwork: true})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA || route.AllowNetwork {
		t.Fatalf("route = %#v, want qa/general_qa without forced network", route)
	}
}

func TestLowConfidenceNonQAFallsBackToQA(t *testing.T) {
	r := New(&fakeClassifier{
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
	r := New(nil)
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
			route := New(&fakeClassifier{ok: true, decision: tc.route}).Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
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
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{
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
	route := New(&fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:  contract.IntentKindResearch,
			Name:  contract.IntentNameWebResearch,
			Query: "agent 如何落地",
		},
	}).Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
	if route.Kind != contract.IntentKindQA {
		t.Fatalf("zero confidence route = %#v, want qa", route)
	}
}

func TestInvalidClassifierKindFallsBackToQA(t *testing.T) {
	route := New(&fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:       contract.IntentKind("invalid"),
			Name:       contract.IntentNameWebResearch,
			Query:      "agent 如何落地",
			Confidence: 0.9,
		},
	}).Route(context.Background(), contract.AgentTurnRequest{Message: "agent 如何落地"})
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
			route := New(&fakeClassifier{ok: true, decision: tc.decision}).Route(context.Background(), contract.AgentTurnRequest{Message: tc.decision.Query})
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
			route := New(&fakeClassifier{ok: true, decision: tc.decision}).Route(context.Background(), contract.AgentTurnRequest{Message: tc.decision.Query})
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
			route := New(&fakeClassifier{ok: true, decision: tc.decision}).Route(context.Background(), contract.AgentTurnRequest{Message: tc.decision.Query})
			if route.Kind != contract.IntentKindSearch || route.Name != tc.wantName {
				t.Fatalf("route = %#v, want search/%s", route, tc.wantName)
			}
		})
	}
}

func TestClassifierScopeNormalizesBeforeNetworkSanitization(t *testing.T) {
	route := New(&fakeClassifier{
		ok: true,
		decision: contract.AgentRoute{
			Kind:         contract.IntentKindQA,
			Name:         contract.IntentNameGeneralQA,
			Query:        "解释一下 RAG",
			Scope:        " Network ",
			AllowNetwork: true,
			Confidence:   0.9,
		},
	}).Route(context.Background(), contract.AgentTurnRequest{Message: "解释一下 RAG"})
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
	route := New(nil).Route(context.Background(), contract.AgentTurnRequest{Message: message})
	if route.Kind != contract.IntentKindQA || route.Name != contract.IntentNameGeneralQA {
		t.Fatalf("%q route = %#v, want qa/general_qa", message, route)
	}
}
