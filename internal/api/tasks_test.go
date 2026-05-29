package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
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

func performTaskRequest(server *Server, method, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(""))
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)
	return rec
}
