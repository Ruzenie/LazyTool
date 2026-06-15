package api

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/results"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func TestWorkflowCRUDAndPreview(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store}

	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Open Browser",
		Nodes: []workflow.Node{{
			ID:    "node-open",
			Type:  workflow.NodeAutomationAction,
			Title: "Open URL",
			Config: map[string]any{
				"capability": "browser.open_url",
				"url":        "https://example.com",
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" {
		t.Fatal("expected generated workflow id")
	}
	if created.Status != workflow.StatusDraft || created.Source != workflow.SourceManual {
		t.Fatalf("expected normalized defaults, got status=%q source=%q", created.Status, created.Source)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatalf("expected timestamps, got created=%s updated=%s", created.CreatedAt, created.UpdatedAt)
	}
	if created.Nodes[0].Status != workflow.NodeStatusReady {
		t.Fatalf("expected normalized node status, got %q", created.Nodes[0].Status)
	}

	listed, err := server.ListWorkflows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0].ID != created.ID {
		t.Fatalf("unexpected workflow list: %#v", listed)
	}

	got, ok, err := server.GetWorkflow(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got.Name != "Open Browser" {
		t.Fatalf("unexpected workflow get ok=%v wf=%#v", ok, got)
	}

	updated, ok, err := server.UpdateWorkflow(context.Background(), created.ID, workflow.Workflow{
		Name:   "Updated Browser",
		Status: workflow.StatusEnabled,
		Source: workflow.SourceManual,
		Nodes:  created.Nodes,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected update to find workflow")
	}
	if updated.ID != created.ID || updated.Name != "Updated Browser" || updated.Status != workflow.StatusEnabled {
		t.Fatalf("unexpected updated workflow: %#v", updated)
	}
	if !updated.CreatedAt.Equal(created.CreatedAt) {
		t.Fatalf("expected created_at preserved, got %s want %s", updated.CreatedAt, created.CreatedAt)
	}

	preview, ok, err := server.PreviewWorkflow(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected preview to find workflow")
	}
	if len(preview.Nodes) != 1 || preview.Nodes[0].Action.Type != "automation_request" {
		t.Fatalf("unexpected preview: %#v", preview)
	}

	deleted, err := server.DeleteWorkflow(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("expected workflow deleted")
	}
	_, ok, err = server.GetWorkflow(context.Background(), created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected deleted workflow to be missing")
	}
}

func TestCreateWorkflowRejectsInvalidWorkflow(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store}

	_, err = server.CreateWorkflow(context.Background(), workflow.Workflow{Name: "missing node id", Nodes: []workflow.Node{{Type: workflow.NodeTriggerManual, Title: "Manual"}}})
	if err == nil {
		t.Fatal("expected validation error")
	}
}

func TestWorkflowRunCreateAndSnapshot(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Run me",
		Nodes: []workflow.Node{{
			ID:     "node-start",
			Type:   workflow.NodeTriggerManual,
			Title:  "Start",
			Status: workflow.NodeStatusReady,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run=%#v ok=%v err=%v", run, ok, err)
	}
	if run.WorkflowID != created.ID || run.Status != workflow.RunStatusQueued {
		t.Fatalf("run = %#v", run)
	}
	if len(run.Events) != 1 || run.Events[0].Type != workflow.RunEventRunQueued {
		t.Fatalf("run events = %#v", run.Events)
	}

	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.ID != run.ID || len(snapshot.Nodes) != 1 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}

func TestWorkflowRunSurvivesServerRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "workflow-runs.db")
	store1, err := core.NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	server1 := &Server{store: store1, disableWorkflowRunAsync: true}
	created, err := server1.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Persistent run",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"},
			{ID: "node-notify", Type: workflow.NodeOutputNotify, Title: "Notify", Config: map[string]any{"message": "done"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-notify", SourceNodeID: "node-start", TargetNodeID: "node-notify"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server1.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server1.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	if err := store1.Close(); err != nil {
		t.Fatal(err)
	}

	store2, err := core.NewStore(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store2.Close()
	server2 := &Server{store: store2, disableWorkflowRunAsync: true}

	snapshot, ok, err := server2.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusSucceeded)
	}
	notifyNode := workflowRunNodeForTest(t, snapshot, "node-notify")
	if notifyNode.Output["delivered"] != true {
		t.Fatalf("notify output = %#v", notifyNode.Output)
	}
}

