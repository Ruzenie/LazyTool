package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/core"
)

type TasksBackend interface {
	ListTaskResults(limit int) ([]core.TaskResult, error)
	DeleteTaskResult(id string) (bool, error)
	QueueTask(context.Context, string, string, string) (string, error)
}

type createTaskRequest struct {
	Executor string `json:"executor"`
	Prompt   string `json:"prompt"`
	Workdir  string `json:"workdir"`
}

type taskRecordResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Source      string     `json:"source"`
	Status      string     `json:"status"`
	DeviceID    string     `json:"deviceID,omitempty"`
	Output      string     `json:"output,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

func ListTasksHandler(backend TasksBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		results, err := backend.ListTaskResults(50)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		tasks := make([]taskRecordResponse, 0, len(results))
		for _, result := range results {
			tasks = append(tasks, taskRecordFromResult(result))
		}
		writeHTTPJSON(w, http.StatusOK, tasks)
	}
}

func CreateTaskHandler(backend TasksBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createTaskRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		taskID, err := backend.QueueTask(r.Context(), req.Executor, req.Prompt, req.Workdir)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"task_id": taskID, "status": "queued"})
	}
}

func DeleteTaskHandler(backend TasksBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			http.Error(w, "task id is required", http.StatusBadRequest)
			return
		}
		deleted, err := backend.DeleteTaskResult(id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !deleted {
			http.Error(w, "task not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"task_id": id, "status": "deleted"})
	}
}

func taskRecordFromResult(result core.TaskResult) taskRecordResponse {
	completedAt := result.CreatedAt
	return taskRecordResponse{
		ID:          result.TaskID,
		Name:        result.TaskID,
		Source:      taskSource(result.TaskID),
		Status:      result.Status,
		Output:      result.Output,
		CreatedAt:   result.CreatedAt,
		CompletedAt: &completedAt,
	}
}

func taskSource(taskID string) string {
	switch {
	case strings.HasPrefix(taskID, "task-"):
		return "rule"
	case strings.HasPrefix(taskID, "discussion-"):
		return "discussion"
	default:
		return "manual"
	}
}
