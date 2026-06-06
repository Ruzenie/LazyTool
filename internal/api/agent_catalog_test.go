package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type agentCatalogTestItem struct {
	ID               string   `json:"id"`
	Source           string   `json:"source"`
	Editable         bool     `json:"editable"`
	Enabled          bool     `json:"enabled"`
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	Role             string   `json:"role"`
	Capabilities     []string `json:"capabilities"`
	DefaultProvider  string   `json:"default_provider"`
	DefaultModel     string   `json:"default_model"`
	SystemPrompt     string   `json:"system_prompt"`
	StyleRules       []string `json:"style_rules"`
	OutputContract   string   `json:"output_contract"`
	AvailableIn      []string `json:"available_in"`
	AvatarSymbol     string   `json:"avatar_symbol"`
	AvatarAccent     string   `json:"avatar_accent"`
	AvatarBackground string   `json:"avatar_background"`
	AvatarImage      string   `json:"avatar_image"`
}

func newAgentCatalogTestServer(t *testing.T) *Server {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	server := NewServer(nil, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{}, "", nil)
	t.Cleanup(server.cancel)
	return server
}

func decodeAgentCatalogItems(t *testing.T, rec *httptest.ResponseRecorder) []agentCatalogTestItem {
	t.Helper()
	var items []agentCatalogTestItem
	if err := json.NewDecoder(rec.Body).Decode(&items); err != nil {
		t.Fatal(err)
	}
	return items
}

func TestAgentCatalogListsSystemAgentsWithEnableMetadata(t *testing.T) {
	server := newAgentCatalogTestServer(t)
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/agents", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/agents status = %d, body = %s", rec.Code, rec.Body.String())
	}

	items := decodeAgentCatalogItems(t, rec)
	if len(items) < 16 {
		t.Fatalf("expected at least 16 catalog items, got %d", len(items))
	}
	var requirements *agentCatalogTestItem
	for index := range items {
		if items[index].ID == "requirements_analyst" {
			requirements = &items[index]
			break
		}
	}
	if requirements == nil {
		t.Fatal("requirements_analyst missing from catalog")
	}
	if requirements.Source != "system" || requirements.Editable || !requirements.Enabled {
		t.Fatalf("unexpected system agent metadata: %+v", *requirements)
	}
	if !containsString(requirements.AvailableIn, "discussion") {
		t.Fatalf("expected discussion availability, got %+v", requirements.AvailableIn)
	}
}

func TestAgentCatalogPersistsSystemAgentEnabledState(t *testing.T) {
	t.Setenv("LAZYTOOL_APP_SUPPORT_DIR", t.TempDir())
	server := NewServer(nil, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{}, "", nil)
	router := server.Router()
	t.Cleanup(server.cancel)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/agents/requirements_analyst/enabled", strings.NewReader(`{"enabled":false}`))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH enabled status = %d, body = %s", rec.Code, rec.Body.String())
	}

	filteredRec := httptest.NewRecorder()
	router.ServeHTTP(filteredRec, httptest.NewRequest(http.MethodGet, "/api/agents?enabled=true&available_in=discussion", nil))
	if filteredRec.Code != http.StatusOK {
		t.Fatalf("GET filtered status = %d, body = %s", filteredRec.Code, filteredRec.Body.String())
	}
	for _, item := range decodeAgentCatalogItems(t, filteredRec) {
		if item.ID == "requirements_analyst" {
			t.Fatalf("disabled system agent still returned by enabled filter: %+v", item)
		}
	}

	server.cancel()
	restarted := NewServer(nil, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{}, "", nil)
	t.Cleanup(restarted.cancel)
	restartedRec := httptest.NewRecorder()
	restarted.Router().ServeHTTP(restartedRec, httptest.NewRequest(http.MethodGet, "/api/agents", nil))
	if restartedRec.Code != http.StatusOK {
		t.Fatalf("GET restarted catalog status = %d, body = %s", restartedRec.Code, restartedRec.Body.String())
	}
	for _, item := range decodeAgentCatalogItems(t, restartedRec) {
		if item.ID == "requirements_analyst" && item.Enabled {
			t.Fatalf("disabled state was not persisted: %+v", item)
		}
	}
}

