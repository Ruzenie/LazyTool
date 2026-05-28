package executors

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"
)

type AgentCLIExecutor struct {
	name         string
	capabilities []string
	buildArgs    func(Task) []string
	mu           sync.Mutex
	status       ExecutorStatus
}

func NewCodexExecutor() *AgentCLIExecutor {
	return &AgentCLIExecutor{
		name:         "codex",
		capabilities: []string{"code-gen", "refactor", "analysis", "app-control"},
		status:       StatusReady,
		buildArgs: func(task Task) []string {
			args := []string{"codex", "exec", "--skip-git-repo-check", "--sandbox", "workspace-write"}
			if task.Workdir != "" {
				args = append(args, "-C", task.Workdir)
			}
			return append(args, task.Prompt)
		},
	}
}

func NewOpenCodeExecutor() *AgentCLIExecutor {
	return &AgentCLIExecutor{
		name:         "opencode",
		capabilities: []string{"code-gen", "refactor", "analysis"},
		status:       StatusReady,
		buildArgs: func(task Task) []string {
			args := []string{"opencode", "run"}
			if task.Workdir != "" {
				args = append(args, "--dir", task.Workdir)
			}
			return append(args, task.Prompt)
		},
	}
}

func (e *AgentCLIExecutor) Name() string           { return e.name }
func (e *AgentCLIExecutor) Capabilities() []string { return e.capabilities }
func (e *AgentCLIExecutor) Status() ExecutorStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

func (e *AgentCLIExecutor) Execute(ctx context.Context, task Task) (Result, error) {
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
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	cmd := exec.CommandContext(ctx, "/bin/zsh", "-lc", shellJoin(e.buildArgs(task)))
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
		result.Output = strings.TrimSpace(stderr.String() + "\n" + stdout.String())
		return result, nil
	}
	result.Status = "success"
	result.Output = stdout.String()
	return result, nil
}

func shellJoin(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, arg := range args {
		quoted = append(quoted, shellQuote(arg))
	}
	return strings.Join(quoted, " ")
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