func TestWorkflowRunCapturesDeclaredOutputToResultStore(t *testing.T) {
	dataDir := t.TempDir()
	store, err := core.NewStore(filepath.Join(dataDir, "workflow-runs.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	resultStore, err := results.NewStore(filepath.Join(dataDir, "results.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer resultStore.Close()
	server := &Server{store: store, resultsStore: resultStore, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Capture output",
		Nodes: []workflow.Node{{
			ID:     "node-data",
			Type:   workflow.NodeDataSet,
			Title:  "Data",
			Status: workflow.NodeStatusReady,
			Config: map[string]any{"assignments": map[string]any{
				"summary": "Reusable workflow summary",
			}},
			OutputPorts: []workflow.Port{{ID: "summary", Name: "Summary", Type: workflow.IOTypeReport}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}

	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-data")
	if len(node.OutputRefs) != 1 || node.OutputRefs[0].Status != workflow.OutputCaptureStored || node.OutputRefs[0].ResultID == "" {
		t.Fatalf("output refs = %#v", node.OutputRefs)
	}
	record, err := resultStore.Get(context.Background(), node.OutputRefs[0].ResultID)
	if err != nil {
		t.Fatal(err)
	}
	if record.Content != "Reusable workflow summary" || record.RunID != run.ID || record.NodeID != "node-data" {
		t.Fatalf("record = %#v", record)
	}
}

func TestWorkflowRunCapturesAssetListOutputRef(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Capture asset list output",
		Nodes: []workflow.Node{{
			ID:     "node-data",
			Type:   workflow.NodeDataSet,
			Title:  "Data",
			Status: workflow.NodeStatusReady,
			Config: map[string]any{"assignments": map[string]any{
				"assets": map[string]any{"asset_ids": []any{"asset-1", "asset-2"}},
			}},
			OutputPorts: []workflow.Port{{ID: "assets", Name: "Assets", Type: workflow.IOTypeAssetList}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}

	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-data")
	if len(node.OutputRefs) != 1 || node.OutputRefs[0].Status != workflow.OutputCaptureStored || node.OutputRefs[0].AssetID != "asset-1,asset-2" {
		t.Fatalf("output refs = %#v", node.OutputRefs)
	}
}

func TestWorkflowRunRecordUpdatedAtUsesLatestEvent(t *testing.T) {
	createdAt := time.Date(2026, 6, 10, 1, 0, 0, 0, time.UTC)
	eventAt := createdAt.Add(2 * time.Minute)
	record := workflowRunRecordFromRun(workflow.Run{
		ID:         "run-1",
		WorkflowID: "workflow-1",
		Status:     workflow.RunStatusRunning,
		CreatedAt:  createdAt,
		Events: []workflow.RunEvent{{
			RunID:     "run-1",
			Sequence:  1,
			Type:      workflow.RunEventNodeStarted,
			CreatedAt: eventAt,
		}},
	})

	if !record.UpdatedAt.Equal(eventAt) {
		t.Fatalf("updated_at = %s, want %s", record.UpdatedAt, eventAt)
	}
}

func TestWorkflowRunConcurrentFirstAccess(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Concurrent run",
		Nodes: []workflow.Node{{
			ID:    "node-start",
			Type:  workflow.NodeTriggerManual,
			Title: "Start",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	const runCount = 24
	type runResult struct {
		run workflow.Run
		ok  bool
		err error
	}
	results := make([]runResult, runCount)
	var wg sync.WaitGroup
	wg.Add(runCount)
	for i := range runCount {
		i := i
		go func() {
			defer wg.Done()
			run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
			results[i] = runResult{run: run, ok: ok, err: err}
		}()
	}
	wg.Wait()

	seen := map[string]bool{}
	for _, result := range results {
		if result.err != nil || !result.ok {
			t.Fatalf("result = %#v", result)
		}
		if result.run.ID == "" {
			t.Fatalf("run missing id: %#v", result.run)
		}
		if seen[result.run.ID] {
			t.Fatalf("duplicate run id %q", result.run.ID)
		}
		seen[result.run.ID] = true
		got, ok, err := server.GetWorkflowRun(context.Background(), result.run.ID)
		if err != nil || !ok {
			t.Fatalf("GetWorkflowRun(%q) ok=%v err=%v", result.run.ID, ok, err)
		}
		if got.ID != result.run.ID {
			t.Fatalf("got run = %#v want id %q", got, result.run.ID)
		}
	}
}

func TestWorkflowRunHumanConfirmWaitsAndResumes(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, bus: core.NewEventBus(), disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Confirm flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"},
			{ID: "node-confirm", Type: workflow.NodeHumanConfirm, Title: "Confirm", Config: map[string]any{"message": "Approve?"}},
			{ID: "node-notify", Type: workflow.NodeOutputNotify, Title: "Notify", Config: map[string]any{"message": "approved={{nodes.node-confirm.output.approved}}"}},
		},
		Edges: []workflow.Edge{
			{ID: "edge-start-confirm", SourceNodeID: "node-start", TargetNodeID: "node-confirm"},
			{ID: "edge-confirm-notify", SourceNodeID: "node-confirm", TargetNodeID: "node-notify"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}

	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusWaiting {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusWaiting)
	}
	confirmNode := workflowRunNodeForTest(t, snapshot, "node-confirm")
	if confirmNode.Status != workflow.RunNodeStatusWaiting {
		t.Fatalf("confirm node status = %q, want %q", confirmNode.Status, workflow.RunNodeStatusWaiting)
	}

	_, ok, err = server.ResumeWorkflowRunNode(context.Background(), run.ID, "node-confirm", workflow.ResumeNodeRequest{Approved: true, Comment: "ok"})
	if err != nil || !ok {
		t.Fatalf("resume ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err = server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusSucceeded)
	}
	notifyNode := workflowRunNodeForTest(t, snapshot, "node-notify")
	if notifyNode.Input["message"] != "approved=true" {
		t.Fatalf("notify input = %#v", notifyNode.Input)
	}
}

func TestResumeWorkflowRunNodeStartsContinuationWithStaleCancelEntry(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Stale resume flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"},
			{ID: "node-confirm", Type: workflow.NodeHumanConfirm, Title: "Confirm", Config: map[string]any{"message": "Approve?"}},
			{ID: "node-notify", Type: workflow.NodeOutputNotify, Title: "Notify", Config: map[string]any{"message": "approved={{nodes.node-confirm.output.approved}}"}},
		},
		Edges: []workflow.Edge{
			{ID: "edge-start-confirm", SourceNodeID: "node-start", TargetNodeID: "node-confirm"},
			{ID: "edge-confirm-notify", SourceNodeID: "node-confirm", TargetNodeID: "node-notify"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	server.disableWorkflowRunAsync = false
	server.workflowRun.cancelsMu.Lock()
	server.workflowRun.cancels = map[string]workflowRunCancelEntry{
		run.ID: {cancel: func() {}, token: 1, done: true},
	}
	server.workflowRun.cancelsMu.Unlock()

	if _, ok, err := server.ResumeWorkflowRunNode(context.Background(), run.ID, "node-confirm", workflow.ResumeNodeRequest{Approved: true}); err != nil || !ok {
		t.Fatalf("resume ok=%v err=%v", ok, err)
	}
	deadline := time.After(time.Second)
	for {
		snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
		if err != nil || !ok {
			t.Fatalf("snapshot ok=%v err=%v", ok, err)
		}
		if snapshot.Status == workflow.RunStatusSucceeded {
			notifyNode := workflowRunNodeForTest(t, snapshot, "node-notify")
			if notifyNode.Input["message"] != "approved=true" {
				t.Fatalf("notify input = %#v", notifyNode.Input)
			}
			return
		}
		if snapshot.Status != workflow.RunStatusQueued && snapshot.Status != workflow.RunStatusRunning {
			t.Fatalf("run status = %q, want queued/running/succeeded", snapshot.Status)
		}
		select {
		case <-deadline:
			t.Fatalf("run did not continue before timeout")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestCancelWorkflowRunMarksRunCancelled(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name:  "Cancelable flow",
		Nodes: []workflow.Node{{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}

	cancelled, err := server.CancelWorkflowRun(context.Background(), run.ID)
	if err != nil || !cancelled {
		t.Fatalf("cancelled=%v err=%v", cancelled, err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusCancelled {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusCancelled)
	}
}

func TestCancelWorkflowRunDoesNotOverwriteSucceededRun(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name:  "Already done",
		Nodes: []workflow.Node{{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}

	cancelled, err := server.CancelWorkflowRun(context.Background(), run.ID)
	if err == nil || !cancelled {
		t.Fatalf("cancelled=%v err=%v, want conflict error", cancelled, err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusSucceeded)
	}
}

func TestResumeWorkflowRunNodeRejectsCancelledWaitingRun(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Cancelled confirm flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"},
			{ID: "node-confirm", Type: workflow.NodeHumanConfirm, Title: "Confirm", Config: map[string]any{"message": "Approve?"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-confirm", SourceNodeID: "node-start", TargetNodeID: "node-confirm"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	cancelled, err := server.CancelWorkflowRun(context.Background(), run.ID)
	if err != nil || !cancelled {
		t.Fatalf("cancelled=%v err=%v", cancelled, err)
	}

	_, ok, err = server.ResumeWorkflowRunNode(context.Background(), run.ID, "node-confirm", workflow.ResumeNodeRequest{Approved: true})
	if err == nil || !ok {
		t.Fatalf("resume ok=%v err=%v, want conflict error", ok, err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusCancelled {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusCancelled)
	}
}

func TestRetryWorkflowRunNodeClearsDownstream(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Retry flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"},
			{ID: "node-a", Type: workflow.NodeOutputNotify, Title: "Notify A", Config: map[string]any{"message": "a"}},
			{ID: "node-b", Type: workflow.NodeOutputNotify, Title: "Notify B", Config: map[string]any{"message": "b"}},
		},
		Edges: []workflow.Edge{
			{ID: "edge-start-a", SourceNodeID: "node-start", TargetNodeID: "node-a"},
			{ID: "edge-a-b", SourceNodeID: "node-a", TargetNodeID: "node-b"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusSucceeded)
	}

	snapshot, ok, err = server.RetryWorkflowRunNode(context.Background(), run.ID, "node-a")
	if err != nil || !ok {
		t.Fatalf("retry ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusQueued {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusQueued)
	}
	nodeA := workflowRunNodeForTest(t, snapshot, "node-a")
	nodeB := workflowRunNodeForTest(t, snapshot, "node-b")
	if nodeA.Status != workflow.RunNodeStatusPending || nodeB.Status != workflow.RunNodeStatusPending {
		t.Fatalf("node statuses: a=%q b=%q", nodeA.Status, nodeB.Status)
	}
}

func TestRetryWorkflowRunNodeRejectsRunningAndCancelledRuns(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{store: store, disableWorkflowRunAsync: true}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Retry gate flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start"},
			{ID: "node-a", Type: workflow.NodeOutputNotify, Title: "Notify A", Config: map[string]any{"message": "a"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-a", SourceNodeID: "node-start", TargetNodeID: "node-a"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	runningRun, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("running run ok=%v err=%v", ok, err)
	}
	server.workflowRunStore().UpdateRun(runningRun.ID, func(run *workflow.Run) {
		run.Status = workflow.RunStatusRunning
	})
	if _, ok, err := server.RetryWorkflowRunNode(context.Background(), runningRun.ID, "node-a"); err == nil || !ok {
		t.Fatalf("retry running ok=%v err=%v, want conflict error", ok, err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), runningRun.ID)
	if err != nil || !ok {
		t.Fatalf("running snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusRunning {
		t.Fatalf("running run status = %q", snapshot.Status)
	}

	cancelledRun, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("cancelled run ok=%v err=%v", ok, err)
	}
	server.workflowRunStore().UpdateRun(cancelledRun.ID, func(run *workflow.Run) {
		run.Status = workflow.RunStatusCancelled
	})
	if _, ok, err := server.RetryWorkflowRunNode(context.Background(), cancelledRun.ID, "node-a"); err == nil || !ok {
		t.Fatalf("retry cancelled ok=%v err=%v, want conflict error", ok, err)
	}
	snapshot, ok, err = server.GetWorkflowRun(context.Background(), cancelledRun.ID)
	if err != nil || !ok {
		t.Fatalf("cancelled snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusCancelled {
		t.Fatalf("cancelled run status = %q", snapshot.Status)
	}
}
