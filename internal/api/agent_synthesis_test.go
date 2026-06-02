package api

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func newSynthesisTestServer(llm *discussionMockLLM) *Server {
	return &Server{
		llmClient: llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
}

func TestSynthesizeSearchAnswerUsesLLM(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{"你的搜索模块在 internal/search [1]，入口是 store.go [2]。"},
	}
	server := newSynthesisTestServer(llm)
	citations := []SearchCitation{
		{CitationID: "a", Title: "internal/search", Snippet: "search package"},
		{CitationID: "b", Title: "internal/search/store.go", Snippet: "func Query"},
	}

	answer := server.synthesizeSearchAnswer(context.Background(), "搜索模块在哪", citations)

	if !strings.Contains(answer, "internal/search") || !strings.Contains(answer, "[1]") {
		t.Fatalf("expected synthesized answer with citations, got %q", answer)
	}
	if strings.HasPrefix(answer, "找到了 ") {
		t.Fatalf("synthesized answer should not be the template, got %q", answer)
	}
	calls := llm.lastCalls()
	if len(calls) != 1 || !strings.Contains(calls[0].system, "本地检索助手") {
		t.Fatalf("expected one synthesis call, got %#v", calls)
	}
}

func TestSynthesizeSearchAnswerFallsBackWithoutLLM(t *testing.T) {
	server := &Server{}
	citations := []SearchCitation{{CitationID: "a", Title: "internal/search", Snippet: "x"}}

	answer := server.synthesizeSearchAnswer(context.Background(), "搜索模块在哪", citations)

	if !strings.HasPrefix(answer, "找到了 ") {
		t.Fatalf("expected template fallback without LLM, got %q", answer)
	}
}
