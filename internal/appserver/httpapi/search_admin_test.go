package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type fakeSearchAdminBackend struct {
	cfg           config.SearchConfig
	source        search.Source
	sources       []search.Source
	indexResult   search.IndexResult
	deleted       bool
	err           error
	updatedCfg    config.SearchConfig
	created       search.Source
	updated       search.Source
	deletedID     string
	indexSource   string
	listCallCount int
}

func (b *fakeSearchAdminBackend) SearchConfigSnapshot() config.SearchConfig {
	return b.cfg
}

func (b *fakeSearchAdminBackend) UpdateSearchConfigSnapshot(cfg config.SearchConfig) (config.SearchConfig, error) {
	b.updatedCfg = cfg
	return cfg, b.err
}

func (b *fakeSearchAdminBackend) ListSearchSourceSnapshots() ([]search.Source, error) {
	b.listCallCount++
	return append([]search.Source(nil), b.sources...), b.err
}

func (b *fakeSearchAdminBackend) CreateSearchSourceSnapshot(source search.Source) (search.Source, error) {
	b.created = source
	return source, b.err
}

func (b *fakeSearchAdminBackend) UpdateSearchSourceSnapshot(source search.Source) (search.Source, error) {
	b.updated = source
	return source, b.err
}

func (b *fakeSearchAdminBackend) DeleteSearchSourceSnapshot(id string) (bool, error) {
	b.deletedID = id
	return b.deleted, b.err
}

func (b *fakeSearchAdminBackend) IndexSearchSourceSnapshot(ctx context.Context, sourceID string) (search.IndexResult, error) {
	b.indexSource = sourceID
	return b.indexResult, b.err
}

func TestUpdateSearchConfigHandlerTrimsRequest(t *testing.T) {
	backend := &fakeSearchAdminBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/search/config", strings.NewReader(`{"deep_search_enabled":false,"embedding_provider":" openai ","embedding_model":" text-embedding-3-large ","rerank_enabled":true,"query_expansion_enabled":true}`))

	UpdateSearchConfigHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.updatedCfg.EmbeddingProvider != "openai" || backend.updatedCfg.EmbeddingModel != "text-embedding-3-large" {
		t.Fatalf("updatedCfg = %#v", backend.updatedCfg)
	}
	if backend.updatedCfg.RerankEnabled {
		t.Fatalf("rerank should be disabled when deep search is off: %#v", backend.updatedCfg)
	}
}

func TestCreateSearchSourceHandlerBuildsSource(t *testing.T) {
	backend := &fakeSearchAdminBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/search/sources", strings.NewReader(`{"type":"folder","title":" Docs ","path":" /tmp/docs ","enabled":true}`))

	CreateSearchSourceHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.created.ID == "" || backend.created.Type != search.SourceFolder || backend.created.Title != "Docs" || backend.created.Path != "/tmp/docs" || !backend.created.Enabled {
		t.Fatalf("created = %#v", backend.created)
	}
	var source search.Source
	if err := json.Unmarshal(rec.Body.Bytes(), &source); err != nil {
		t.Fatal(err)
	}
	if source.ID != backend.created.ID {
		t.Fatalf("source = %#v", source)
	}
}

func TestDeleteSearchSourceHandlerReturnsNotFound(t *testing.T) {
	backend := &fakeSearchAdminBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/search/sources/source-1", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", "source-1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	DeleteSearchSourceHandler(backend)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
