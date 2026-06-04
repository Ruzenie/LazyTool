package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
)

type fakeTasksBackend struct {
	results []core.TaskResult
	deleted string
}

func (b *fakeTasksBackend) ListTaskResults(limit int) ([]core.TaskResult, error) {
	return append([]core.TaskResult(nil), b.results...), nil
}

func (b *fakeTasksBackend) DeleteTaskResult(id string) (bool, error) {
	b.deleted = id
	return true, nil
}

func (b *fakeTasksBackend) QueueTask(context.Context, string, string, string) (string, error) {
	return "task-1", nil
}

func TestListTasksHandlerReturnsTaskRecords(t *testing.T) {
	backend := &fakeTasksBackend{results: []core.TaskResult{{
		TaskID:    "manual-1",
		Output:    "ok",
		Status:    "success",
		CreatedAt: time.Date(2026, 6, 4, 1, 2, 3, 0, time.UTC),
	}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/tasks", nil)

	ListTasksHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var tasks []taskRecordResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &tasks); err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 1 || tasks[0].ID != "manual-1" || tasks[0].Source != "manual" {
		t.Fatalf("tasks = %#v", tasks)
	}
}
