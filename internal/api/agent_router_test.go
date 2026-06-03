package api

import (
	"context"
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
