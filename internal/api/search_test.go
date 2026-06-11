package api

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestSearchAPICreatesIndexesAndQueriesFolderSource(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "search.md"), []byte("SQLite FTS5 支持本地搜索和引用。"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	createBody := bytes.NewBufferString(`{"type":"folder","title":"Docs","path":"` + root + `","enabled":true}`)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/search/sources", createBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create source status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var source search.Source
	if err := json.Unmarshal(createRec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if source.ID == "" || source.Path != root {
		t.Fatalf("bad source response: %#v", source)
	}

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodPost, "/api/search/index", bytes.NewBufferString(`{"source_id":"`+source.ID+`"}`)))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("index status = %d body = %s", indexRec.Code, indexRec.Body.String())
	}

	queryRec := httptest.NewRecorder()
	router.ServeHTTP(queryRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"FTS5 本地搜索","limit":5,"body_content":true}`)))
	if queryRec.Code != http.StatusOK {
		t.Fatalf("query status = %d body = %s", queryRec.Code, queryRec.Body.String())
	}
	var response search.QueryResponse
	if err := json.Unmarshal(queryRec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Hits) != 1 {
		t.Fatalf("hits = %#v, want one", response.Hits)
	}
	if response.Hits[0].CitationID == "" || response.Hits[0].Title != "search.md" {
		t.Fatalf("bad hit: %#v", response.Hits[0])
	}
}

func TestSearchConfigAPIDefaultsOff(t *testing.T) {
	server := &Server{}
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("config status = %d body = %s", rec.Code, rec.Body.String())
	}
	var response struct {
		DeepSearchEnabled     bool   `json:"deep_search_enabled"`
		EmbeddingProvider     string `json:"embedding_provider"`
		EmbeddingModel        string `json:"embedding_model"`
		RerankEnabled         bool   `json:"rerank_enabled"`
		QueryExpansionEnabled bool   `json:"query_expansion_enabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.DeepSearchEnabled || response.RerankEnabled || response.QueryExpansionEnabled {
		t.Fatalf("search config should default off: %#v", response)
	}
}

func TestSearchConfigAPIKeepsQueryUnderstandingForStandardSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	cfg := &config.Config{
		Server: config.ServerConfig{Port: 8080, DataDir: filepath.Join(dir, "data")},
		Providers: map[string]config.Provider{
			"openai": {
				APIKey:       "sk-test",
				BaseURL:      "https://api.openai.com/v1",
				DefaultModel: "gpt-4o",
				Protocol:     "openai_chat_completions",
			},
		},
		Notify: map[string]config.NotifyConfig{},
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	server := &Server{cfg: cfg, cfgPath: path}
	router := server.Router()

	body := bytes.NewBufferString(`{
		"deep_search_enabled":false,
		"embedding_provider":" openai ",
		"embedding_model":" text-embedding-3-large ",
		"rerank_enabled":true,
		"query_expansion_enabled":true
	}`)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/search/config", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("update config status = %d body = %s", rec.Code, rec.Body.String())
	}
	var response struct {
		DeepSearchEnabled     bool   `json:"deep_search_enabled"`
		EmbeddingProvider     string `json:"embedding_provider"`
		EmbeddingModel        string `json:"embedding_model"`
		RerankEnabled         bool   `json:"rerank_enabled"`
		QueryExpansionEnabled bool   `json:"query_expansion_enabled"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.DeepSearchEnabled || response.RerankEnabled {
		t.Fatalf("disabled deep search should clear high cost features: %#v", response)
	}
	if !response.QueryExpansionEnabled {
		t.Fatalf("AI query understanding should remain available for standard search: %#v", response)
	}
	if response.EmbeddingProvider != "openai" || response.EmbeddingModel != "text-embedding-3-large" {
		t.Fatalf("embedding config should be trimmed and preserved: %#v", response)
	}
}

func TestSearchConfigAPIRequiresEmbeddingModelWhenProviderSet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	cfg := &config.Config{
		Server: config.ServerConfig{Port: 8080, DataDir: filepath.Join(dir, "data")},
		Providers: map[string]config.Provider{
			"openai": {
				APIKey:       "sk-test",
				BaseURL:      "https://api.openai.com/v1",
				DefaultModel: "gpt-4o",
				Protocol:     "openai_chat_completions",
			},
		},
		Notify: map[string]config.NotifyConfig{},
	}
	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	server := &Server{cfg: cfg, cfgPath: path}
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/search/config", bytes.NewBufferString(`{
		"deep_search_enabled":true,
		"embedding_provider":"openai",
		"embedding_model":""
	}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body = %s, want bad request", rec.Code, rec.Body.String())
	}
}

