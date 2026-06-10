package workflow

import (
	"context"
	"testing"
)

func TestForEachExecutorNormalizesJSONArray(t *testing.T) {
	out, err := NewForEachExecutor().Execute(context.Background(), NodeExecuteRequest{
		Node:  Node{ID: "foreach", Type: NodeForEach},
		Input: map[string]any{"items": `["a","b"]`},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["count"] != 2 {
		t.Fatalf("count = %v, want 2", out["count"])
	}
	items := out["items"].([]any)
	if items[0] != "a" || items[1] != "b" {
		t.Fatalf("items = %#v", items)
	}
}

func TestForEachExecutorNormalizesCommaSeparatedList(t *testing.T) {
	out, err := NewForEachExecutor().Execute(context.Background(), NodeExecuteRequest{
		Node:  Node{ID: "foreach", Type: NodeForEach},
		Input: map[string]any{"items": `a, b, c`},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["count"] != 3 {
		t.Fatalf("count = %v, want 3", out["count"])
	}
}

func TestForEachExecutorRequiresItems(t *testing.T) {
	if _, err := NewForEachExecutor().Execute(context.Background(), NodeExecuteRequest{
		Node:  Node{ID: "foreach", Type: NodeForEach},
		Input: map[string]any{},
	}, nil); err == nil {
		t.Fatal("expected error")
	}
}
