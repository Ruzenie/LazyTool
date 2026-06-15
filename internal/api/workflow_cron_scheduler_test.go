package api

import (
	"context"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func newWorkflowCronSchedulerTestServer(t *testing.T) *Server {
	t.Helper()
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return &Server{store: store, workflowRun: workflowRunState{runs: workflow.NewRunStore()}, disableWorkflowRunAsync: true}
}

func TestScanAndTriggerScheduledWorkflows(t *testing.T) {
	server := newWorkflowCronSchedulerTestServer(t)
	_, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		ID: "scheduled", Name: "Scheduled", Status: workflow.StatusDraft, Source: workflow.SourceManual,
		Nodes: []workflow.Node{{ID: "cron", Type: workflow.NodeTriggerManual, Title: "Cron", Status: workflow.NodeStatusReady, Config: map[string]any{"template_id": "trigger.cron", "cron": "15 9 * * *"}}},
	})
	if err != nil {
		t.Fatalf("CreateWorkflow: %v", err)
	}
	now := time.Date(2026, 6, 11, 9, 15, 0, 0, time.UTC)
	runs, err := server.ScanAndTriggerScheduledWorkflows(context.Background(), now)
	if err != nil {
		t.Fatalf("ScanAndTriggerScheduledWorkflows: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs len = %d, want 1", len(runs))
	}
	if runs[0].Trigger != workflow.RunTriggerCron {
		t.Fatalf("trigger = %q, want cron", runs[0].Trigger)
	}
	if runs[0].Input["cron"] != "15 9 * * *" {
		t.Fatalf("input = %#v", runs[0].Input)
	}
	// Same minute should not re-trigger.
	runs, err = server.ScanAndTriggerScheduledWorkflows(context.Background(), now.Add(30*time.Second))
	if err != nil {
		t.Fatalf("second scan: %v", err)
	}
	if len(runs) != 0 {
		t.Fatalf("second scan runs len = %d, want 0", len(runs))
	}
}