func TestNormalizeAgentSessionMemoryCapsTargetsAndChoices(t *testing.T) {
	longQuery := strings.Repeat("query", 100)
	longTitle := strings.Repeat("标题", 80)
	longPath := strings.Repeat("路径/", 100)
	longSummary := strings.Repeat("摘要", 160)
	longChoiceID := strings.Repeat("choice/", 80)
	longKind := strings.Repeat("kind", 20)
	longSnippet := strings.Repeat("片段", 160)
	targets := []agentapi.MemoryTarget{}
	for i := 0; i < 7; i++ {
		targets = append(targets, agentapi.MemoryTarget{
			Type:        "folder",
			Title:       longTitle,
			URI:         "file:///tmp/item",
			Path:        longPath,
			SourceTitle: "课程资料",
			Summary:     longSummary,
		})
	}
	choices := []search.SearchChoice{}
	for i := 0; i < 12; i++ {
		choices = append(choices, search.SearchChoice{
			ID:           longChoiceID,
			Kind:         longKind,
			SourceID:     longPath,
			SourceTitle:  longTitle,
			DocumentID:   longPath,
			PathPrefix:   longPath,
			Title:        longTitle,
			RelativePath: longPath,
			ParentPath:   longPath,
			Snippet:      longSnippet,
			UpdatedAt:    time.Now(),
		})
	}
	activeTask := &agentapi.MemoryTask{Topic: longTitle, Status: " active "}

	got := normalizeAgentSessionMemory(agentapi.SessionMemory{
		LastIntent:          " search ",
		LastPipeline:        " search ",
		LastSearchQuery:     longQuery,
		LastResolvedTargets: targets,
		LastSearchChoices:   choices,
		LastSelectedTarget: &agentapi.MemoryTarget{
			Type:        " file ",
			Title:       longTitle,
			URI:         " file:///tmp/selected ",
			Path:        longPath,
			SourceTitle: longTitle,
			Summary:     longSummary,
		},
		ActiveTask: activeTask,
	})

	if len(got.LastResolvedTargets) != 5 {
		t.Fatalf("targets=%d, want 5", len(got.LastResolvedTargets))
	}
	if len(got.LastSearchChoices) != 10 {
		t.Fatalf("choices=%d, want 10", len(got.LastSearchChoices))
	}
	if len([]rune(got.LastSearchQuery)) > agentMemoryMaxQuery {
		t.Fatalf("query not capped: %d", len([]rune(got.LastSearchQuery)))
	}
	target := got.LastResolvedTargets[0]
	if len([]rune(target.Title)) > agentMemoryMaxTitle {
		t.Fatalf("target title not capped: %d", len([]rune(target.Title)))
	}
	if len([]rune(target.Path)) > agentMemoryMaxPath {
		t.Fatalf("target path not capped: %d", len([]rune(target.Path)))
	}
	if len([]rune(target.Summary)) > agentMemoryMaxSummary {
		t.Fatalf("target summary not capped: %d", len([]rune(target.Summary)))
	}
	choice := got.LastSearchChoices[0]
	if len([]rune(choice.ID)) > agentMemoryMaxPath {
		t.Fatalf("choice id not capped: %d", len([]rune(choice.ID)))
	}
	if len([]rune(choice.Kind)) > agentMemoryMaxKind {
		t.Fatalf("choice kind not capped: %d", len([]rune(choice.Kind)))
	}
	if len([]rune(choice.SourceID)) > agentMemoryMaxPath {
		t.Fatalf("choice source id not capped: %d", len([]rune(choice.SourceID)))
	}
	if len([]rune(choice.DocumentID)) > agentMemoryMaxPath {
		t.Fatalf("choice document id not capped: %d", len([]rune(choice.DocumentID)))
	}
	if len([]rune(choice.PathPrefix)) > agentMemoryMaxPath {
		t.Fatalf("choice path prefix not capped: %d", len([]rune(choice.PathPrefix)))
	}
	if len([]rune(choice.Title)) > agentMemoryMaxTitle {
		t.Fatalf("choice title not capped: %d", len([]rune(choice.Title)))
	}
	if len([]rune(choice.RelativePath)) > agentMemoryMaxPath {
		t.Fatalf("choice relative path not capped: %d", len([]rune(choice.RelativePath)))
	}
	if len([]rune(choice.ParentPath)) > agentMemoryMaxPath {
		t.Fatalf("choice parent path not capped: %d", len([]rune(choice.ParentPath)))
	}
	if len([]rune(choice.Snippet)) > agentMemoryMaxSummary {
		t.Fatalf("choice snippet not capped: %d", len([]rune(choice.Snippet)))
	}
	if got.LastSelectedTarget == nil {
		t.Fatal("selected target should be preserved")
	}
	if got.LastSelectedTarget.Type != "file" {
		t.Fatalf("selected target type not trimmed: %#v", got.LastSelectedTarget)
	}
	if len([]rune(got.LastSelectedTarget.Path)) > agentMemoryMaxPath {
		t.Fatalf("selected target path not capped: %d", len([]rune(got.LastSelectedTarget.Path)))
	}
	if got.ActiveTask == nil {
		t.Fatal("active task should be preserved")
	}
	if len([]rune(got.ActiveTask.Topic)) > agentMemoryMaxTitle {
		t.Fatalf("active task topic not capped: %d", len([]rune(got.ActiveTask.Topic)))
	}
	if got.ActiveTask.Status != "active" {
		t.Fatalf("active task status not trimmed: %#v", got.ActiveTask)
	}
	if choices[0].Title != longTitle || choices[0].Snippet != longSnippet {
		t.Fatalf("input choice mutated: %#v", choices[0])
	}
	if activeTask.Topic != longTitle || activeTask.Status != " active " {
		t.Fatalf("input active task mutated: %#v", activeTask)
	}
	if strings.TrimSpace(got.UpdatedAt) == "" {
		t.Fatalf("updated_at should be set: %#v", got)
	}
}

