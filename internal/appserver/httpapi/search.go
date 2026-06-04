package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/search"
)

type SearchBackend interface {
	QuerySearch(context.Context, search.QueryRequest) (search.QueryResponse, error)
	BuildSearchAnswer(query string, hits []search.Hit) search.AnswerResponse
	RecordSearchFeedback(search.Feedback) (search.Feedback, error)
}

type searchFeedbackRequest struct {
	QueryLogID string `json:"query_log_id"`
	CitationID string `json:"citation_id"`
	Rating     string `json:"rating"`
	Note       string `json:"note"`
}

func SearchQueryHandler(backend SearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req search.QueryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		response, err := backend.QuerySearch(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func SearchAnswerHandler(backend SearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req search.AnswerRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, backend.BuildSearchAnswer(req.Query, req.Hits))
	}
}

func SearchFeedbackHandler(backend SearchBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req searchFeedbackRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		feedback := search.Feedback{
			QueryLogID: req.QueryLogID,
			CitationID: req.CitationID,
			Rating:     req.Rating,
			Note:       req.Note,
		}
		if strings.TrimSpace(feedback.QueryLogID) == "" || strings.TrimSpace(feedback.Rating) == "" {
			http.Error(w, "query_log_id and rating are required", http.StatusBadRequest)
			return
		}
		recorded, err := backend.RecordSearchFeedback(feedback)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"id": recorded.ID, "status": "recorded"})
	}
}
