package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type SearchAdminBackend interface {
	SearchConfigSnapshot() config.SearchConfig
	UpdateSearchConfigSnapshot(config.SearchConfig) (config.SearchConfig, error)
	ListSearchSourceSnapshots() ([]search.Source, error)
	CreateSearchSourceSnapshot(search.Source) (search.Source, error)
	UpdateSearchSourceSnapshot(search.Source) (search.Source, error)
	DeleteSearchSourceSnapshot(id string) (bool, error)
	IndexSearchSourceSnapshot(context.Context, string) (search.IndexResult, error)
}

type searchSourceRequest struct {
	Type    search.SourceType `json:"type"`
	Title   string            `json:"title"`
	Path    string            `json:"path"`
	Enabled bool              `json:"enabled"`
}

type searchIndexRequest struct {
	SourceID string `json:"source_id"`
}

type searchConfigResponse struct {
	DeepSearchEnabled     bool   `json:"deep_search_enabled"`
	EmbeddingProvider     string `json:"embedding_provider"`
	EmbeddingModel        string `json:"embedding_model"`
	RerankEnabled         bool   `json:"rerank_enabled"`
	QueryExpansionEnabled bool   `json:"query_expansion_enabled"`
}

func GetSearchConfigHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, searchConfigFromConfig(backend.SearchConfigSnapshot()))
	}
}

func UpdateSearchConfigHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req config.SearchConfig
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		req = normalizeSearchConfig(req)
		cfg, err := backend.UpdateSearchConfigSnapshot(req)
		if err != nil {
			http.Error(w, err.Error(), statusForSearchAdminError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, searchConfigFromConfig(cfg))
	}
}

func ListSearchSourcesHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		sources, err := backend.ListSearchSourceSnapshots()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, sources)
	}
}

func CreateSearchSourceHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req searchSourceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		source := sourceFromSearchRequest("", req)
		if source.Type == "" || strings.TrimSpace(source.Title) == "" {
			http.Error(w, "source type and title are required", http.StatusBadRequest)
			return
		}
		if source.Type == search.SourceFolder && strings.TrimSpace(source.Path) == "" {
			http.Error(w, "folder path is required", http.StatusBadRequest)
			return
		}
		source, err := backend.CreateSearchSourceSnapshot(source)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, source)
	}
}

func UpdateSearchSourceHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req searchSourceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		source := sourceFromSearchRequest(chi.URLParam(r, "id"), req)
		if source.ID == "" {
			http.Error(w, "source id is required", http.StatusBadRequest)
			return
		}
		source, err := backend.UpdateSearchSourceSnapshot(source)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, source)
	}
}

func DeleteSearchSourceHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		deleted, err := backend.DeleteSearchSourceSnapshot(chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !deleted {
			http.Error(w, "source not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}

func IndexSearchSourceHandler(backend SearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req searchIndexRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		result, err := backend.IndexSearchSourceSnapshot(r.Context(), strings.TrimSpace(req.SourceID))
		if err != nil {
			http.Error(w, err.Error(), statusForSearchAdminError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, result)
	}
}

func SearchStatusHandler(backend SearchAdminBackend) http.HandlerFunc {
	return ListSearchSourcesHandler(backend)
}

func normalizeSearchConfig(req config.SearchConfig) config.SearchConfig {
	req.EmbeddingProvider = strings.TrimSpace(req.EmbeddingProvider)
	req.EmbeddingModel = strings.TrimSpace(req.EmbeddingModel)
	if !req.DeepSearchEnabled {
		req.RerankEnabled = false
	}
	return req
}

func searchConfigFromConfig(cfg config.SearchConfig) searchConfigResponse {
	if !cfg.DeepSearchEnabled {
		cfg.RerankEnabled = false
	}
	return searchConfigResponse{
		DeepSearchEnabled:     cfg.DeepSearchEnabled,
		EmbeddingProvider:     strings.TrimSpace(cfg.EmbeddingProvider),
		EmbeddingModel:        strings.TrimSpace(cfg.EmbeddingModel),
		RerankEnabled:         cfg.RerankEnabled,
		QueryExpansionEnabled: cfg.QueryExpansionEnabled,
	}
}

func sourceFromSearchRequest(id string, req searchSourceRequest) search.Source {
	title := strings.TrimSpace(req.Title)
	path := strings.TrimSpace(req.Path)
	if strings.TrimSpace(id) == "" {
		id = search.NewSourceID(req.Type, title, path)
	}
	return search.Source{
		ID:      strings.TrimSpace(id),
		Type:    req.Type,
		Title:   title,
		Path:    path,
		Enabled: req.Enabled,
		Status:  search.SourceStatusIdle,
	}
}

func statusForSearchAdminError(err error) int {
	switch err.Error() {
	case "embedding provider not found", "embedding provider has no API key", "embedding model is required":
		return http.StatusBadRequest
	case "source not found":
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}