func TestSearchQueryUsesAIUnderstandingWhenEnabled(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	source := search.Source{ID: "code", Type: search.SourceFolder, Title: "LazyTool", Path: "/tmp/lazytool", Enabled: true}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := search.Document{
		ID:          "doc-search-store",
		SourceID:    source.ID,
		URI:         "file:///tmp/lazytool/internal/search/store.go",
		Title:       "internal/search/store.go",
		ContentHash: "hash-search",
		ModifiedAt:  time.Now(),
		Metadata: `{
			"kind":"file",
			"index_version":2,
			"relative_path":"internal/search/store.go",
			"parent_path":"internal/search",
			"file_name":"store.go",
			"extension":"go"
		}`,
	}
	if err := searchStore.ReplaceDocument(context.Background(), document, []search.Chunk{{
		ID:         "chunk-search",
		DocumentID: document.ID,
		Ordinal:    0,
		Heading:    "file",
		Text:       "file\nstore.go\ninternal/search/store.go\ninternal/search\nquery indexer store",
	}}); err != nil {
		t.Fatal(err)
	}
	llm := &discussionMockLLM{
		responses: []string{`{"queries":["search module","internal/search","query indexer store"]}`},
	}
	server := &Server{
		searchStore: searchStore,
		llmClient:   llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Search: config.SearchConfig{
				DeepSearchEnabled:     false,
				QueryExpansionEnabled: true,
			},
		},
	}

	response, err := server.querySearch(context.Background(), searchStore, search.QueryRequest{Query: "帮我找一下 lazytool 的搜索模块在哪里", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}

	if len(response.Hits) == 0 || response.Hits[0].RelativePath != "internal/search/store.go" {
		t.Fatalf("expected AI-understood standard search to hit internal/search, got %#v", response.Hits)
	}
	if calls := llm.lastCalls(); len(calls) != 1 || !strings.Contains(calls[0].system, "查询理解器") {
		t.Fatalf("expected one query understanding call, got %#v", calls)
	}
}

