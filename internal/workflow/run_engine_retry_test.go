package workflow

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
)

// flakyExecutor fails the first failBeforeSuccess attempts, then succeeds.
type flakyExecutor struct {
	failBeforeSuccess int32
	attempts          int32
}

func (f *flakyExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	n := atomic.AddInt32(&f.attempts, 1)
	if n <= f.failBeforeSuccess {
		return nil, fmt.Errorf("transient failure %d", n)
	}
	return NodeOutput{"ok": true, "attempts": int(n)}, nil
}

func newRetryRun(t *testing.T, retryMax int) (*RunStore, string) {
	t.Helper()
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-retry",
			Name:   "Retry",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{ID: "node-start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady},
				{
					ID:     "node-flaky",
					Type:   NodeOutputNotify,
					Title:  "Flaky",
					Status: NodeStatusReady,
					Config: map[string]any{"retry_max": fmt.Sprintf("%d", retryMax)},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-flaky", SourceNodeID: "node-start", TargetNodeID: "node-flaky"},
			},
		},
		Trigger: RunTriggerManual,
	})
	return store, run.ID
}

func TestRunEngineRetriesUntilSuccess(t *testing.T) {
	store, runID := newRetryRun(t, 3)
	flaky := &flakyExecutor{failBeforeSuccess: 2}
	engine := NewRunEngine(store, ExecutorRegistry{NodeOutputNotify: flaky})

	if err := engine.Run(context.Background(), runID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	snapshot, _ := store.GetRun(runID)
	if snapshot.Status != RunStatusSucceeded {
		t.Fatalf("run status = %q, want succeeded", snapshot.Status)
	}
	node := runNodeByIDForTest(t, snapshot, "node-flaky")
	if node.Status != RunNodeStatusSucceeded {
		t.Fatalf("flaky node status = %q, want succeeded", node.Status)
	}
	if atomic.LoadInt32(&flaky.attempts) != 3 {
		t.Fatalf("expected 3 attempts (2 fail + 1 success), got %d", flaky.attempts)
	}
}

func TestRunEngineRetryExhaustedFailsRun(t *testing.T) {
	store, runID := newRetryRun(t, 2)
	flaky := &flakyExecutor{failBeforeSuccess: 10}
	engine := NewRunEngine(store, ExecutorRegistry{NodeOutputNotify: flaky})

	if err := engine.Run(context.Background(), runID); err == nil {
		t.Fatal("expected run to fail after retries are exhausted")
	}
	snapshot, _ := store.GetRun(runID)
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want failed", snapshot.Status)
	}
	// retry_max=2 means 3 total attempts.
	if atomic.LoadInt32(&flaky.attempts) != 3 {
		t.Fatalf("expected 3 attempts, got %d", flaky.attempts)
	}
}
