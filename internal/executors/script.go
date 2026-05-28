package executors

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type ScriptExecutor struct {
	mu     sync.Mutex
	status ExecutorStatus
}

func NewScriptExecutor() *ScriptExecutor {
	return &ScriptExecutor{status: StatusReady}
}

func (e *ScriptExecutor) Name() string           { return "script" }
func (e *ScriptExecutor) Capabilities() []string { return []string{"shell", "python", "node"} }
func (e *ScriptExecutor) Status() ExecutorStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *ScriptExecutor) Execute(ctx context.Context, task Task) (Result, error) {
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

	start := time.Now()
	cmd := exec.CommandContext(ctx, "sh", "-c", task.Prompt)
	if task.Workdir != "" {
		cmd.Dir = task.Workdir
	}
	cmd.Env = buildEnv(task.Context)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	duration := time.Since(start)

	result := Result{
		TaskID:   task.ID,
		Duration: duration,
	}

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

var cachedPath string

func init() {
	path := os.Getenv("PATH")
	if path == "" {
		path = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
	}
	if home, err := os.UserHomeDir(); err == nil {
		path = home + "/.opencode/bin:" + home + "/.local/bin:" + path
	}
	cachedPath = path
}

func buildEnv(ctx map[string]any) []string {
	env := os.Environ()
	env = append(env, "PATH="+cachedPath)
	for k, v := range ctx {
		env = append(env, fmt.Sprintf("LAZY_%s=%v", strings.ToUpper(k), v))
	}
	return env
}