func TestSearchAPIReturnsFileChoicesForAmbiguousFolderMatches(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "课程A"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "课程B"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程A", "实验一.md"), []byte("实验一 报告放在课程A目录。"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程B", "实验一.md"), []byte("实验一 报告放在课程B目录。"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	createBody := bytes.NewBufferString(`{"type":"folder","title":"课程资料","path":"` + root + `","enabled":true}`)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/search/sources", createBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create source status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var source search.Source
	if err := json.Unmarshal(createRec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodPost, "/api/search/index", bytes.NewBufferString(`{"source_id":"`+source.ID+`"}`)))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("index status = %d body = %s", indexRec.Code, indexRec.Body.String())
	}

	queryRec := httptest.NewRecorder()
	router.ServeHTTP(queryRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"实验一在哪","limit":5}`)))
	if queryRec.Code != http.StatusOK {
		t.Fatalf("query status = %d body = %s", queryRec.Code, queryRec.Body.String())
	}
	var response search.QueryResponse
	if err := json.Unmarshal(queryRec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.NeedsSelection || len(response.Choices) != 2 {
		t.Fatalf("expected two file choices, got %#v", response)
	}
	paths := map[string]bool{}
	for _, choice := range response.Choices {
		if choice.Kind != "file" || choice.DocumentID == "" || choice.SourceTitle != "课程资料" {
			t.Fatalf("bad choice: %#v", choice)
		}
		paths[choice.RelativePath] = true
	}
	if !paths["课程A/实验一.md"] || !paths["课程B/实验一.md"] {
		t.Fatalf("choices missing relative paths: %#v", response.Choices)
	}
}

func TestSearchAPIReturnsDirectoryAndFileChoicesForPathNameMatches(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "实验一"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "课程B"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "实验一", "2023081020-邹锐-实验1.docx"), []byte("binary-ish"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程B", "实验1.docx"), []byte("binary-ish"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	createBody := bytes.NewBufferString(`{"type":"folder","title":"代码目录","path":"` + root + `","enabled":true}`)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/search/sources", createBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create source status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var source search.Source
	if err := json.Unmarshal(createRec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodPost, "/api/search/index", bytes.NewBufferString(`{"source_id":"`+source.ID+`"}`)))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("index status = %d body = %s", indexRec.Code, indexRec.Body.String())
	}

	queryRec := httptest.NewRecorder()
	router.ServeHTTP(queryRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"实验一在哪","limit":10}`)))
	if queryRec.Code != http.StatusOK {
		t.Fatalf("query status = %d body = %s", queryRec.Code, queryRec.Body.String())
	}
	var response search.QueryResponse
	if err := json.Unmarshal(queryRec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.NeedsSelection {
		t.Fatalf("expected choices for ambiguous path matches, got %#v", response)
	}
	if !hasSearchChoice(response.Choices, "folder", "实验一") {
		t.Fatalf("missing folder choice: %#v", response.Choices)
	}
	if !hasSearchChoice(response.Choices, "file", "实验一/2023081020-邹锐-实验1.docx") {
		t.Fatalf("missing docx file-name choice: %#v", response.Choices)
	}
}

func TestSearchAPIRestrictsQueryToSelectedDocument(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "课程A"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "课程B"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程A", "实验一.md"), []byte("实验一 Alpha 只在课程A。"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程B", "实验一.md"), []byte("实验一 Beta 只在课程B。"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	createBody := bytes.NewBufferString(`{"type":"folder","title":"课程资料","path":"` + root + `","enabled":true}`)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/search/sources", createBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create source status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var source search.Source
	if err := json.Unmarshal(createRec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodPost, "/api/search/index", bytes.NewBufferString(`{"source_id":"`+source.ID+`"}`)))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("index status = %d body = %s", indexRec.Code, indexRec.Body.String())
	}
	firstRec := httptest.NewRecorder()
	router.ServeHTTP(firstRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"实验一","limit":5}`)))
	var first search.QueryResponse
	if err := json.Unmarshal(firstRec.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	var selectedID string
	for _, choice := range first.Choices {
		if choice.RelativePath == "课程B/实验一.md" {
			selectedID = choice.DocumentID
		}
	}
	if selectedID == "" {
		t.Fatalf("missing selectable document: %#v", first.Choices)
	}

	selectedRec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"query":"实验一","limit":5,"document_id":"` + selectedID + `","body_content":true}`)
	router.ServeHTTP(selectedRec, httptest.NewRequest(http.MethodPost, "/api/search/query", body))
	if selectedRec.Code != http.StatusOK {
		t.Fatalf("selected query status = %d body = %s", selectedRec.Code, selectedRec.Body.String())
	}
	var selected search.QueryResponse
	if err := json.Unmarshal(selectedRec.Body.Bytes(), &selected); err != nil {
		t.Fatal(err)
	}
	if selected.NeedsSelection || len(selected.Hits) != 1 {
		t.Fatalf("expected selected document hit without choices, got %#v", selected)
	}
	if selected.Hits[0].RelativePath != "课程B/实验一.md" || !strings.Contains(selected.Hits[0].Snippet, "Beta") {
		t.Fatalf("selected query returned wrong file: %#v", selected.Hits)
	}
}

