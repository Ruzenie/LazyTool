package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeAgentConfigBackend struct {
	provider string
	model    string
	ready    bool
	err      error
}

func (b *fakeAgentConfigBackend) AgentConfigSelection() (string, string, bool) {
	return b.provider, b.model, b.ready
}

func (b *fakeAgentConfigBackend) UpdateAgentConfigSelection(provider, model string) (string, string, bool, error) {
	b.provider = provider
	b.model = model
	return provider, model, b.ready, b.err
}

func TestGetAgentConfigHandler(t *testing.T) {
	backend := &fakeAgentConfigBackend{provider: "openai", model: "gpt-4o", ready: true}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent/config", nil)

	GetAgentConfigHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp agentConfigResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Provider != "openai" || resp.Model != "gpt-4o" || !resp.Ready {
		t.Fatalf("resp = %#v", resp)
	}
}

func TestUpdateAgentConfigHandlerTrimsRequest(t *testing.T) {
	backend := &fakeAgentConfigBackend{ready: true}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/agent/config", strings.NewReader(`{"provider":" openai ","model":" gpt-4o "}`))

	UpdateAgentConfigHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.provider != "openai" || backend.model != "gpt-4o" {
		t.Fatalf("provider=%q model=%q", backend.provider, backend.model)
	}
}

func TestUpdateAgentConfigHandlerMapsValidationError(t *testing.T) {
	backend := &fakeAgentConfigBackend{err: errors.New("agent provider not found")}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/agent/config", strings.NewReader(`{"provider":"missing","model":"x"}`))

	UpdateAgentConfigHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
