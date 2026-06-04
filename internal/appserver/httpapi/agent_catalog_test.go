package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agentcatalog"
)

type fakeAgentCatalogBackend struct {
	items         []agentcatalog.Item
	item          agentcatalog.Item
	err           error
	enabledOnly   bool
	availableIn   string
	enabledID     string
	enabled       bool
	customID      string
	customRequest agentcatalog.CustomAgentRequest
}

func (b *fakeAgentCatalogBackend) ListAgentCatalogItems(enabledOnly bool, availableIn string) ([]agentcatalog.Item, error) {
	b.enabledOnly = enabledOnly
	b.availableIn = availableIn
	return append([]agentcatalog.Item(nil), b.items...), b.err
}

func (b *fakeAgentCatalogBackend) SetAgentCatalogEnabled(id string, enabled bool) (agentcatalog.Item, error) {
	b.enabledID = id
	b.enabled = enabled
	return b.item, b.err
}

func (b *fakeAgentCatalogBackend) CreateCustomAgentCatalog(req agentcatalog.CustomAgentRequest) (agentcatalog.Item, error) {
	b.customRequest = req
	return b.item, b.err
}

func (b *fakeAgentCatalogBackend) UpdateCustomAgentCatalog(id string, req agentcatalog.CustomAgentRequest) (agentcatalog.Item, error) {
	b.customID = id
	b.customRequest = req
	return b.item, b.err
}

func (b *fakeAgentCatalogBackend) DeleteCustomAgentCatalog(id string) error {
	b.customID = id
	return b.err
}

func TestListAgentsHandlerPassesFilters(t *testing.T) {
	backend := &fakeAgentCatalogBackend{items: []agentcatalog.Item{{ID: "requirements_analyst", Enabled: true}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agents?enabled=true&available_in=discussion", nil)

	ListAgentsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !backend.enabledOnly || backend.availableIn != "discussion" {
		t.Fatalf("filters enabledOnly=%v availableIn=%q", backend.enabledOnly, backend.availableIn)
	}
	var items []agentcatalog.Item
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "requirements_analyst" {
		t.Fatalf("items = %#v", items)
	}
}

func TestSetAgentEnabledHandlerUsesRouteID(t *testing.T) {
	backend := &fakeAgentCatalogBackend{item: agentcatalog.Item{ID: "requirements_analyst", Enabled: false}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/agents/requirements_analyst/enabled", strings.NewReader(`{"enabled":false}`))
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", "requirements_analyst")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	SetAgentEnabledHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.enabledID != "requirements_analyst" || backend.enabled {
		t.Fatalf("enabled call id=%q enabled=%v", backend.enabledID, backend.enabled)
	}
}

func TestCreateCustomAgentHandlerDecodesRequest(t *testing.T) {
	backend := &fakeAgentCatalogBackend{item: agentcatalog.Item{ID: "custom_1", Source: "custom"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/custom-agents", strings.NewReader(`{"name":"发布协调员","role":"协调发布","system_prompt":"负责发布","output_contract":"输出清单"}`))

	CreateCustomAgentHandler(backend)(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.customRequest.Name != "发布协调员" {
		t.Fatalf("customRequest = %#v", backend.customRequest)
	}
}
