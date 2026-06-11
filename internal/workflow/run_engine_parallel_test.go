package workflow

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// concurrencyProbeExecutor records the peak number of nodes executing at once so
// tests can assert that independent branches actually run in parallel.
type concurrencyProbeExecutor struct {
	active  int64
	maxSeen int64
	holdFor time.Duration
	outputs map[string]NodeOutput
	mu      sync.Mutex
}

func (p *concurrencyProbeExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	current := atomic.AddInt64(&p.active, 1)
	defer atomic.AddInt64(&p.active, -1)
	for {
		seen := atomic.LoadInt64(&p.maxSeen)
		if current <= seen || atomic.CompareAndSwapInt64(&p.maxSeen, seen, current) {
			break
		}
	}
	if p.holdFor > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(p.holdFor):
		}
	}
	p.mu.Lock()
	out := p.outputs[req.Node.ID]
	p.mu.Unlock()
	if out == nil {
		out = NodeOutput{"node": req.Node.ID}
	}
	return out, nil
}

func diamondWorkflow() Workflow {
	return Workflow{
		ID: "diamond", Name: "Diamond", Status: StatusDraft, Source: SourceManual,
		Nodes: []Node{
			{ID: "start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady},
			{ID: "a", Type: NodeDataSet, Title: "A", Status: NodeStatusReady},
			{ID: "b", Type: NodeDataSet, Title: "B", Status: NodeStatusReady},
			{ID: "join", Type: NodeDataSet, Title: "Join", Status: NodeStatusReady},
		},
		Edges: []Edge{
			{ID: "e-sa", SourceNodeID: "start", TargetNodeID: "a"},
			{ID: "e-sb", SourceNodeID: "start", TargetNodeID: "b"},
			{ID: "e-aj", SourceNodeID: "a", TargetNodeID: "join"},
			{ID: "e-bj", SourceNodeID: "b", TargetNodeID: "join"},
		},
	}
}

func TestRunEngineParallelRunsIndependentBranchesConcurrently(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{Workflow: diamondWorkflow(), Trigger: RunTriggerManual})

	probe := &concurrencyProbeExecutor{holdFor: 80 * time.Millisecond}
	engine := NewRunEngineWithOptions(store, ExecutorRegistry{
		NodeTriggerManual: NewTriggerExecutor(),
		NodeDataSet:       probe,
	}, RunEngineOptions{MaxParallel: 4})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok || snapshot.Status != RunStatusSucceeded {
		t.Fatalf("run status = %q ok=%v, want succeeded", snapshot.Status, ok)
	}
	if got := atomic.LoadInt64(&probe.maxSeen); got < 2 {
		t.Fatalf("peak concurrency = %d, want >= 2 (branches A and B should overlap)", got)
	}
	for _, id := range []string{"start", "a", "b", "join"} {
		node := runNodeByIDForTest(t, snapshot, id)
		if node.Status != RunNodeStatusSucceeded {
			t.Fatalf("node %q status = %q, want succeeded", id, node.Status)
		}
	}
}

func TestRunEngineParallelMatchesSequentialForConditionBranches(t *testing.T) {
	build := func() Workflow {
		return Workflow{
			ID: "cond", Name: "Cond", Status: StatusDraft, Source: SourceManual,
			Nodes: []Node{
				{ID: "start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady},
				{ID: "if", Type: NodeConditionIf, Title: "If", Status: NodeStatusReady, Config: map[string]any{"expression": "exists(nodes.start.output.run_id)"}},
				{ID: "yes", Type: NodeDataSet, Title: "Yes", Status: NodeStatusReady, Config: map[string]any{"assignments": map[string]any{"branch": "yes"}}},
				{ID: "no", Type: NodeDataSet, Title: "No", Status: NodeStatusReady, Config: map[string]any{"assignments": map[string]any{"branch": "no"}}},
			},
			Edges: []Edge{
				{ID: "e-si", SourceNodeID: "start", TargetNodeID: "if"},
				{ID: "e-iy", SourceNodeID: "if", TargetNodeID: "yes", Label: "true"},
				{ID: "e-in", SourceNodeID: "if", TargetNodeID: "no", Label: "false"},
			},
		}
	}

	run := func(maxParallel int) Run {
		store := NewRunStore()
		r := store.CreateRun(CreateRunRequest{Workflow: build(), Trigger: RunTriggerManual})
		engine := NewRunEngineWithOptions(store, ExecutorRegistry{
			NodeTriggerManual: NewTriggerExecutor(),
			NodeConditionIf:   NewConditionExecutor(),
			NodeDataSet:       NewDataSetExecutor(),
		}, RunEngineOptions{MaxParallel: maxParallel})
		if err := engine.Run(context.Background(), r.ID); err != nil {
			t.Fatalf("Run(maxParallel=%d) error = %v", maxParallel, err)
		}
		snapshot, _ := store.GetRun(r.ID)
		return snapshot
	}

	seq := run(1)
	par := run(4)
	for _, id := range []string{"yes", "no"} {
		seqNode := runNodeByIDForTest(t, seq, id)
		parNode := runNodeByIDForTest(t, par, id)
		if seqNode.Status != parNode.Status {
			t.Fatalf("node %q status seq=%q par=%q", id, seqNode.Status, parNode.Status)
		}
	}
	// "true" branch taken: yes runs, no is skipped — in both modes.
	if runNodeByIDForTest(t, par, "yes").Status != RunNodeStatusSucceeded {
		t.Fatalf("parallel yes status = %q, want succeeded", runNodeByIDForTest(t, par, "yes").Status)
	}
	if runNodeByIDForTest(t, par, "no").Status != RunNodeStatusSkipped {
		t.Fatalf("parallel no status = %q, want skipped", runNodeByIDForTest(t, par, "no").Status)
	}
}

// failingExecutor fails a specific node and succeeds otherwise.
type failingExecutor struct{ failNodeID string }

func (f failingExecutor) Execute(ctx context.Context, req NodeExecuteRequest, _ NodeEventSink) (NodeOutput, error) {
	if req.Node.ID == f.failNodeID {
		return nil, fmt.Errorf("boom")
	}
	return NodeOutput{"ok": true}, nil
}

func TestRunEngineParallelFailsRunOnNodeError(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{Workflow: diamondWorkflow(), Trigger: RunTriggerManual})

	engine := NewRunEngineWithOptions(store, ExecutorRegistry{
		NodeTriggerManual: NewTriggerExecutor(),
		NodeDataSet:       failingExecutor{failNodeID: "a"},
	}, RunEngineOptions{MaxParallel: 4})

	if err := engine.Run(context.Background(), run.ID); err == nil {
		t.Fatal("expected run to fail when node a errors")
	}
	snapshot, _ := store.GetRun(run.ID)
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want failed", snapshot.Status)
	}
	if runNodeByIDForTest(t, snapshot, "a").Status != RunNodeStatusFailed {
		t.Fatalf("node a status = %q, want failed", runNodeByIDForTest(t, snapshot, "a").Status)
	}
	// Join depends on the failed node, so it must not have succeeded.
	if runNodeByIDForTest(t, snapshot, "join").Status == RunNodeStatusSucceeded {
		t.Fatal("join should not succeed when an upstream branch failed")
	}
}
