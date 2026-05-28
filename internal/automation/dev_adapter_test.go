package automation

import (
	"context"
	"errors"
	"strings"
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
	err    error
	queued queuedTask
	calls  int
}

func (q *fakeTaskQueue) Queue(ctx context.Context, executor, prompt, workdir string) (string, error) {
	q.calls++
	q.queued = queuedTask{executor: executor, prompt: prompt, workdir: workdir}
	return q.taskID, q.err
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

func TestDevTaskAdapterNilQueueReturnsFailedReceipt(t *testing.T) {
	tests := []struct {
		name    string
		adapter *DevTaskAdapter
	}{
		{name: "nil adapter"},
		{name: "nil queue", adapter: NewDevTaskAdapter(nil)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			receipt, err := tt.adapter.Execute(context.Background(), Preview{
				ID: "preview-1", Action: "dev.run_cli_task", Target: "cursor", DeviceID: "local-mac", Risk: RiskMedium,
				Parameters: map[string]string{"prompt": "review this repo"},
			})
			if err == nil {
				t.Fatal("expected error")
			}
			if err.Error() != "dev task queue is not configured" {
				t.Fatalf("bad error: %v", err)
			}
			if receipt.Status != "failed" || receipt.Summary != "dev task queue is not configured" || receipt.Error != "dev task queue is not configured" {
				t.Fatalf("bad receipt: %#v", receipt)
			}
			if receipt.PreviewID != "preview-1" || receipt.Action != "dev.run_cli_task" || receipt.Target != "cursor" || receipt.DeviceID != "local-mac" || receipt.Risk != RiskMedium {
				t.Fatalf("receipt lost preview context: %#v", receipt)
			}
			if receipt.CreatedAt.IsZero() || receipt.DurationMS < 0 {
				t.Fatalf("receipt timing not set: %#v", receipt)
			}
		})
	}
}

func TestDevTaskAdapterBlankPromptDoesNotQueue(t *testing.T) {
	queue := &fakeTaskQueue{taskID: "manual-1"}
	adapter := NewDevTaskAdapter(queue)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "dev.run_cli_task", Target: "codex", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"prompt": " \t\n", "workdir": "/tmp/project"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "prompt is required" {
		t.Fatalf("bad error: %v", err)
	}
	if queue.calls != 0 {
		t.Fatalf("queue called %d times", queue.calls)
	}
	if receipt.Status != "failed" || receipt.Summary != "prompt is required" || receipt.Error != "prompt is required" {
		t.Fatalf("bad receipt: %#v", receipt)
	}
}

func TestDevTaskAdapterQueueFailureReturnsFailedReceipt(t *testing.T) {
	queue := &fakeTaskQueue{err: errors.New("queue unavailable")}
	adapter := NewDevTaskAdapter(queue)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "dev.run_cli_task", Target: "codex", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"prompt": "review this repo", "workdir": "/tmp/project"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if queue.calls != 1 {
		t.Fatalf("queue called %d times", queue.calls)
	}
	if receipt.Status != "failed" || receipt.Summary != "queue unavailable" || receipt.Error != "queue unavailable" {
		t.Fatalf("bad receipt: %#v", receipt)
	}
}

func TestDevTaskAdapterDefaultsEmptyTargetToCodex(t *testing.T) {
	queue := &fakeTaskQueue{taskID: "manual-1"}
	adapter := NewDevTaskAdapter(queue)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "dev.run_cli_task", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"prompt": "review this repo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if queue.queued.executor != "codex" {
		t.Fatalf("expected codex executor, got %#v", queue.queued)
	}
	if receipt.Target != "codex" || receipt.Summary != "已派发给 codex：manual-1" {
		t.Fatalf("bad receipt: %#v", receipt)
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

func TestFrontmostContextFailureReturnsCommandError(t *testing.T) {
	runner := &fakeRunner{output: "permission denied detail", err: errors.New("exit status 1")}
	adapter := NewCommandAdapter(runner)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.read_frontmost_context", DeviceID: "local-mac", Risk: RiskMedium,
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if receipt.Status != "failed" || receipt.Summary != "读取前台应用失败" {
		t.Fatalf("bad receipt: %#v", receipt)
	}
	if !strings.Contains(receipt.Error, "exit status 1") || !strings.Contains(receipt.Error, "permission denied detail") {
		t.Fatalf("expected command error and output, got %q", receipt.Error)
	}
}