func TestCustomAgentCRUDAndEnabledFiltering(t *testing.T) {
	server := newAgentCatalogTestServer(t)
	router := server.Router()

	createBody := `{
		"name":"发布协调员",
		"category":"execution",
		"role":"组织发布计划和回滚流程",
		"capabilities":["release","rollback","coordination"],
		"default_provider":"openai",
		"default_model":"gpt-4o",
		"system_prompt":"你负责协调发布窗口、风险确认和回滚路径。",
		"style_rules":["先列阻塞项","明确负责人"],
		"output_contract":"输出发布检查清单、回滚步骤和待确认事项。",
		"available_in":["discussion"],
		"avatar_symbol":"paperplane.fill",
		"avatar_accent":"#B56B20",
		"avatar_background":"#FFF1E2",
		"avatar_image":"data:image/png;base64,aGVsbG8="
	}`
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/custom-agents", strings.NewReader(createBody)))
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/custom-agents status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created agentCatalogTestItem
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Source != "custom" || !created.Editable || !created.Enabled {
		t.Fatalf("unexpected created custom agent: %+v", created)
	}
	if created.AvatarImage != "data:image/png;base64,aGVsbG8=" {
		t.Fatalf("custom avatar image was not returned: %+v", created)
	}

	updateBody := bytes.NewBufferString(`{
		"name":"发布经理",
		"category":"execution",
		"role":"发布计划、检查项和回滚负责人",
		"capabilities":["release","rollback"],
		"system_prompt":"你负责发布节奏和回滚安全。",
		"style_rules":["先列阻塞项"],
		"output_contract":"输出发布计划。",
		"available_in":["discussion"]
	}`)
	updateRec := httptest.NewRecorder()
	router.ServeHTTP(updateRec, httptest.NewRequest(http.MethodPut, "/api/custom-agents/"+created.ID, updateBody))
	if updateRec.Code != http.StatusOK {
		t.Fatalf("PUT custom agent status = %d, body = %s", updateRec.Code, updateRec.Body.String())
	}
	var updated agentCatalogTestItem
	if err := json.NewDecoder(updateRec.Body).Decode(&updated); err != nil {
		t.Fatal(err)
	}
	if updated.Name != "发布经理" || !containsString(updated.Capabilities, "release") {
		t.Fatalf("custom agent did not update: %+v", updated)
	}
	if updated.AvatarImage != "" {
		t.Fatalf("avatar image should clear when omitted from update: %+v", updated)
	}

	disableRec := httptest.NewRecorder()
	router.ServeHTTP(disableRec, httptest.NewRequest(http.MethodPatch, "/api/agents/"+created.ID+"/enabled", strings.NewReader(`{"enabled":false}`)))
	if disableRec.Code != http.StatusOK {
		t.Fatalf("PATCH custom enabled status = %d, body = %s", disableRec.Code, disableRec.Body.String())
	}
	filteredRec := httptest.NewRecorder()
	router.ServeHTTP(filteredRec, httptest.NewRequest(http.MethodGet, "/api/agents?enabled=true&available_in=discussion", nil))
	for _, item := range decodeAgentCatalogItems(t, filteredRec) {
		if item.ID == created.ID {
			t.Fatalf("disabled custom agent still returned by enabled filter: %+v", item)
		}
	}

	deleteRec := httptest.NewRecorder()
	router.ServeHTTP(deleteRec, httptest.NewRequest(http.MethodDelete, "/api/custom-agents/"+created.ID, nil))
	if deleteRec.Code != http.StatusOK {
		t.Fatalf("DELETE custom agent status = %d, body = %s", deleteRec.Code, deleteRec.Body.String())
	}
	allRec := httptest.NewRecorder()
	router.ServeHTTP(allRec, httptest.NewRequest(http.MethodGet, "/api/agents", nil))
	for _, item := range decodeAgentCatalogItems(t, allRec) {
		if item.ID == created.ID {
			t.Fatalf("deleted custom agent still returned: %+v", item)
		}
	}
}

func TestResolveDiscussionParticipantsUsesCustomAgents(t *testing.T) {
	server := newAgentCatalogTestServer(t)
	router := server.Router()

	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, httptest.NewRequest(http.MethodPost, "/api/custom-agents", strings.NewReader(`{
		"name":"发布协调员",
		"category":"execution",
		"role":"组织发布计划和回滚流程",
		"capabilities":["release"],
		"default_provider":"openai",
		"default_model":"gpt-4o",
		"system_prompt":"你负责协调发布。",
		"style_rules":["先列阻塞项"],
		"output_contract":"输出发布清单。",
		"available_in":["discussion"]
	}`)))
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST custom agent status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created agentCatalogTestItem
	if err := json.NewDecoder(createRec.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	participants, err := server.resolveDiscussionParticipants(
		discussion.StartRequest{AgentIDs: []string{created.ID}},
		&discussionMockLLM{providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(participants) != 1 {
		t.Fatalf("expected 1 participant, got %d", len(participants))
	}
	participant := participants[0]
	if participant.ID != created.ID || participant.Name != "发布协调员" || participant.Provider != "openai" || participant.Model != "gpt-4o" {
		t.Fatalf("unexpected custom participant: %+v", participant)
	}
	if !strings.Contains(participant.System, "你负责协调发布。") || !strings.Contains(participant.System, "输出发布清单。") {
		t.Fatalf("custom system prompt not rendered: %q", participant.System)
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
