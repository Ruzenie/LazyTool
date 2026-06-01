package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type CreateTaskRequest struct {
	Executor string `json:"executor"`
	Prompt   string `json:"prompt"`
	Workdir  string `json:"workdir"`
}

func (s *Server) ListTasks(w http.ResponseWriter, r *http.Request) {
	results, err := s.store.ListTaskResults(50)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	tasks := make([]TaskRecordResponse, 0, len(results))
	for _, result := range results {
		tasks = append(tasks, taskRecordResponse(result))
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tasks)
}

type TaskRecordResponse struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Source      string     `json:"source"`
	Status      string     `json:"status"`
	DeviceID    string     `json:"deviceID,omitempty"`
	Output      string     `json:"output,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

func taskRecordResponse(result core.TaskResult) TaskRecordResponse {
	completedAt := result.CreatedAt
	return TaskRecordResponse{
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

func (s *Server) DeleteTask(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		http.Error(w, "task store is not configured", http.StatusInternalServerError)
		return
	}
	id := chi.URLParam(r, "id")
	if id == "" {
		http.Error(w, "task id is required", http.StatusBadRequest)
		return
	}
	deleted, err := s.store.DeleteTaskResult(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !deleted {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	s.deleteSearchDocument(search.SourceApp, "lazytool://tasks/"+id)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"task_id": id, "status": "deleted"})
}

func (s *Server) CreateTask(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	taskID, err := s.QueueTask(context.Background(), req.Executor, req.Prompt, req.Workdir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"task_id": taskID, "status": "queued"})
}

func (s *Server) Queue(ctx context.Context, executor, prompt, workdir string) (string, error) {
	return s.QueueTask(ctx, executor, prompt, workdir)
}

func (s *Server) QueueTask(ctx context.Context, executorName, prompt, workdir string) (string, error) {
	if s == nil {
		return "", fmt.Errorf("server is not configured")
	}
	if s.execMgr == nil {
		return "", fmt.Errorf("executor manager is not configured")
	}
	if s.store == nil {
		return "", fmt.Errorf("task store is not configured")
	}
	if s.bus == nil {
		return "", fmt.Errorf("event bus is not configured")
	}
	if executorName == "" {
		executorName = "codex"
	}
	task := executors.Task{
		ID:      fmt.Sprintf("manual-%d", time.Now().UnixNano()),
		Prompt:  prompt,
		Workdir: workdir,
	}

	go func() {
		result, err := s.execMgr.Execute(context.Background(), executorName, task)
		if err != nil {
			result = executors.Result{TaskID: task.ID, Output: err.Error(), Status: "failed"}
		}
		if err := s.store.SaveTaskResult(core.TaskResult{
			TaskID:   result.TaskID,
			Output:   result.Output,
			Status:   result.Status,
			Duration: result.Duration,
		}); err != nil {
			result = executors.Result{
				TaskID:   task.ID,
				Output:   fmt.Sprintf("save task result: %v", err),
				Status:   "failed",
				Duration: result.Duration,
			}
		}
		s.bus.Publish(core.Event{Type: "task.completed", Payload: result})
	}()
	return task.ID, nil
}
