package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/results"
)

type ResultsBackend interface {
	CreateResultRecord(context.Context, results.CreateRequest) (results.Record, error)
	GetResultRecord(context.Context, string) (results.Record, error)
	ListResultRecords(context.Context, results.Filters) (results.ListResponse, error)
}

func CreateResultHandler(backend ResultsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req results.CreateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		record, err := backend.CreateResultRecord(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, record)
	}
}

func ListResultsHandler(backend ResultsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := backend.ListResultRecords(r.Context(), resultFiltersFromRequest(r))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, resp)
	}
}

func GetResultHandler(backend ResultsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		record, err := backend.GetResultRecord(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			status := http.StatusInternalServerError
			if results.IsResultNotFound(err) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeHTTPJSON(w, http.StatusOK, record)
	}
}

func resultFiltersFromRequest(r *http.Request) results.Filters {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	return results.Filters{
		Type:       results.OutputType(strings.TrimSpace(q.Get("type"))),
		SourceType: results.SourceType(strings.TrimSpace(q.Get("source_type"))),
		SourceID:   strings.TrimSpace(q.Get("source_id")),
		Query:      strings.TrimSpace(q.Get("query")),
		Limit:      limit,
		Offset:     offset,
	}
}
