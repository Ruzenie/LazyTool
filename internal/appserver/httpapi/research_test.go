package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
)

type fakeResearchBackend struct {
	createReq      researchrun.CreateRequest
	createResponse researchrun.CreateResponse
	createErr      error
	run            researchrun.Run
	runOK          bool
	waitEvents     []researchrun.Event
	waitOK         bool
	cancelledID    string
	cancelOK       bool
	retryResponse  researchrun.SynthesisRetryResponse
	retryErr       error
}

func (b *fakeResearchBackend) CreateResearchRun(ctx context.Context, req researchrun.CreateRequest) (researchrun.CreateResponse, error) {
	b.createReq = req
	return b.createResponse, b.createErr
}

func (b *fakeResearchBackend) GetResearchRun(runID string) (researchrun.Run, bool) {
	return b.run, b.runOK
}

func (b *fakeResearchBackend) WaitResearchRunEvents(ctx context.Context, runID string, after uint64) ([]researchrun.Event, bool) {
	return b.waitEvents, b.waitOK
}

func (b *fakeResearchBackend) CancelResearchRun(runID string) bool {
	b.cancelledID = runID
	return b.cancelOK
}

func (b *fakeResearchBackend) RetryResearchSynthesis(ctx context.Context, runID string) (researchrun.SynthesisRetryResponse, error) {
	return b.retryResponse, b.retryErr
}

func TestCreateResearchRunHandlerDelegatesRequest(t *testing.T) {
	backend := &fakeResearchBackend{
		createResponse: researchrun.CreateResponse{RunID: "research-run-1", Status: researchrun.StatusQueued},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/research/runs", strings.NewReader(`{"query":"agent research","session_id":"s1"}`))

	CreateResearchRunHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.createReq.Query != "agent research" || backend.createReq.SessionID != "s1" {
		t.Fatalf("createReq = %#v", backend.createReq)
	}
	var response researchrun.CreateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.RunID != "research-run-1" || response.Status != researchrun.StatusQueued {
		t.Fatalf("response = %#v", response)
	}
}

func TestGetResearchRunHandlerReturnsNotFound(t *testing.T) {
	backend := &fakeResearchBackend{}
	rec := httptest.NewRecorder()
	req := researchRouteRequest(http.MethodGet, "/api/research/runs/missing", "missing", nil)

	GetResearchRunHandler(backend)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestCancelResearchRunHandlerDelegatesID(t *testing.T) {
	backend := &fakeResearchBackend{cancelOK: true}
	rec := httptest.NewRecorder()
	req := researchRouteRequest(http.MethodPost, "/api/research/runs/research-run-1/cancel", "research-run-1", nil)

	CancelResearchRunHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.cancelledID != "research-run-1" {
		t.Fatalf("cancelledID = %q", backend.cancelledID)
	}
}

func TestStreamResearchRunEventsHandlerWritesNDJSONUntilTerminalEvent(t *testing.T) {
	backend := &fakeResearchBackend{
		runOK:  true,
		run:    researchrun.Run{ID: "research-run-1"},
		waitOK: true,
		waitEvents: []researchrun.Event{{
			ID:        "evt-1",
			RunID:     "research-run-1",
			Type:      "research.done",
			CreatedAt: time.Unix(1, 0).UTC(),
			Sequence:  1,
			Payload:   map[string]any{"summary": "done"},
		}},
	}
	rec := httptest.NewRecorder()
	req := researchRouteRequest(http.MethodGet, "/api/research/runs/research-run-1/events", "research-run-1", nil)

	StreamResearchRunEventsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/x-ndjson" {
		t.Fatalf("content-type = %q", contentType)
	}
	if !strings.Contains(rec.Body.String(), `"type":"research.done"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func researchRouteRequest(method, target, id string, body *strings.Reader) *http.Request {
	var reader *strings.Reader
	if body != nil {
		reader = body
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, reader)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", id)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))
}
