package executors

import (
	"bytes"
	"context"
	"os/exec"
	"sync"
	"time"
)

type ClaudeExecutor struct {
	model  string
	mu     sync.Mutex
	status ExecutorStatus
}

func NewClaudeExecutor(model string) *ClaudeExecutor {
	if model == "" {
		model = "claude-sonnet-4-6"
	}
	return &ClaudeExecutor{model: model, status: StatusReady}
}

func (e *ClaudeExecutor) Name() string           { return "claude-code" }
func (e *ClaudeExecutor) Capabilities() []string { return []string{"code-gen", "refactor", "analysis"} }
func (e *ClaudeExecutor) Status() ExecutorStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *ClaudeExecutor) Execute(ctx context.Context, task Task) (Result, error) {
	e.mu.Lock()
	e.status = StatusBusy
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		e.status = StatusReady
		e.mu.Unlock()
	}()

	timeout := task.Timeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := []string{"claude", "-p", task.Prompt, "--output-format", "text"}

	start := time.Now()
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-lc", shellJoin(args))
	if task.Workdir != "" {
		cmd.Dir = task.Workdir
	}
	cmd.Env = buildEnv(task.Context)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	duration := time.Since(start)

	result := Result{TaskID: task.ID, Duration: duration}

	if ctx.Err() == context.DeadlineExceeded {
		result.Status = "timeout"
		result.Output = stderr.String()
		return result, nil
	}
	if err != nil {
		result.Status = "failed"
		result.Output = stderr.String()
		return result, nil
	}

	result.Status = "success"
	result.Output = stdout.String()
	return result, nil
}