func TestSearchAnswerGroundsResponseInHits(t *testing.T) {
	server := &Server{}
	router := server.Router()

	body := bytes.NewBufferString(`{
		"query":"搜索架构",
		"hits":[{"citation_id":"c1","title":"search.md","uri":"file:///tmp/search.md","snippet":"第一版使用 SQLite FTS5 做 BM25 召回。"}]
	}`)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/search/answer", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("answer status = %d body = %s", rec.Code, rec.Body.String())
	}
	var response search.AnswerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Answer == "" || response.Citations[0].CitationID != "c1" {
		t.Fatalf("bad answer response: %#v", response)
	}
	if strings.Contains(response.Answer, "SQLite FTS5") {
		t.Fatalf("answer should not dump raw citation snippets: %q", response.Answer)
	}
	if !strings.Contains(response.Answer, "[1]") {
		t.Fatalf("answer should reference citations by marker: %q", response.Answer)
	}
}

func TestSearchAnswerRejectsUnsupportedClaimWithoutHits(t *testing.T) {
	server := &Server{}
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/search/answer", bytes.NewBufferString(`{"query":"未知问题","hits":[]}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("answer status = %d body = %s", rec.Code, rec.Body.String())
	}
	var response search.AnswerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Answer != "没有找到足够证据，无法可靠回答这个问题。" {
		t.Fatalf("answer = %q", response.Answer)
	}
}

func TestSearchFeedbackAPIPersistsFeedback(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/search/feedback", bytes.NewBufferString(`{
		"query_log_id":"log-1",
		"citation_id":"c1",
		"rating":"helpful",
		"note":"引用准确"
	}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("feedback status = %d body = %s", rec.Code, rec.Body.String())
	}
	var response map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["id"] == "" || response["status"] != "recorded" {
		t.Fatalf("bad feedback response: %#v", response)
	}
}

func TestSearchAPIIndexesAppDataSource(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveDevice(core.Device{
		ID:       "local-mac",
		Name:     "开发 MacBook",
		Platform: "macos",
		Status:   "online",
		Meta: `{
			"Apps":[{"BundleID":"com.apple.Safari","Name":"Safari","PID":101,"IsFront":true}],
			"Processes":[
				{"PID":202,"PPID":1,"Name":"Codex","Command":"/usr/local/bin/codex","Args":"--project LazyTool","WorkingDir":"/Users/ruzenie/code/偷懒工具","CPUPercent":1.2,"MemoryPercent":0.8,"Kind":"agent","IsAgent":true},
				{"PID":303,"PPID":1,"Name":"node","Command":"/usr/local/bin/node","Args":"vite --host 127.0.0.1","Kind":"dev","IsAgent":false}
			]
		}`,
		LastSeen: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "manual-search-engine",
		Output:    "AI 搜索引擎使用 FTS5 索引任务历史。",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		store:              coreStore,
		searchStore:        searchStore,
		discussionSessions: discussion.NewSessionStore(),
	}
	router := server.Router()

	sourceBody := bytes.NewBufferString(`{"type":"app","title":"LazyTool 内部数据","enabled":true}`)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/search/sources", sourceBody))
	if createRec.Code != http.StatusOK {
		t.Fatalf("create app source status = %d body = %s", createRec.Code, createRec.Body.String())
	}
	var source search.Source
	if err := json.Unmarshal(createRec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}

	indexRec := httptest.NewRecorder()
	router.ServeHTTP(indexRec, httptest.NewRequest(http.MethodPost, "/api/search/index", bytes.NewBufferString(`{"source_id":"`+source.ID+`"}`)))
	if indexRec.Code != http.StatusOK {
		t.Fatalf("index app source status = %d body = %s", indexRec.Code, indexRec.Body.String())
	}
	var indexed search.IndexResult
	if err := json.Unmarshal(indexRec.Body.Bytes(), &indexed); err != nil {
		t.Fatal(err)
	}
	if indexed.IndexedDocuments == 0 || indexed.IndexedChunks == 0 {
		t.Fatalf("expected app documents indexed, got %#v", indexed)
	}

	queryRec := httptest.NewRecorder()
	router.ServeHTTP(queryRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"FTS5 任务历史","limit":5}`)))
	if queryRec.Code != http.StatusOK {
		t.Fatalf("query app source status = %d body = %s", queryRec.Code, queryRec.Body.String())
	}
	var response search.QueryResponse
	if err := json.Unmarshal(queryRec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !hasSearchHitTitle(response.Hits, "任务 manual-search-engine") {
		t.Fatalf("expected task search hit, got %#v", response.Hits)
	}

	deviceRec := httptest.NewRecorder()
	router.ServeHTTP(deviceRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"Safari Codex LazyTool","limit":5}`)))
	if deviceRec.Code != http.StatusOK {
		t.Fatalf("query device source status = %d body = %s", deviceRec.Code, deviceRec.Body.String())
	}
	var deviceResponse search.QueryResponse
	if err := json.Unmarshal(deviceRec.Body.Bytes(), &deviceResponse); err != nil {
		t.Fatal(err)
	}
	if !hasSearchHitTitle(deviceResponse.Hits, "设备 开发 MacBook") {
		t.Fatalf("expected device search hit, got %#v", deviceResponse.Hits)
	}
}

