package executors

import (
	"context"
	"os/exec"
	"testing"
	"time"
)

func TestClaudeExecutor_Name(t *testing.T) {
	e := NewClaudeExecutor("")
	if e.Name() != "claude-code" {
		t.Fatalf("expected claude-code, got %s", e.Name())
	}
}

func TestClaudeExecutor_Execute(t *testing.T) {
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not installed")
	}

	e := NewClaudeExecutor("")
	task := Task{
		ID:      "claude-test-1",
		Prompt:  "respond with exactly: hello from claude",
		Timeout: 30 * time.Second,
	}

	result, err := e.Execute(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "success" {
		t.Fatalf("expected success, got %s: %s", result.Status, result.Output)
	}
	if result.Output == "" {
		t.Fatal("expected non-empty output")
	}
}
