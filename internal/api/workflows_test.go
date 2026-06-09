package api

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/core"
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
