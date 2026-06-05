package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type fakeResearchAdminBackend struct {
	cfg        config.ResearchConfig
	updatedCfg config.ResearchConfig
	err        error
}

func (b *fakeResearchAdminBackend) ResearchConfigSnapshot() config.ResearchConfig {
	return b.cfg
}

func (b *fakeResearchAdminBackend) UpdateResearchConfigSnapshot(cfg config.ResearchConfig) (config.ResearchConfig, error) {
	b.updatedCfg = cfg
	return cfg, b.err
}

func TestGetResearchConfigHandlerReturnsDefaultBudgets(t *testing.T) {
	rec := httptest.NewRecorder()

	GetResearchConfigHandler(&fakeResearchAdminBackend{})(rec, httptest.NewRequest(http.MethodGet, "/api/research/config", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response config.ResearchConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Budget.MaxConcurrency != 6 || response.DeepBudget.MaxConcurrency != 10 {
		t.Fatalf("unexpected defaults: %#v", response)
	}
}

func TestUpdateResearchConfigHandlerNormalizesBudget(t *testing.T) {
	backend := &fakeResearchAdminBackend{
		cfg: config.ResearchConfig{
			WebSearch: config.ResearchWebSearchConfig{Providers: []string{"bing", "github"}},
		},
	}
	rec := httptest.NewRecorder()
	body := `{
		"budget":{"max_queries":0,"max_search_results":999,"max_fetches":20,"max_concurrency":99,"max_run_seconds":1,"max_tokens":10,"provider_quota":0},
		"deep_budget":{"max_queries":14,"max_search_results":80,"max_fetches":40,"max_concurrency":12,"max_run_seconds":420,"max_tokens":12000,"provider_quota":12}
	}`

	UpdateResearchConfigHandler(backend)(rec, httptest.NewRequest(http.MethodPut, "/api/research/config", strings.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.updatedCfg.Budget.MaxQueries != 8 ||
		backend.updatedCfg.Budget.MaxSearchResults != 200 ||
		backend.updatedCfg.Budget.MaxConcurrency != 24 ||
		backend.updatedCfg.Budget.MaxRunSeconds != 10 ||
		backend.updatedCfg.Budget.MaxTokens != 1200 ||
		backend.updatedCfg.Budget.ProviderQuota != 6 {
		t.Fatalf("budget not normalized: %#v", backend.updatedCfg.Budget)
	}
	if backend.updatedCfg.DeepBudget.MaxConcurrency != 12 || backend.updatedCfg.DeepBudget.MaxTokens != 12000 {
		t.Fatalf("deep budget should keep valid values: %#v", backend.updatedCfg.DeepBudget)
	}
	if got := strings.Join(backend.updatedCfg.WebSearch.Providers, ","); got != "bing,github" {
		t.Fatalf("web search providers should be preserved, got %q", got)
	}
}
