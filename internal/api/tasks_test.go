package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestDeleteTaskRoute(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SaveTaskResult(core.TaskResult{TaskID: "manual-1", Output: "x", Status: "success"}); err != nil {
		t.Fatal(err)
	}

	server := &Server{store: store}

	rec := performTaskRequest(server, http.MethodDelete, "/api/tasks/manual-1")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status %d body %s", rec.Code, rec.Body.String())
	}

	results, err := store.ListTaskResults(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("expected task removed, got %+v", results)
	}

	missing := performTaskRequest(server, http.MethodDelete, "/api/tasks/manual-1")
	if missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing task, got %d", missing.Code)
	}
}

func TestDeleteTaskRouteRemovesSearchDocument(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SaveTaskResult(core.TaskResult{TaskID: "manual-indexed", Output: "冒烟测试任务", Status: "success"}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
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
	document := search.Document{
		ID:          search.NewSourceID(search.SourceApp, "lazytool://tasks/manual-indexed", "任务 manual-indexed"),
		SourceID:    source.ID,
		URI:         "lazytool://tasks/manual-indexed",
		Title:       "任务 manual-indexed",
		ContentHash: "hash-indexed",
		ModifiedAt:  time.Now(),
	}
	if err := searchStore.ReplaceDocument(context.Background(), document, []search.Chunk{{
		ID:         "chunk-indexed",
		DocumentID: document.ID,
		Text:       "冒烟测试任务",
	}}); err != nil {
		t.Fatal(err)
	}
	server := &Server{store: store, searchStore: searchStore}

	rec := performTaskRequest(server, http.MethodDelete, "/api/tasks/manual-indexed")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status %d body %s", rec.Code, rec.Body.String())
	}
	result, err := searchStore.Query(context.Background(), search.QueryRequest{Query: "冒烟测试任务", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 0 {
		t.Fatalf("deleted task remained searchable: %#v", result.Hits)
	}
}

func performTaskRequest(server *Server, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)
	return rec
}
