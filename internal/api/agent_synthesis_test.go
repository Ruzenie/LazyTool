package api

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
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
	citations := []search.Citation{
		{CitationID: "a", Title: "internal/search", Snippet: "search package"},
		{CitationID: "b", Title: "internal/search/store.go", Snippet: "func Query"},
	}

	answer := server.synthesizeSearchAnswer(context.Background(), "搜索模块在哪", citations, false, nil)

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
	citations := []search.Citation{{CitationID: "a", Title: "internal/search", Snippet: "x"}}

	answer := server.synthesizeSearchAnswer(context.Background(), "搜索模块在哪", citations, false, nil)

	if !strings.HasPrefix(answer, "找到了 ") {
		t.Fatalf("expected template fallback without LLM, got %q", answer)
	}
}

func TestSynthesizeDeepReadsFileBody(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "store.go"),
		[]byte("package search\n// SENTINEL_BODY_MARKER documents the query store.\nfunc Query() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	if err := searchStore.UpsertSource(search.Source{
		ID: "folder-code", Type: search.SourceFolder, Title: "Code", Path: root, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	llm := &discussionMockLLM{responses: []string{"store.go 负责查询 [1]。"}}
	server := newSynthesisTestServer(llm)
	server.searchStore = searchStore

	citations := []search.Citation{
		{CitationID: "a", Title: "store.go", URI: "file://" + filepath.Join(root, "store.go"), Snippet: "store.go"},
	}

	// Standard mode: prompt must NOT contain the file body.
	_ = server.synthesizeSearchAnswer(context.Background(), "store 是干嘛的", citations, false, nil)
	if calls := llm.lastCalls(); len(calls) != 1 || strings.Contains(calls[0].prompt, "SENTINEL_BODY_MARKER") {
		t.Fatalf("standard mode must not read file body, prompt=%q", calls[len(calls)-1].prompt)
	}

	// Deep mode: prompt MUST contain the real file body.
	llm2 := &discussionMockLLM{responses: []string{"store.go 负责查询 [1]。"}}
	server.llmClient = llm2
	_ = server.synthesizeSearchAnswer(context.Background(), "store 是干嘛的", citations, true, nil)
	if calls := llm2.lastCalls(); len(calls) != 1 || !strings.Contains(calls[0].prompt, "SENTINEL_BODY_MARKER") {
		t.Fatalf("deep mode must feed real file body to the LLM, prompt=%q", calls[0].prompt)
	}
}

func TestSynthesizeDeepReadsProjectStructureDir(t *testing.T) {
	root := t.TempDir()
	// Use a relative path that cannot collide with the real repo tree (the test
	// runs inside it, and projectRoot() is also a sandbox root).
	pkgDir := filepath.Join(root, "zzmodprobe", "engine")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "store.go"),
		[]byte("package engine\n// DIR_SENTINEL_MARKER: the query store entrypoint.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	if err := searchStore.UpsertSource(search.Source{
		ID: "folder-code", Type: search.SourceFolder, Title: "Code", Path: root, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	llm := &discussionMockLLM{responses: []string{"zzmodprobe/engine 负责检索 [1]。"}}
	server := newSynthesisTestServer(llm)
	server.searchStore = searchStore

	citations := []search.Citation{
		{CitationID: "a", Title: "项目目录 zzmodprobe/engine", URI: "lazytool://project-structure/zzmodprobe/engine", Snippet: "zzmodprobe/engine"},
	}

	_ = server.synthesizeSearchAnswer(context.Background(), "搜索模块在哪、是干嘛的", citations, true, nil)
	if calls := llm.lastCalls(); len(calls) != 1 || !strings.Contains(calls[0].prompt, "DIR_SENTINEL_MARKER") {
		t.Fatalf("deep mode must read representative files of a project-structure dir, prompt=%q", calls[0].prompt)
	}
}
