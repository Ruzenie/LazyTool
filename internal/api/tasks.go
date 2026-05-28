package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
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
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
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
	if executorName == "" {
		executorName = "codex"
	}
	task := executors.Task{
		ID:      fmt.Sprintf("manual-%d", time.Now().UnixNano()),
		Prompt:  prompt,
		Workdir: workdir,
	}

	go func() {
		result, err := s.execMgr.Execute(ctx, executorName, task)
		if err != nil {
			result = executors.Result{TaskID: task.ID, Output: err.Error(), Status: "failed"}
		}
		s.store.SaveTaskResult(core.TaskResult{
			TaskID:   result.TaskID,
			Output:   result.Output,
			Status:   result.Status,
			Duration: result.Duration,
		})
		s.bus.Publish(core.Event{Type: "task.completed", Payload: result})
	}()
	return task.ID, nil
}
