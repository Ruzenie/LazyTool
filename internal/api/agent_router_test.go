package api

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestNormalizeRoutedIntentMapsKnownPipelines(t *testing.T) {
	cases := map[string]AgentPipelineIntent{
		"qa":       AgentIntentQA,
		"search":   AgentIntentSearch,
		"action":   AgentIntentAction,
		"research": AgentIntentResearch,
		"  QA  ":   AgentIntentQA,
		"":         "",
		"weird":    "",
	}
	for input, want := range cases {
		if got := normalizeRoutedIntent(input); got != want {
			t.Fatalf("normalizeRoutedIntent(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestHeuristicFallbackRouteUsesStructuralSignalsOnly(t *testing.T) {
	cases := []struct {
		message string
		intent  AgentPipelineIntent
	}{
		// Knowledge questions must NOT be dragged into search just because they
		// mention engineering words like "模块" or "agent" — they default to qa.
		{"agent 如何落地", AgentIntentQA},
		{"什么是 RAG", AgentIntentQA},
		{"帮我看下搜索模块", AgentIntentQA},
		// Structural signals (real URL, real PID) are the only action triggers.
		{"打开 https://example.com", AgentIntentAction},
		{"终止 PID 1234", AgentIntentAction},
	}
	for _, tc := range cases {
		if route := heuristicFallbackRoute(tc.message); route.Intent != tc.intent {
			t.Fatalf("%q fallback intent = %s, want %s", tc.message, route.Intent, tc.intent)
		}
	}
}

func TestClassifyAgentIntentParsesLLMDecision(t *testing.T) {
	server := &Server{
		llmClient: &discussionMockLLM{
			responses: []string{`{"intent":"qa","query":"什么是 agent","reason":"知识性"}`},
		},
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	route, ok := server.classifyAgentIntent(context.Background(), "agent 如何落地", nil)
	if !ok {
		t.Fatal("expected classification to succeed")
	}
	if route.Intent != AgentIntentQA {
		t.Fatalf("intent = %s, want qa", route.Intent)
	}
	if route.Query != "什么是 agent" {
		t.Fatalf("query = %q, want 什么是 agent", route.Query)
	}
}

func TestClassifyAgentIntentFailsWithoutLLM(t *testing.T) {
	server := &Server{}
	if _, ok := server.classifyAgentIntent(context.Background(), "随便问一句", nil); ok {
		t.Fatal("expected classification to fail without a configured LLM")
	}
}

// TestAgentPipelineRegistryHasAllIntents locks that every routable intent has a
// registered pipeline handler, so dispatch can never silently fall through.
func TestAgentPipelineRegistryHasAllIntents(t *testing.T) {
	for _, intent := range []AgentPipelineIntent{
		AgentIntentQA, AgentIntentSearch, AgentIntentResearch, AgentIntentAction, AgentIntentDiscussion,
	} {
		p, ok := lookupAgentPipeline(intent)
		if !ok {
			t.Fatalf("intent %s has no registered pipeline", intent)
		}
		if p.Handle == nil {
			t.Fatalf("intent %s pipeline has nil handler", intent)
		}
	}
	// The generated router prompt must mention every registered intent token.
	prompt := buildAgentRouteSystemPrompt()
	for _, intent := range []AgentPipelineIntent{
		AgentIntentQA, AgentIntentSearch, AgentIntentResearch, AgentIntentAction, AgentIntentDiscussion,
	} {
		if !strings.Contains(prompt, string(intent)) {
			t.Fatalf("router prompt is missing intent %s", intent)
		}
	}
}

// TestHeuristicPreClassifyStrongSignalsShortCircuit locks the deterministic
// fast-path: structural signals and explicit network-search skip the LLM.
func TestHeuristicPreClassifyStrongSignalsShortCircuit(t *testing.T) {
	cases := []struct {
		message      string
		intent       AgentPipelineIntent
		allowNetwork bool
	}{
		{"打开 https://example.com", AgentIntentAction, false},
		{"终止 PID 1234", AgentIntentAction, false},
		{"联网搜索 agent 如何落地", AgentIntentResearch, true},
		{"帮我 web search 一下向量数据库", AgentIntentResearch, true},
	}
	for _, tc := range cases {
		pre := heuristicPreClassify(tc.message)
		if !pre.ShortCircuit {
			t.Fatalf("%q should short-circuit", tc.message)
		}
		if pre.Route.Intent != tc.intent {
			t.Fatalf("%q intent = %s, want %s", tc.message, pre.Route.Intent, tc.intent)
		}
		if pre.Route.AllowNetwork != tc.allowNetwork {
			t.Fatalf("%q allow_network = %v, want %v", tc.message, pre.Route.AllowNetwork, tc.allowNetwork)
		}
		if pre.Route.Source != "preclassify" {
			t.Fatalf("%q source = %q, want preclassify", tc.message, pre.Route.Source)
		}
	}
}

// TestHeuristicPreClassifyWeakSignalsOnlyHint locks that softer lexical signals
// produce a hint but never short-circuit — the LLM stays in charge.
func TestHeuristicPreClassifyWeakSignalsOnlyHint(t *testing.T) {
	for _, message := range []string{"在我的历史任务里找一下", "我们一起讨论个方案", "帮我调研下竞品"} {
		pre := heuristicPreClassify(message)
		if pre.ShortCircuit {
			t.Fatalf("%q should not short-circuit (weak signal)", message)
		}
		if strings.TrimSpace(pre.Hint) == "" {
			t.Fatalf("%q should produce a hint", message)
		}
	}
	// A plain knowledge question yields neither short-circuit nor hint.
	pre := heuristicPreClassify("什么是 RAG")
	if pre.ShortCircuit || strings.TrimSpace(pre.Hint) != "" {
		t.Fatalf("plain question should be neutral, got %#v", pre)
	}
}

// TestClassifyAgentIntentGoldenRoutes is the golden table: fixed input -> expected
// pipeline. Strong-signal inputs are served by the pre-classifier (no LLM); the
// rest are routed by a mocked LLM. Re-run on every prompt/pre-classifier change.
func TestClassifyAgentIntentGoldenRoutes(t *testing.T) {
	cases := []struct {
		name        string
		message     string
		llmResponse string // empty => expected to short-circuit before the LLM
		want        AgentPipelineIntent
	}{
		{"plain question -> qa", "什么是 RAG，agent 如何落地", `{"intent":"qa","query":"什么是 RAG","confidence":0.9}`, AgentIntentQA},
		{"own history -> search", "我上周派发的任务结果", `{"intent":"search","query":"上周派发的任务结果","scope":"local","confidence":0.8}`, AgentIntentSearch},
		{"explicit research -> research", "调研下业界主流的向量数据库", `{"intent":"research","query":"业界主流向量数据库","allow_network":true,"confidence":0.9}`, AgentIntentResearch},
		{"open app -> action (llm)", "打开飞书", `{"intent":"action","query":"打开飞书","confidence":0.9}`, AgentIntentAction},
		{"discuss a plan -> discussion", "我们一起讨论一个搜索优化方案", `{"intent":"discussion","query":"搜索优化方案","confidence":0.85}`, AgentIntentDiscussion},
		// Strong signals are served by the pre-classifier; llmResponse is ignored.
		{"url -> action (preclassify)", "打开 https://example.com", `{"intent":"qa","query":"x"}`, AgentIntentAction},
		{"explicit web search -> research (preclassify)", "联网搜索 agent 如何落地", `{"intent":"qa","query":"x"}`, AgentIntentResearch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := &Server{
				llmClient: &discussionMockLLM{responses: []string{tc.llmResponse}},
				cfg: &config.Config{
					Providers: map[string]config.Provider{
						"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
					},
					Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
				},
			}
			route, ok := server.classifyAgentIntent(context.Background(), tc.message, nil)
			if !ok {
				t.Fatalf("%q: classification failed", tc.message)
			}
			if route.Intent != tc.want {
				t.Fatalf("%q intent = %s, want %s", tc.message, route.Intent, tc.want)
			}
		})
	}
}
