package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/results"
)

type fakeResultsBackend struct {
	createReq results.CreateRequest
	record    results.Record
	list      results.ListResponse
	filters   results.Filters
}

func (b *fakeResultsBackend) CreateResultRecord(_ context.Context, req results.CreateRequest) (results.Record, error) {
	b.createReq = req
	if b.record.ID == "" {
		b.record = results.Record{ID: "result-1", Type: req.Type, Title: req.Title, Content: req.Content, SourceType: req.SourceType, SourceID: req.SourceID}
	}
	return b.record, nil
}

func (b *fakeResultsBackend) GetResultRecord(context.Context, string) (results.Record, error) {
	return b.record, nil
}

func (b *fakeResultsBackend) ListResultRecords(_ context.Context, filters results.Filters) (results.ListResponse, error) {
	b.filters = filters
	return b.list, nil
}

func TestCreateResultHandlerDecodesRequest(t *testing.T) {
	backend := &fakeResultsBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/results", strings.NewReader(`{"type":"report","title":"Artifact","content":"body","source_type":"discussion","source_id":"session-1"}`))

	CreateResultHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.createReq.Type != results.OutputTypeReport || backend.createReq.SourceID != "session-1" {
		t.Fatalf("request = %#v", backend.createReq)
	}
	var response results.Record
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.ID != "result-1" {
		t.Fatalf("response = %#v", response)
	}
}

func TestListResultsHandlerParsesFilters(t *testing.T) {
	backend := &fakeResultsBackend{list: results.ListResponse{Records: []results.Record{{ID: "result-1"}}, Total: 1}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/results?type=text&source_type=workflow&source_id=run-1&query=summary&limit=10&offset=5", nil)

	ListResultsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.filters.Type != results.OutputTypeText || backend.filters.SourceType != results.SourceTypeWorkflow || backend.filters.SourceID != "run-1" || backend.filters.Query != "summary" || backend.filters.Limit != 10 || backend.filters.Offset != 5 {
		t.Fatalf("filters = %#v", backend.filters)
	}
}

func TestGetResultHandlerReturnsNotFound(t *testing.T) {
	backend := &resultsBackendNotFound{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/results/missing", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", "missing")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	GetResultHandler(backend)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

type resultsBackendNotFound struct{ fakeResultsBackend }

func (b *resultsBackendNotFound) GetResultRecord(context.Context, string) (results.Record, error) {
	return results.Record{}, results.ErrResultNotFound
}
