package router

import (
	"context"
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
		hint := PreClassify(contract.AgentTurnRequest{Message: tc.message})
		if hint.Kind != tc.kind || hint.Name != tc.name {
			t.Fatalf("%q hint = %#v, want kind=%s name=%s", tc.message, hint, tc.kind, tc.name)
		}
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
		route := r.Route(context.Background(), contract.AgentTurnRequest{Message: tc.message})
		if route.Kind != tc.kind || route.Name != tc.name {
			t.Fatalf("%q route = %#v, want kind=%s name=%s", tc.message, route, tc.kind, tc.name)
		}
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