func TestAgentChatFollowupLocationUsesPreviousSearchContext(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "manual-search-engine",
		Output:    "AI 搜索引擎使用 FTS5 索引任务历史。",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		store:              coreStore,
		searchStore:        searchStore,
		discussionSessions: discussion.NewSessionStore(),
	}
	source := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := server.indexAppSearchSource(context.Background(), searchStore, source); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(agentapi.ChatRequest{
		Message: "在哪里",
		History: []agentapi.ChatMessage{
			{Role: "user", Content: "帮我找下搜索引擎任务历史"},
			{Role: "assistant", Content: "根据已检索到的证据：搜索引擎任务历史使用 FTS5 索引。"},
		},
	})
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.SearchPerformed || len(response.Knowledge) == 0 {
		t.Fatalf("expected follow-up to reuse previous search context, got %#v", response)
	}
	if response.Memory.LastSearchQuery == "在哪里" || !strings.Contains(response.Memory.LastSearchQuery, "搜索引擎") {
		t.Fatalf("expected returned memory to keep history search context, got %#v", response.Memory)
	}
}

func TestAgentChatFollowupLocationUsesRequestMemoryWithoutHistory(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "manual-search-engine",
		Output:    "AI 搜索引擎使用 FTS5 索引任务历史。",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{store: coreStore, searchStore: searchStore, discussionSessions: discussion.NewSessionStore()}
	source := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := server.indexAppSearchSource(context.Background(), searchStore, source); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(agentapi.ChatRequest{
		SessionID: "s1",
		Message:   "在哪里",
		Memory: agentapi.SessionMemory{
			LastPipeline:    "search",
			LastSearchQuery: "搜索引擎任务历史",
			LastResolvedTargets: []agentapi.MemoryTarget{{
				Type:  "app_task",
				Title: "任务 manual-search-engine",
				Path:  "lazytool://tasks/manual-search-engine",
			}},
		},
	})
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.SearchPerformed || response.Pipeline != "search" {
		t.Fatalf("expected search response, got %#v", response)
	}
	if len(response.Knowledge) == 0 {
		t.Fatalf("expected app search knowledge, got %#v", response.Knowledge)
	}
	if response.Memory.LastSearchQuery != "搜索引擎任务历史" || len(response.Memory.LastResolvedTargets) == 0 {
		t.Fatalf("expected returned memory to keep search context, got %#v", response.Memory)
	}
}

