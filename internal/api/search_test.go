package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	router.ServeHTTP(queryRec, httptest.NewRequest(http.MethodPost, "/api/search/query", bytes.NewBufferString(`{"query":"FTS5 本地搜索","limit":5}`)))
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
	var response SearchAnswerResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Answer == "" || response.Citations[0].CitationID != "c1" {
		t.Fatalf("bad answer response: %#v", response)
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
	var response SearchAnswerResponse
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
