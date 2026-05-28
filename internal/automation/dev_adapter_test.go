package automation

import (
	"context"
	"testing"
	"time"
)

type queuedTask struct {
	executor string
	prompt   string
	workdir  string
}

type fakeTaskQueue struct {
	taskID string
	queued queuedTask
}

func (q *fakeTaskQueue) Queue(ctx context.Context, executor, prompt, workdir string) (string, error) {
	q.queued = queuedTask{executor: executor, prompt: prompt, workdir: workdir}
	return q.taskID, nil
}

func TestDevTaskAdapterQueuesTask(t *testing.T) {
	queue := &fakeTaskQueue{taskID: "manual-1"}
	adapter := NewDevTaskAdapter(queue)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "dev.run_cli_task", Target: "codex", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"prompt": "review this repo", "workdir": "/tmp/project"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if queue.queued.executor != "codex" || queue.queued.prompt != "review this repo" || queue.queued.workdir != "/tmp/project" {
		t.Fatalf("bad queued task: %#v", queue.queued)
	}
	if receipt.Status != "success" || receipt.Summary != "已派发给 codex：manual-1" || receipt.DurationMS < 0 {
		t.Fatalf("bad receipt: %#v", receipt)
	}
	if time.Since(receipt.CreatedAt) > time.Second {
		t.Fatal("receipt timestamp not set")
	}
}

func TestFrontmostContextUsesAppleScript(t *testing.T) {
	runner := &fakeRunner{output: "LazyTool\nMain Window\n"}
	adapter := NewCommandAdapter(runner)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.read_frontmost_context", DeviceID: "local-mac", Risk: RiskMedium,
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" || receipt.Summary != "前台应用：LazyTool，窗口：Main Window" {
		t.Fatalf("bad receipt: %#v", receipt)
	}
}
