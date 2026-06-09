package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

type fakeWorkflowBackend struct {
	workflows []workflow.Workflow
	created   workflow.Workflow
	deletedID string
}

func (b *fakeWorkflowBackend) ListWorkflows(context.Context) ([]workflow.Workflow, error) {
	return append([]workflow.Workflow(nil), b.workflows...), nil
}

func (b *fakeWorkflowBackend) CreateWorkflow(_ context.Context, wf workflow.Workflow) (workflow.Workflow, error) {
	wf.ID = "workflow-created"
	b.created = wf
	return wf, nil
}

func (b *fakeWorkflowBackend) GetWorkflow(context.Context, string) (workflow.Workflow, bool, error) {
	if len(b.workflows) == 0 {
		return workflow.Workflow{}, false, nil
	}
	return b.workflows[0], true, nil
}

func (b *fakeWorkflowBackend) UpdateWorkflow(_ context.Context, id string, wf workflow.Workflow) (workflow.Workflow, bool, error) {
	wf.ID = id
	return wf, true, nil
}

func (b *fakeWorkflowBackend) DeleteWorkflow(_ context.Context, id string) (bool, error) {
	b.deletedID = id
	return true, nil
}

func (b *fakeWorkflowBackend) PreviewWorkflow(context.Context, string) (workflow.PreviewPlan, bool, error) {
	return workflow.PreviewPlan{Nodes: []workflow.PreviewNode{{NodeID: "node-1"}}}, true, nil
}

func TestListWorkflowsHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{workflows: []workflow.Workflow{{ID: "workflow-1", Name: "Workflow 1"}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/workflows", nil)

	ListWorkflowsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var workflows []workflow.Workflow
	if err := json.Unmarshal(rec.Body.Bytes(), &workflows); err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 || workflows[0].ID != "workflow-1" {
		t.Fatalf("workflows = %#v", workflows)
	}
}

func TestCreateWorkflowHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"name":"Workflow 1"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/workflows", body)

	CreateWorkflowHandler(backend)(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.created.Name != "Workflow 1" {
		t.Fatalf("created workflow = %#v", backend.created)
	}
	var wf workflow.Workflow
	if err := json.Unmarshal(rec.Body.Bytes(), &wf); err != nil {
		t.Fatal(err)
	}
	if wf.ID != "workflow-created" {
		t.Fatalf("response workflow = %#v", wf)
	}
}

func TestDeleteWorkflowHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/workflows/workflow-1", nil)
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("id", "workflow-1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeCtx))

	DeleteWorkflowHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.deletedID != "workflow-1" {
		t.Fatalf("deleted id = %q", backend.deletedID)
	}
}
