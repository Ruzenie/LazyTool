package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agent"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

func TestSystemAgentCatalogEndpoints(t *testing.T) {
	server := NewServer(nil, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{}, "", nil)
	defer server.cancel()
	router := server.Router()

	agentsRec := httptest.NewRecorder()
	router.ServeHTTP(agentsRec, httptest.NewRequest(http.MethodGet, "/api/system-agents", nil))
	if agentsRec.Code != http.StatusOK {
		t.Fatalf("GET /api/system-agents status = %d, body = %s", agentsRec.Code, agentsRec.Body.String())
	}
	var agents []agent.SystemAgent
	if err := json.NewDecoder(agentsRec.Body).Decode(&agents); err != nil {
		t.Fatal(err)
	}
	if len(agents) != 16 {
		t.Fatalf("expected 16 agents, got %d", len(agents))
	}

	presetsRec := httptest.NewRecorder()
	router.ServeHTTP(presetsRec, httptest.NewRequest(http.MethodGet, "/api/discussion-presets", nil))
	if presetsRec.Code != http.StatusOK {
		t.Fatalf("GET /api/discussion-presets status = %d, body = %s", presetsRec.Code, presetsRec.Body.String())
	}
	var presets []discussion.DiscussionPreset
	if err := json.NewDecoder(presetsRec.Body).Decode(&presets); err != nil {
		t.Fatal(err)
	}
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d", len(presets))
	}

	agentIDs := map[string]bool{}
	for _, agent := range agents {
		agentIDs[agent.ID] = true
	}
	for _, preset := range presets {
		for _, agentID := range preset.AgentIDs {
			if !agentIDs[agentID] {
				t.Fatalf("preset %q references unknown agent %q", preset.ID, agentID)
			}
		}
	}
}
