package api

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func newWorkflowCallTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &Server{store: store, workflowRun: workflowRunState{runs: workflow.NewRunStore()}, disableWorkflowRunAsync: true}
}

func TestExecuteWorkflowCallNodeRunsChildWorkflow(t *testing.T) {
	server := newWorkflowCallTestServer(t)
	child, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID:     "child-workflow",
		Name:   "Child",
		Status: workflow.StatusDraft,
		Source: workflow.SourceManual,
		Nodes: []workflow.Node{
			{ID: "child-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "child-set", Type: workflow.NodeDataSet, Title: "Set", Status: workflow.NodeStatusReady, Config: map[string]any{"assignments": map[string]any{"result": "ok"}}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-set", SourceNodeID: "child-start", TargetNodeID: "child-set"}},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}

	out, err := server.executeWorkflowCallNode(context.Background(), workflow.NodeExecuteRequest{
		RunID:   "parent-run",
		Node:    workflow.Node{ID: "call", Type: workflow.NodeWorkflowCall, Config: map[string]any{"workflow_id": child.ID}},
		Context: map[string]any{"workflow": map[string]any{"id": "parent-workflow"}},
		Input:   map[string]any{"workflow_id": child.ID},
	}, nil)
	if err != nil {
		t.Fatalf("executeWorkflowCallNode: %v", err)
	}
	if out["status"] != string(workflow.RunStatusSucceeded) || out["succeeded"] != true {
		t.Fatalf("unexpected child status output: %#v", out)
	}
	nodes, ok := out["nodes"].(map[string]any)
	if !ok {
		t.Fatalf("expected nodes output map, got %T", out["nodes"])
	}
	childSet, ok := nodes["child-set"].(map[string]any)
	if !ok {
		t.Fatalf("missing child-set output: %#v", nodes)
	}
	childOutput, ok := childSet["output"].(map[string]any)
	if !ok || childOutput["result"] != "ok" {
		t.Fatalf("unexpected child node output: %#v", childSet)
	}
}

func TestWorkflowCallNodeRejectsIndirectCycle(t *testing.T) {
	server := newWorkflowCallTestServer(t)
	_, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID: "workflow-a", Name: "A", Status: workflow.StatusDraft, Source: workflow.SourceManual,
		Nodes: []workflow.Node{
			{ID: "a-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "a-call-b", Type: workflow.NodeWorkflowCall, Title: "Call B", Status: workflow.NodeStatusReady, Config: map[string]any{"workflow_id": "workflow-b"}},
		},
		Edges: []workflow.Edge{{ID: "edge-a", SourceNodeID: "a-start", TargetNodeID: "a-call-b"}},
	})
	if err != nil {
		t.Fatalf("Create A: %v", err)
	}
	_, err = server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID: "workflow-b", Name: "B", Status: workflow.StatusDraft, Source: workflow.SourceManual,
		Nodes: []workflow.Node{
			{ID: "b-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "b-call-a", Type: workflow.NodeWorkflowCall, Title: "Call A", Status: workflow.NodeStatusReady, Config: map[string]any{"workflow_id": "workflow-a"}},
		},
		Edges: []workflow.Edge{{ID: "edge-b", SourceNodeID: "b-start", TargetNodeID: "b-call-a"}},
	})
	if err != nil {
		t.Fatalf("Create B: %v", err)
	}

	run, ok, err := server.CreateWorkflowRun(context.Background(), "workflow-a")
	if err != nil || !ok {
		t.Fatalf("CreateWorkflowRun ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err == nil {
		t.Fatal("expected indirect cycle to fail")
	}
}

func TestExecuteWorkflowCallNodeRejectsSelfCall(t *testing.T) {
	server := newWorkflowCallTestServer(t)
	if _, err := server.executeWorkflowCallNode(context.Background(), workflow.NodeExecuteRequest{
		RunID:   "parent-run",
		Node:    workflow.Node{ID: "call", Type: workflow.NodeWorkflowCall},
		Context: map[string]any{"workflow": map[string]any{"id": "same-workflow"}},
		Input:   map[string]any{"workflow_id": "same-workflow"},
	}, nil); err == nil {
		t.Fatal("expected self-call rejection")
	}
}

func TestExecuteWorkflowCallNodeRequiresWorkflowID(t *testing.T) {
	server := newWorkflowCallTestServer(t)
	if _, err := server.executeWorkflowCallNode(context.Background(), workflow.NodeExecuteRequest{
		RunID: "parent-run",
		Node:  workflow.Node{ID: "call", Type: workflow.NodeWorkflowCall},
		Input: map[string]any{},
	}, nil); err == nil {
		t.Fatal("expected workflow_id error")
	}
}
