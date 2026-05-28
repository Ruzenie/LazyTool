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
	if req.Executor == "" {
		req.Executor = "codex"
	}

	task := executors.Task{
		ID:      fmt.Sprintf("manual-%d", time.Now().UnixNano()),
		Prompt:  req.Prompt,
		Workdir: req.Workdir,
	}

	go func() {
		result, err := s.execMgr.Execute(context.Background(), req.Executor, task)
		if err != nil {
			result = executors.Result{
				TaskID: task.ID,
				Output: err.Error(),
				Status: "failed",
			}
		}
		s.store.SaveTaskResult(core.TaskResult{
			TaskID:   result.TaskID,
			Output:   result.Output,
			Status:   result.Status,
			Duration: result.Duration,
		})
		s.bus.Publish(core.Event{Type: "task.completed", Payload: result})
	}()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"task_id": task.ID, "status": "queued"})
}