func TestAgentSearchResponseKeepsOperationalNoiseOutOfFolderLookup(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveDevice(core.Device{
		ID:       "local-mac",
		Name:     "开发 MacBook",
		Platform: "macos",
		Status:   "online",
		Meta:     `{"apps":[{"name":"LazyTool","pid":4567}],"processes":[{"name":"lazy-tool-server","pid":5678,"command":"LazyTool search smoke"}]}`,
		LastSeen: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "manual-smoke-test",
		Output:    "冒烟测试残留不应该混进搜索模块回答。",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		store:       coreStore,
		searchStore: searchStore,
		llmClient: &discussionMockLLM{
			responses: []string{`{"queries":["实验报告","实验数据","analysis report"]}`},
		},
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Search: config.SearchConfig{
				DeepSearchEnabled:     true,
				QueryExpansionEnabled: true,
			},
		},
	}
	source := search.Source{
		ID:      "folder-experiments",
		Type:    search.SourceFolder,
		Title:   "实验目录",
		Path:    "/tmp/experiments",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if err := searchStore.ReplaceDocument(context.Background(), search.Document{
		ID:          "experiment-report",
		SourceID:    source.ID,
		URI:         "file:///tmp/experiments/实验报告.md",
		Title:       "实验报告.md",
		ContentHash: "report",
		ModifiedAt:  time.Now(),
		Metadata:    `{"kind":"file","relative_path":"实验一/实验报告.md","parent_path":"实验一","file_name":"实验报告.md","extension":"md"}`,
	}, []search.Chunk{{
		ID:         "experiment-report-chunk",
		DocumentID: "experiment-report",
		Heading:    "content",
		Text:       "实验报告 实验数据 分析结论 analysis report",
	}}); err != nil {
		t.Fatal(err)
	}

	response, ok := server.agentSearchResponse("找一下我的实验报告")

	if !ok || !response.SearchPerformed || len(response.Knowledge) == 0 {
		t.Fatalf("expected folder lookup response, got ok=%v response=%#v", ok, response)
	}
	if strings.Contains(response.Message, "pid:") || strings.Contains(response.Message, "冒烟测试") {
		t.Fatalf("answer should not dump operational snippets: %q", response.Message)
	}
	for _, item := range response.Knowledge {
		if item.SourceType == string(search.SourceApp) && (strings.HasPrefix(item.Title, "设备 ") || strings.HasPrefix(item.Title, "任务 ")) {
			t.Fatalf("folder lookup should not surface device/task noise: %#v", response.Knowledge)
		}
		if strings.Contains(item.Content, "pid:") || strings.Contains(item.Content, "冒烟测试") {
			t.Fatalf("folder lookup should not keep operational snippets: %#v", response.Knowledge)
		}
	}
}

func TestAgentChatExplicitNewSearchOverridesOldMemory(t *testing.T) {
	routeMessage, forceSearch := resolveAgentFollowupMessage(agentapi.ChatRequest{
		Message: "帮我找下搜索模块",
		Memory: agentapi.SessionMemory{
			LastPipeline:    "search",
			LastSearchQuery: "工具模块",
			LastResolvedTargets: []agentapi.MemoryTarget{{
				Type:  "app_module",
				Title: "工具模块",
				Path:  "internal/api/tools.go",
			}},
		},
	})

	if forceSearch {
		t.Fatalf("explicit new search should not be treated as short follow-up")
	}
	if routeMessage != "帮我找下搜索模块" {
		t.Fatalf("routeMessage=%q", routeMessage)
	}
}

func TestAgentResearchIntentRecognizesNetworkQueryAndIgnoresOldMemory(t *testing.T) {
	routeMessage, forceResearch := resolveAgentResearchFollowupMessage(agentapi.ChatRequest{
		Message: "如何开发一个管理系统，请联网查询",
		Memory: agentapi.SessionMemory{
			LastPipeline:    "search",
			LastSearchQuery: "实验一在哪",
			LastResolvedTargets: []agentapi.MemoryTarget{{
				Type:  "file",
				Title: "实验一",
				Path:  "实验一/实验报告.md",
			}},
		},
	})

	if !forceResearch {
		t.Fatal("联网查询 should force research")
	}
	if routeMessage != "如何开发一个管理系统" {
		t.Fatalf("routeMessage=%q, want clean current topic", routeMessage)
	}
}

func TestAgentChatActionDoesNotOverwriteSearchMemory(t *testing.T) {
	req := agentapi.ChatRequest{
		Message: "停止其他应用",
		Memory: agentapi.SessionMemory{
			LastPipeline:    "search",
			LastSearchQuery: "工具模块",
			LastResolvedTargets: []agentapi.MemoryTarget{{
				Type:  "app_module",
				Title: "工具模块",
				Path:  "internal/api/tools.go",
			}},
		},
	}
	response := heuristicAgentResponse(req.Message)
	response.Pipeline = string(AgentIntentAction)
	got := memoryForAgentResponse(req, response)

	if got.LastSearchQuery != "工具模块" || len(got.LastResolvedTargets) != 1 {
		t.Fatalf("action should preserve search memory, got %#v", got)
	}
	if got.LastPipeline != "action" {
		t.Fatalf("last pipeline should record action, got %#v", got)
	}
}

func TestAgentSearchResponseDoesNotUseRemovedHardCodedModuleCatalog(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}

	response, ok := server.agentSearchResponse("搜索模块")

	if !ok || !response.SearchPerformed {
		t.Fatalf("expected search response, got ok=%v response=%#v", ok, response)
	}
	for _, item := range response.Knowledge {
		if item.Title == "搜索模块" {
			t.Fatalf("hard-coded module catalog should not be returned: %#v", response.Knowledge)
		}
	}
}

