package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/search"
)

type fakeSearchBackend struct {
	queryReq       search.QueryRequest
	queryResponse  search.QueryResponse
	queryErr       error
	answerQuery    string
	answerHits     []search.Hit
	answerResponse search.AnswerResponse
	feedback       search.Feedback
	recorded       search.Feedback
	recordErr      error
}

func (b *fakeSearchBackend) QuerySearch(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
	b.queryReq = req
	return b.queryResponse, b.queryErr
}

func (b *fakeSearchBackend) BuildSearchAnswer(query string, hits []search.Hit) search.AnswerResponse {
	b.answerQuery = query
	b.answerHits = append([]search.Hit(nil), hits...)
	return b.answerResponse
}

func (b *fakeSearchBackend) RecordSearchFeedback(feedback search.Feedback) (search.Feedback, error) {
	b.feedback = feedback
	return b.recorded, b.recordErr
}

func TestSearchQueryHandlerDelegatesQuery(t *testing.T) {
	backend := &fakeSearchBackend{
		queryResponse: search.QueryResponse{
			Hits: []search.Hit{{Title: "search.md"}},
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/search/query", strings.NewReader(`{"query":"搜索模块","limit":7,"body_content":true}`))

	SearchQueryHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.queryReq.Query != "搜索模块" || backend.queryReq.Limit != 7 || !backend.queryReq.BodyContent {
		t.Fatalf("queryReq = %#v", backend.queryReq)
	}
	var response search.QueryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if len(response.Hits) != 1 || response.Hits[0].Title != "search.md" {
		t.Fatalf("response = %#v", response)
	}
}

func TestSearchAnswerHandlerDelegatesHits(t *testing.T) {
	backend := &fakeSearchBackend{
		answerResponse: search.AnswerResponse{
			Answer:    "答案 [1]",
			Citations: []search.Citation{{CitationID: "c1"}},
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/search/answer", strings.NewReader(`{"query":"在哪","hits":[{"citation_id":"c1","title":"a.md"}]}`))

	SearchAnswerHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.answerQuery != "在哪" || len(backend.answerHits) != 1 || backend.answerHits[0].CitationID != "c1" {
		t.Fatalf("answer call = query:%q hits:%#v", backend.answerQuery, backend.answerHits)
	}
}

func TestSearchFeedbackHandlerRequiresQueryLogAndRating(t *testing.T) {
	backend := &fakeSearchBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/search/feedback", strings.NewReader(`{"query_log_id":"log-1"}`))

	SearchFeedbackHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.feedback.QueryLogID != "" {
		t.Fatalf("backend should not be called: %#v", backend.feedback)
	}
}

func TestSearchFeedbackHandlerRecordsFeedback(t *testing.T) {
	backend := &fakeSearchBackend{recorded: search.Feedback{ID: "feedback-1"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/search/feedback", strings.NewReader(`{"query_log_id":"log-1","citation_id":"c1","rating":"helpful","note":"ok"}`))

	SearchFeedbackHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.feedback.QueryLogID != "log-1" || backend.feedback.CitationID != "c1" || backend.feedback.Rating != "helpful" || backend.feedback.Note != "ok" {
		t.Fatalf("feedback = %#v", backend.feedback)
	}
}
