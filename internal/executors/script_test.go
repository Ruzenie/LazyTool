package executors

import (
	"context"
	"testing"
	"time"
)

func TestScriptExecutor_RunsCommand(t *testing.T) {
	exec := NewScriptExecutor()
	task := Task{
		ID:      "t-001",
		Prompt:  "echo hello world",
		Timeout: 5 * time.Second,
	}

	result, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "success" {
		t.Fatalf("expected success, got %s: %s", result.Status, result.Output)
	}
	if result.Output != "hello world\n" {
		t.Fatalf("expected 'hello world\\n', got %q", result.Output)
	}
}

func TestScriptExecutor_Timeout(t *testing.T) {
	exec := NewScriptExecutor()
	task := Task{
		ID:      "t-002",
		Prompt:  "sleep 10",
		Timeout: 100 * time.Millisecond,
	}

	result, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "timeout" {
		t.Fatalf("expected timeout, got %s", result.Status)
	}
}

func TestScriptExecutor_InjectsEnv(t *testing.T) {
	exec := NewScriptExecutor()
	task := Task{
		ID:      "t-003",
		Prompt:  "echo $LAZY_DEVICE_ID",
		Context: map[string]any{"device_id": "mac-001"},
		Timeout: 5 * time.Second,
	}

	result, err := exec.Execute(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "mac-001\n" {
		t.Fatalf("expected mac-001, got %q", result.Output)
	}
}
