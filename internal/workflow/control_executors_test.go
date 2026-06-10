package workflow

import (
	"context"
	"testing"
)

func switchContext(status string, output map[string]any) map[string]any {
	return map[string]any{
		"nodes": map[string]any{
			"upstream": map[string]any{
				"status": status,
				"output": output,
			},
		},
	}
}

func TestSwitchExecutorSelectsFirstMatchingCase(t *testing.T) {
	exec := NewSwitchExecutor()
	out, err := exec.Execute(context.Background(), NodeExecuteRequest{
		Node: Node{ID: "switch", Type: NodeSwitch},
		Context: switchContext("succeeded", map[string]any{
			"status": "succeeded",
		}),
		Input: map[string]any{
			"cases": map[string]any{
				"approved": `nodes.upstream.output.status == "succeeded"`,
				"rejected": `nodes.upstream.output.status == "failed"`,
			},
		},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["selected_case"] != "approved" {
		t.Fatalf("expected selected_case=approved, got %v", out["selected_case"])
	}
	if out["matched"] != true {
		t.Fatalf("expected matched=true, got %v", out["matched"])
	}
}

func TestSwitchExecutorFallsBackToDefault(t *testing.T) {
	exec := NewSwitchExecutor()
	out, err := exec.Execute(context.Background(), NodeExecuteRequest{
		Node:    Node{ID: "switch", Type: NodeSwitch},
		Context: switchContext("running", map[string]any{"status": "running"}),
		Input: map[string]any{
			"cases": map[string]any{
				"approved": `nodes.upstream.output.status == "succeeded"`,
			},
		},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["selected_case"] != switchDefaultCase {
		t.Fatalf("expected default case, got %v", out["selected_case"])
	}
	if out["matched"] != false {
		t.Fatalf("expected matched=false, got %v", out["matched"])
	}
}

func TestSwitchEdgeSelected(t *testing.T) {
	if !switchEdgeSelected("approved", "approved") {
		t.Fatal("exact label should be selected")
	}
	if switchEdgeSelected("rejected", "approved") {
		t.Fatal("non-matching label should not be selected")
	}
	if !switchEdgeSelected("", switchDefaultCase) {
		t.Fatal("empty label should be the default branch")
	}
	if !switchEdgeSelected("else", switchDefaultCase) {
		t.Fatal("else label should be the default branch")
	}
}

func TestDataSetExecutorExposesAssignments(t *testing.T) {
	exec := NewDataSetExecutor()
	out, err := exec.Execute(context.Background(), NodeExecuteRequest{
		Node: Node{ID: "set", Type: NodeDataSet},
		Input: map[string]any{
			"assignments": map[string]any{
				"greeting": "hello",
				"count":    "3",
				"":         "ignored",
			},
		},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["greeting"] != "hello" {
		t.Fatalf("expected greeting=hello, got %v", out["greeting"])
	}
	if out["count"] != "3" {
		t.Fatalf("expected count=3, got %v", out["count"])
	}
	if _, ok := out[""]; ok {
		t.Fatal("blank assignment key should be skipped")
	}
}

func TestDelayExecutorZeroSecondsReturnsImmediately(t *testing.T) {
	exec := NewDelayExecutor()
	out, err := exec.Execute(context.Background(), NodeExecuteRequest{
		Node:  Node{ID: "delay", Type: NodeDelay},
		Input: map[string]any{"seconds": "0"},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["waited_seconds"] != 0 {
		t.Fatalf("expected waited_seconds=0, got %v", out["waited_seconds"])
	}
}

func TestDelayExecutorRespectsCancellation(t *testing.T) {
	exec := NewDelayExecutor()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := exec.Execute(ctx, NodeExecuteRequest{
		Node:  Node{ID: "delay", Type: NodeDelay},
		Input: map[string]any{"seconds": "5"},
	}, nil); err == nil {
		t.Fatal("expected error for cancelled context")
	}
}
