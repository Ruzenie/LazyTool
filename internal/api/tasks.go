package api

import (
	"context"
	"fmt"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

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