func TestSearchAPIReindexAppDataRemovesDeletedTasks(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "manual-smoke-test",
		Output:    "冒烟测试残留不应该在删除后被搜索到。",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		store:              coreStore,
		searchStore:        searchStore,
		discussionSessions: discussion.NewSessionStore(),
	}
	source := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := server.indexAppSearchSource(context.Background(), searchStore, source); err != nil {
		t.Fatal(err)
	}
	if deleted, err := coreStore.DeleteTaskResult("manual-smoke-test"); err != nil || !deleted {
		t.Fatalf("delete task deleted=%v err=%v", deleted, err)
	}
	if _, err := server.indexAppSearchSource(context.Background(), searchStore, source); err != nil {
		t.Fatal(err)
	}

	result, err := searchStore.Query(context.Background(), search.QueryRequest{Query: "冒烟测试残留", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 0 {
		t.Fatalf("deleted task remained searchable: %#v", result.Hits)
	}
}

func TestAgentSearchResponseIndexesDefaultAppData(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "manual-default-app-search",
		Output:    "默认内部数据源应该被首页 AI 搜索命中。",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		store:              coreStore,
		searchStore:        searchStore,
		discussionSessions: discussion.NewSessionStore(),
	}

	response, ok := server.agentSearchResponse("搜索 默认内部数据源")

	if !ok || !response.SearchPerformed {
		t.Fatalf("expected default app search response, got ok=%v response=%#v", ok, response)
	}
	if len(response.Knowledge) == 0 {
		t.Fatalf("expected app data knowledge, got %#v", response)
	}
}

func TestAgentSearchResponseExplainsMissingLocalFolderSources(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}

	response, ok := server.agentSearchResponse("帮我找一下实验一")

	if !ok || !response.SearchPerformed {
		t.Fatalf("expected search response, got ok=%v response=%#v", ok, response)
	}
	if !strings.Contains(response.Message, "本机目录") || !strings.Contains(response.Message, "添加") {
		t.Fatalf("message should explain local folder source setup, got %q", response.Message)
	}
}

func TestAgentSearchResponseAsksUserToSelectAmbiguousLocalFile(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "课程A"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "课程B"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程A", "实验一.md"), []byte("实验一 课程A。"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "课程B", "实验一.md"), []byte("实验一 课程B。"), 0o644); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	source := search.Source{
		ID:      search.NewSourceID(search.SourceFolder, "课程资料", root),
		Type:    search.SourceFolder,
		Title:   "课程资料",
		Path:    root,
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := search.NewFolderIndexer(searchStore).Index(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	server := &Server{searchStore: searchStore}

	response, ok := server.agentSearchResponse("实验一在哪")

	if !ok || !response.SearchPerformed || !response.NeedsSelection {
		t.Fatalf("expected ambiguous file selection, got ok=%v response=%#v", ok, response)
	}
	if len(response.SearchChoices) != 2 {
		t.Fatalf("choices = %#v, want two files", response.SearchChoices)
	}
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	knowledge, _ := payload["knowledge"].([]any)
	if len(knowledge) == 0 {
		t.Fatalf("knowledge missing from response: %s", raw)
	}
	firstKnowledge, _ := knowledge[0].(map[string]any)
	if firstKnowledge["source_title"] != "课程资料" {
		t.Fatalf("knowledge source_title = %#v, want 课程资料; payload=%s", firstKnowledge["source_title"], raw)
	}
}

func TestListSearchSourcesKeepsDefaultAppSourceDisabled(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	defaultSource := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: false,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(defaultSource); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/search/sources", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list sources status = %d body = %s", rec.Code, rec.Body.String())
	}
	var sources []search.Source
	if err := json.Unmarshal(rec.Body.Bytes(), &sources); err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0].Enabled {
		t.Fatalf("default app source disabled state was not preserved: %#v", sources)
	}
}

func hasSearchHitTitle(hits []search.Hit, title string) bool {
	for _, hit := range hits {
		if hit.Title == title {
			return true
		}
	}
	return false
}

func hasSearchChoice(choices []search.SearchChoice, kind, relativePath string) bool {
	for _, choice := range choices {
		if choice.Kind == kind && choice.RelativePath == relativePath {
			return true
		}
	}
	return false
}
