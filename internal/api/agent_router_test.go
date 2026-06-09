package api

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestNormalizeRoutedIntentMapsKnownPipelines(t *testing.T) {
	cases := map[string]AgentPipelineIntent{
		"qa":         AgentIntentQA,
		"search":     AgentIntentSearch,
		"action":     AgentIntentAction,
		"research":   AgentIntentResearch,
		"workflow":   AgentIntentWorkflow,
		"  QA  ":     AgentIntentQA,
		"":           "",
		"weird":      "",
	}
	for input, want := range cases {
		if got := normalizeRoutedIntent(input); got != want {
			t.Fatalf("normalizeRoutedIntent(%q) = %q, want %q", input, got, want)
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

// TestClassifyAgentIntentEmptyMessageFails locks that an empty routed message
// yields ok=false so callers can apply their own default; a non-empty message
// always resolves to a pipeline via the shared router (qa fallback when no LLM).
func TestClassifyAgentIntentEmptyMessageFails(t *testing.T) {
	server := &Server{}
	if _, ok := server.classifyAgentIntent(context.Background(), "   ", nil); ok {
		t.Fatal("expected empty message to fail classification")
	}
	route, ok := server.classifyAgentIntent(context.Background(), "随便问一句", nil)
	if !ok {
		t.Fatal("expected non-empty message to resolve via shared router")
	}
	if route.Intent != AgentIntentQA {
		t.Fatalf("no-LLM weak message should fall back to qa, got %s", route.Intent)
	}
}

// TestAgentPipelineRegistryHasAllIntents locks that every routable intent has a
// registered pipeline handler, so dispatch can never silently fall through.
func TestAgentPipelineRegistryHasAllIntents(t *testing.T) {
	for _, intent := range []AgentPipelineIntent{
		AgentIntentQA, AgentIntentSearch, AgentIntentResearch, AgentIntentAction, AgentIntentDiscussion, AgentIntentWorkflow,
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
		AgentIntentQA, AgentIntentSearch, AgentIntentResearch, AgentIntentAction, AgentIntentDiscussion, AgentIntentWorkflow,
	} {
		if !strings.Contains(prompt, string(intent)) {
			t.Fatalf("router prompt is missing intent %s", intent)
		}
	}
}

// TestClassifyAgentIntentStrongSignalsShortCircuit locks the deterministic
// fast-path via the shared router: structural signals (URL/PID) and explicit
// network-search route without any LLM (server has no llmClient configured).
func TestClassifyAgentIntentStrongSignalsShortCircuit(t *testing.T) {
	cases := []struct {
		message      string
		intent       AgentPipelineIntent
		allowNetwork bool
	}{
		{"打开 https://example.com", AgentIntentAction, false},
		{"终止 PID 1234", AgentIntentAction, false},
		{"联网搜索 agent 如何落地", AgentIntentResearch, true},
		{"帮我 web search 一下向量数据库", AgentIntentResearch, true},
		{"帮我生成一个整理日报的工作流", AgentIntentWorkflow, false},
	}
	for _, tc := range cases {
		server := &Server{} // no LLM: only the shared heuristic can route these
		route, ok := server.classifyAgentIntent(context.Background(), tc.message, nil)
		if !ok {
			t.Fatalf("%q should route", tc.message)
		}
		if route.Intent != tc.intent {
			t.Fatalf("%q intent = %s, want %s", tc.message, route.Intent, tc.intent)
		}
		if route.AllowNetwork != tc.allowNetwork {
			t.Fatalf("%q allow_network = %v, want %v", tc.message, route.AllowNetwork, tc.allowNetwork)
		}
	}
}

// TestClassifyAgentIntentWeakSignalsFallBackToQA locks that genuinely weak
// inputs (no strong structural/lexical signal) fall back to qa when no LLM is
// configured, leaving the model in charge once one is available.
func TestClassifyAgentIntentWeakSignalsFallBackToQA(t *testing.T) {
	for _, message := range []string{"我们一起讨论个方案", "什么是 RAG", "解释一下这段代码"} {
		server := &Server{}
		route, ok := server.classifyAgentIntent(context.Background(), message, nil)
		if !ok {
			t.Fatalf("%q should route", message)
		}
		if route.Intent != AgentIntentQA {
			t.Fatalf("%q weak signal without LLM should be qa, got %s", message, route.Intent)
		}
	}
	// A strong local-history signal short-circuits to search via the shared
	// heuristic even with no LLM configured.
	server := &Server{}
	route, ok := server.classifyAgentIntent(context.Background(), "在我的历史任务里找一下", nil)
	if !ok || route.Intent != AgentIntentSearch {
		t.Fatalf("history signal should route to search, got %s (ok=%v)", route.Intent, ok)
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
		{"workflow draft -> workflow", "帮我创建一个整理日报的工作流", `{"intent":"workflow","query":"整理日报","confidence":0.88}`, AgentIntentWorkflow},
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
