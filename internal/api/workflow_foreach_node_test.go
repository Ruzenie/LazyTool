package api

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func newWorkflowForEachTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &Server{store: store, workflowRun: workflowRunState{runs: workflow.NewRunStore()}, disableWorkflowRunAsync: true}
}

func createForEachChildWorkflow(t *testing.T, server *Server, id string) {
	t.Helper()
	_, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID: id, Name: "Child", Status: workflow.StatusDraft, Source: workflow.SourceManual,
		Nodes: []workflow.Node{
			{ID: "child-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "child-set", Type: workflow.NodeDataSet, Title: "Set", Status: workflow.NodeStatusReady, Config: map[string]any{
				"assignments": map[string]any{"echo": "{{input.item}}-{{input.index}}"},
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-set", SourceNodeID: "child-start", TargetNodeID: "child-set"}},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow %q: %v", id, err)
	}
}

func TestForEachNodeRunsSubgraphPerItem(t *testing.T) {
	server := newWorkflowForEachTestServer(t)
	createForEachChildWorkflow(t, server, "foreach-child")

	out, err := server.executeWorkflowForEachNode(context.Background(), workflow.NodeExecuteRequest{
		RunID:   "parent-run",
		Node:    workflow.Node{ID: "loop", Type: workflow.NodeForEach},
		Context: map[string]any{"workflow": map[string]any{"id": "parent-workflow"}},
		Input:   map[string]any{"items": []any{"a", "b", "c"}, "workflow_id": "foreach-child"},
	}, nil)
	if err != nil {
		t.Fatalf("executeWorkflowForEachNode: %v", err)
	}
	if out["count"] != 3 || out["succeeded"] != 3 || out["failed"] != 0 {
		t.Fatalf("unexpected counts: %#v", out)
	}
	results, ok := out["results"].([]map[string]any)
	if !ok || len(results) != 3 {
		t.Fatalf("expected 3 results, got %#v", out["results"])
	}
	// Each child should have bound input.item/input.index into its data.set echo.
	wantEcho := []string{"a-0", "b-1", "c-2"}
	for i, result := range results {
		nodes, ok := result["nodes"].(map[string]any)
		if !ok {
			t.Fatalf("result %d missing nodes: %#v", i, result)
		}
		childSet, ok := nodes["child-set"].(map[string]any)
		if !ok {
			t.Fatalf("result %d missing child-set: %#v", i, nodes)
		}
		output, ok := childSet["output"].(map[string]any)
		if !ok || output["echo"] != wantEcho[i] {
			t.Fatalf("result %d echo = %#v, want %q", i, childSet["output"], wantEcho[i])
		}
	}
}

func TestForEachNodeParallelRunsAllItems(t *testing.T) {
	server := newWorkflowForEachTestServer(t)
	createForEachChildWorkflow(t, server, "foreach-child-parallel")

	out, err := server.executeWorkflowForEachNode(context.Background(), workflow.NodeExecuteRequest{
		RunID:   "parent-run",
		Node:    workflow.Node{ID: "loop", Type: workflow.NodeForEach},
		Context: map[string]any{"workflow": map[string]any{"id": "parent-workflow"}},
		Input: map[string]any{
			"items":        []any{"a", "b", "c", "d", "e"},
			"workflow_id":  "foreach-child-parallel",
			"parallel":     true,
			"max_parallel": 3,
		},
	}, nil)
	if err != nil {
		t.Fatalf("executeWorkflowForEachNode parallel: %v", err)
	}
	if out["count"] != 5 || out["succeeded"] != 5 {
		t.Fatalf("unexpected parallel counts: %#v", out)
	}
	results, ok := out["results"].([]map[string]any)
	if !ok || len(results) != 5 {
		t.Fatalf("expected 5 ordered results, got %#v", out["results"])
	}
	// Results must stay in item order even though execution was concurrent.
	for i, result := range results {
		if result["index"] != i {
			t.Fatalf("result %d out of order: %#v", i, result)
		}
	}
}

func TestForEachNodeWithoutWorkflowIDFallsBackToNormalization(t *testing.T) {
	server := newWorkflowForEachTestServer(t)
	out, err := server.executeWorkflowForEachNode(context.Background(), workflow.NodeExecuteRequest{
		RunID: "parent-run",
		Node:  workflow.Node{ID: "loop", Type: workflow.NodeForEach},
		Input: map[string]any{"items": "a,b,c"},
	}, nil)
	if err != nil {
		t.Fatalf("executeWorkflowForEachNode fallback: %v", err)
	}
	if out["count"] != 3 {
		t.Fatalf("count = %#v, want 3", out["count"])
	}
	if _, ok := out["indexed_items"]; !ok {
		t.Fatalf("expected indexed_items in fallback output: %#v", out)
	}
	if _, ok := out["results"]; ok {
		t.Fatalf("fallback output should not contain subgraph results: %#v", out)
	}
}

func TestForEachNodeRejectsSelfCall(t *testing.T) {
	server := newWorkflowForEachTestServer(t)
	if _, err := server.executeWorkflowForEachNode(context.Background(), workflow.NodeExecuteRequest{
		RunID:   "parent-run",
		Node:    workflow.Node{ID: "loop", Type: workflow.NodeForEach},
		Context: map[string]any{"workflow": map[string]any{"id": "same-workflow"}},
		Input:   map[string]any{"items": []any{"a"}, "workflow_id": "same-workflow"},
	}, nil); err == nil {
		t.Fatal("expected self-call rejection")
	}
}
