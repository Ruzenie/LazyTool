package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

type fakeWorkflowBackend struct {
	workflows []workflow.Workflow
	created   workflow.Workflow
	deletedID string

	createRun            workflow.Run
	createRunOK          bool
	createdRunWorkflowID string
	run                  workflow.Run
	runOK                bool
	runs                 []workflow.Run
	listRunsWorkflowID   string
	workflowRunEvents    []workflow.RunEvent
	cancelRunID          string
	cancelOK             bool
	cancelErr            error
	resumeRun            workflow.Run
	resumeOK             bool
	resumeRunID          string
	resumeNodeID         string
	resumeRequest        workflow.ResumeNodeRequest
	retryRun             workflow.Run
	retryOK              bool
	retryRunID           string
	retryNodeID          string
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

func (b *fakeWorkflowBackend) CreateWorkflowRun(_ context.Context, workflowID string) (workflow.Run, bool, error) {
	b.createdRunWorkflowID = workflowID
	return b.createRun, b.createRunOK, nil
}

func (b *fakeWorkflowBackend) CreateWorkflowWebhookRun(_ context.Context, workflowID string, _ map[string]any) (workflow.Run, bool, error) {
	b.createdRunWorkflowID = workflowID
	return b.createRun, b.createRunOK, nil
}

func (b *fakeWorkflowBackend) CreateWorkflowCronRun(_ context.Context, workflowID string, _ map[string]any) (workflow.Run, bool, error) {
	b.createdRunWorkflowID = workflowID
	return b.createRun, b.createRunOK, nil
}

func (b *fakeWorkflowBackend) GetWorkflowRun(context.Context, string) (workflow.Run, bool, error) {
	return b.run, b.runOK, nil
}

func (b *fakeWorkflowBackend) ListWorkflowRuns(_ context.Context, workflowID string) ([]workflow.Run, error) {
	b.listRunsWorkflowID = workflowID
	return append([]workflow.Run(nil), b.runs...), nil
}

func (b *fakeWorkflowBackend) WorkflowRunEvents(context.Context, string, uint64) ([]workflow.RunEvent, bool, error) {
	return append([]workflow.RunEvent(nil), b.workflowRunEvents...), true, nil
}

func (b *fakeWorkflowBackend) CancelWorkflowRun(_ context.Context, runID string) (bool, error) {
	b.cancelRunID = runID
	return b.cancelOK, b.cancelErr
}

func (b *fakeWorkflowBackend) ResumeWorkflowRunNode(_ context.Context, runID, nodeID string, req workflow.ResumeNodeRequest) (workflow.Run, bool, error) {
	b.resumeRunID = runID
	b.resumeNodeID = nodeID
	b.resumeRequest = req
	return b.resumeRun, b.resumeOK, nil
}

func (b *fakeWorkflowBackend) RetryWorkflowRunNode(_ context.Context, runID, nodeID string) (workflow.Run, bool, error) {
	b.retryRunID = runID
	b.retryNodeID = nodeID
	return b.retryRun, b.retryOK, nil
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

func TestCreateWorkflowRunHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{
		createRunOK: true,
		createRun: workflow.Run{
			ID:         "workflow-run-1",
			WorkflowID: "workflow-1",
			Status:     workflow.RunStatusQueued,
		},
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodPost, "/api/workflows/workflow-1/runs", map[string]string{"id": "workflow-1"})

	CreateWorkflowRunHandler(backend)(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.createdRunWorkflowID != "workflow-1" {
		t.Fatalf("workflow id = %q", backend.createdRunWorkflowID)
	}
	var run workflow.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	if run.ID != "workflow-run-1" || run.Status != workflow.RunStatusQueued {
		t.Fatalf("run = %#v", run)
	}
}

func TestGetWorkflowRunHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{
		runOK: true,
		run: workflow.Run{
			ID:         "workflow-run-1",
			WorkflowID: "workflow-1",
			Status:     workflow.RunStatusQueued,
		},
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodGet, "/api/workflow-runs/workflow-run-1", map[string]string{"runID": "workflow-run-1"})

	GetWorkflowRunHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var run workflow.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	if run.ID != "workflow-run-1" {
		t.Fatalf("run = %#v", run)
	}
}

func TestCancelWorkflowRunHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{
		cancelOK: true,
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodPost, "/api/workflow-runs/workflow-run-1/cancel", map[string]string{"runID": "workflow-run-1"})

	CancelWorkflowRunHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.cancelRunID != "workflow-run-1" {
		t.Fatalf("cancel run id = %q", backend.cancelRunID)
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["status"] != string(workflow.RunStatusCancelled) {
		t.Fatalf("payload = %#v", payload)
	}
}

func TestCancelWorkflowRunHandlerReturnsConflictForTerminalRun(t *testing.T) {
	backend := &fakeWorkflowBackend{
		cancelOK:  true,
		cancelErr: errors.New("workflow run cannot be cancelled in its current status"),
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodPost, "/api/workflow-runs/workflow-run-1/cancel", map[string]string{"runID": "workflow-run-1"})

	CancelWorkflowRunHandler(backend)(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.cancelRunID != "workflow-run-1" {
		t.Fatalf("cancel run id = %q", backend.cancelRunID)
	}
	if !strings.Contains(rec.Body.String(), "cannot be cancelled") {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestResumeWorkflowRunNodeHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{
		resumeOK: true,
		resumeRun: workflow.Run{
			ID:     "workflow-run-1",
			Status: workflow.RunStatusQueued,
		},
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParamsAndBody(http.MethodPost, "/api/workflow-runs/workflow-run-1/nodes/node-confirm/resume", map[string]string{
		"runID":  "workflow-run-1",
		"nodeID": "node-confirm",
	}, `{"approved":true,"comment":"ok"}`)

	ResumeWorkflowRunNodeHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.resumeRunID != "workflow-run-1" || backend.resumeNodeID != "node-confirm" {
		t.Fatalf("resume run=%q node=%q", backend.resumeRunID, backend.resumeNodeID)
	}
	if !backend.resumeRequest.Approved || backend.resumeRequest.Comment != "ok" {
		t.Fatalf("resume request = %#v", backend.resumeRequest)
	}
	var run workflow.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	if run.ID != "workflow-run-1" || run.Status != workflow.RunStatusQueued {
		t.Fatalf("run = %#v", run)
	}
}

func TestRetryWorkflowRunNodeHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{
		retryOK: true,
		retryRun: workflow.Run{
			ID:     "workflow-run-1",
			Status: workflow.RunStatusQueued,
		},
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodPost, "/api/workflow-runs/workflow-run-1/nodes/node-a/retry", map[string]string{
		"runID":  "workflow-run-1",
		"nodeID": "node-a",
	})

	RetryWorkflowRunNodeHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.retryRunID != "workflow-run-1" || backend.retryNodeID != "node-a" {
		t.Fatalf("retry run=%q node=%q", backend.retryRunID, backend.retryNodeID)
	}
	var run workflow.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	if run.ID != "workflow-run-1" || run.Status != workflow.RunStatusQueued {
		t.Fatalf("run = %#v", run)
	}
}

func TestWorkflowRunControlHandlersReturnNotFound(t *testing.T) {
	tests := []struct {
		name    string
		handler http.HandlerFunc
		request *http.Request
	}{
		{
			name:    "cancel",
			handler: CancelWorkflowRunHandler(&fakeWorkflowBackend{}),
			request: workflowRequestWithParams(http.MethodPost, "/api/workflow-runs/missing/cancel", map[string]string{"runID": "missing"}),
		},
		{
			name:    "resume",
			handler: ResumeWorkflowRunNodeHandler(&fakeWorkflowBackend{}),
			request: workflowRequestWithParamsAndBody(http.MethodPost, "/api/workflow-runs/missing/nodes/node-missing/resume", map[string]string{"runID": "missing", "nodeID": "node-missing"}, `{"approved":true}`),
		},
		{
			name:    "retry",
			handler: RetryWorkflowRunNodeHandler(&fakeWorkflowBackend{}),
			request: workflowRequestWithParams(http.MethodPost, "/api/workflow-runs/missing/nodes/node-missing/retry", map[string]string{"runID": "missing", "nodeID": "node-missing"}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tt.handler(rec, tt.request)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestListWorkflowRunsHandler(t *testing.T) {
	backend := &fakeWorkflowBackend{
		runs: []workflow.Run{{
			ID:         "workflow-run-1",
			WorkflowID: "workflow-1",
			Status:     workflow.RunStatusQueued,
		}},
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodGet, "/api/workflows/workflow-1/runs", map[string]string{"id": "workflow-1"})

	ListWorkflowRunsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.listRunsWorkflowID != "workflow-1" {
		t.Fatalf("workflow id = %q", backend.listRunsWorkflowID)
	}
	var runs []workflow.Run
	if err := json.Unmarshal(rec.Body.Bytes(), &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID != "workflow-run-1" {
		t.Fatalf("runs = %#v", runs)
	}
}

func TestStreamWorkflowRunEventsHandlerWritesNDJSON(t *testing.T) {
	backend := &fakeWorkflowBackend{
		workflowRunEvents: []workflow.RunEvent{{
			RunID:     "run-1",
			Sequence:  2,
			Type:      workflow.RunEventNodeStarted,
			NodeID:    "node-1",
			CreatedAt: time.Unix(1, 0).UTC(),
		}, {
			RunID:     "run-1",
			Sequence:  3,
			Type:      workflow.RunEventNodeSucceeded,
			NodeID:    "node-1",
			CreatedAt: time.Unix(2, 0).UTC(),
		}},
	}
	rec := httptest.NewRecorder()
	req := workflowRequestWithParams(http.MethodGet, "/api/workflow-runs/run-1/events?after=1", map[string]string{"runID": "run-1"})
	ctx, cancel := context.WithTimeout(req.Context(), 20*time.Millisecond)
	defer cancel()
	req = req.WithContext(ctx)

	StreamWorkflowRunEventsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/x-ndjson" {
		t.Fatalf("content-type = %q", contentType)
	}
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("line count = %d body prefix = %.200q", len(lines), rec.Body.String())
	}
	if !strings.Contains(lines[0], `"sequence":2`) {
		t.Fatalf("first line = %q", lines[0])
	}
	if !strings.Contains(lines[1], "node.succeeded") {
		t.Fatalf("second line = %q", lines[1])
	}
}

func workflowRequestWithParams(method, target string, params map[string]string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	routeCtx := chi.NewRouteContext()
	for key, value := range params {
		routeCtx.URLParams.Add(key, value)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeCtx))
}

func workflowRequestWithParamsAndBody(method, target string, params map[string]string, body string) *http.Request {
	req := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	routeCtx := chi.NewRouteContext()
	for key, value := range params {
		routeCtx.URLParams.Add(key, value)
	}
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeCtx))
}
