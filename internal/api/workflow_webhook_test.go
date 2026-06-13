package api

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func newWorkflowWebhookTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &Server{store: store, workflowRun: workflowRunState{runs: workflow.NewRunStore()}, disableWorkflowRunAsync: true}
}

func TestCreateWorkflowCronRunUsesCronTrigger(t *testing.T) {
	server := newWorkflowWebhookTestServer(t)
	wf, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID:     "cron-workflow",
		Name:   "Cron",
		Status: workflow.StatusDraft,
		Source: workflow.SourceManual,
		Nodes:  []workflow.Node{{ID: "start", Type: workflow.NodeTriggerManual, Title: "Cron", Status: workflow.NodeStatusReady}},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	run, ok, err := server.CreateWorkflowCronRun(context.Background(), wf.ID, map[string]any{"scheduled_at": "2026-06-10T09:00:00Z"})
	if err != nil || !ok {
		t.Fatalf("CreateWorkflowCronRun ok=%v err=%v", ok, err)
	}
	if run.Trigger != workflow.RunTriggerCron {
		t.Fatalf("trigger = %q, want cron", run.Trigger)
	}
	if run.Input["scheduled_at"] != "2026-06-10T09:00:00Z" {
		t.Fatalf("run input = %#v", run.Input)
	}
}

func TestCreateWorkflowWebhookRunCarriesInput(t *testing.T) {
	server := newWorkflowWebhookTestServer(t)
	wf, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID:     "webhook-workflow",
		Name:   "Webhook",
		Status: workflow.StatusDraft,
		Source: workflow.SourceManual,
		Nodes: []workflow.Node{
			{ID: "start", Type: workflow.NodeTriggerManual, Title: "Webhook", Status: workflow.NodeStatusReady},
			{ID: "set", Type: workflow.NodeDataSet, Title: "Set", Status: workflow.NodeStatusReady, Config: map[string]any{
				"assignments": map[string]any{"message": "{{input.message}}", "from_trigger": "{{nodes.start.output.input.message}}", "trigger": "{{nodes.start.output.trigger}}"},
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-set", SourceNodeID: "start", TargetNodeID: "set"}},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}

	run, ok, err := server.CreateWorkflowWebhookRun(context.Background(), wf.ID, map[string]any{"message": "hello"})
	if err != nil || !ok {
		t.Fatalf("CreateWorkflowWebhookRun ok=%v err=%v", ok, err)
	}
	if run.Trigger != workflow.RunTriggerWebhook {
		t.Fatalf("trigger = %q, want webhook", run.Trigger)
	}
	if run.Input["message"] != "hello" {
		t.Fatalf("run input = %#v", run.Input)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatalf("ExecuteWorkflowRun: %v", err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("GetWorkflowRun ok=%v err=%v", ok, err)
	}
	var setNode workflow.RunNode
	for _, node := range snapshot.Nodes {
		if node.NodeID == "set" {
			setNode = node
		}
	}
	if setNode.Output["message"] != "hello" || setNode.Output["from_trigger"] != "hello" || setNode.Output["trigger"] != string(workflow.RunTriggerWebhook) {
		t.Fatalf("unexpected set output: %#v", setNode.Output)
	}
}
