package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type ResearchAdminBackend interface {
	ResearchConfigSnapshot() config.ResearchConfig
	UpdateResearchConfigSnapshot(config.ResearchConfig) (config.ResearchConfig, error)
}

type researchConfigUpdateRequest struct {
	Budget     *config.ResearchBudgetConfig `json:"budget"`
	DeepBudget *config.ResearchBudgetConfig `json:"deep_budget"`
}

func GetResearchConfigHandler(backend ResearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, researchConfigFromConfig(backend.ResearchConfigSnapshot()))
	}
}

func UpdateResearchConfigHandler(backend ResearchAdminBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req researchConfigUpdateRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		cfg := backend.ResearchConfigSnapshot()
		if req.Budget != nil {
			cfg.Budget = *req.Budget
		}
		if req.DeepBudget != nil {
			cfg.DeepBudget = *req.DeepBudget
		}
		config.NormalizeResearchConfig(&cfg)
		cfg, err := backend.UpdateResearchConfigSnapshot(cfg)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, researchConfigFromConfig(cfg))
	}
}

func researchConfigFromConfig(cfg config.ResearchConfig) config.ResearchConfig {
	config.NormalizeResearchConfig(&cfg)
	return cfg
}
