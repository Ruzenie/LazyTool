package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
)

type fakeProvidersBackend struct {
	configs       []modelproviders.ConfigResponse
	models        []string
	createResp    modelproviders.ConfigResponse
	upsertResp    modelproviders.ConfigResponse
	deleted       bool
	err           error
	createRequest modelproviders.UpsertRequest
	upsertName    string
	upsertRequest modelproviders.UpsertRequest
}

func (b *fakeProvidersBackend) ListProviderConfigs() []modelproviders.ConfigResponse {
	return append([]modelproviders.ConfigResponse(nil), b.configs...)
}

func (b *fakeProvidersBackend) ProbeProviderModels(context.Context, modelproviders.ProbeModelsRequest) ([]string, error) {
	return append([]string(nil), b.models...), b.err
}

func (b *fakeProvidersBackend) CreateProviderConfig(req modelproviders.UpsertRequest) (modelproviders.ConfigResponse, error) {
	b.createRequest = req
	return b.createResp, b.err
}

func (b *fakeProvidersBackend) UpsertProviderConfig(name string, req modelproviders.UpsertRequest) (modelproviders.ConfigResponse, error) {
	b.upsertName = name
	b.upsertRequest = req
	return b.upsertResp, b.err
}

func (b *fakeProvidersBackend) DeleteProviderConfig(string) (bool, error) {
	return b.deleted, b.err
}

func (b *fakeProvidersBackend) ListProviderModels(context.Context, string) ([]string, error) {
	return append([]string(nil), b.models...), b.err
}

func TestListProviderProtocolsHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/provider-protocols", nil)

	ListProviderProtocolsHandler()(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var protocols []modelproviders.ProtocolInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &protocols); err != nil {
		t.Fatal(err)
	}
	if len(protocols) == 0 {
		t.Fatal("expected provider protocols")
	}
}

func TestUpsertProviderHandlerUsesRouteName(t *testing.T) {
	backend := &fakeProvidersBackend{upsertResp: modelproviders.ConfigResponse{Name: "deepseek"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/providers/deepseek", strings.NewReader(`{"api_key":"sk","base_url":"https://api.deepseek.com","default_model":"deepseek-chat","protocol":"openai_chat_completions"}`))
	req.Header.Set("Content-Type", "application/json")
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("name", "deepseek")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	UpsertProviderHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.upsertName != "deepseek" {
		t.Fatalf("upsertName = %q", backend.upsertName)
	}
	if backend.upsertRequest.APIKey == nil || *backend.upsertRequest.APIKey != "sk" {
		t.Fatalf("upsertRequest = %#v", backend.upsertRequest)
	}
}

func TestCreateProviderHandlerMapsProviderExistsToConflict(t *testing.T) {
	backend := &fakeProvidersBackend{err: modelproviders.ErrProviderExists}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/providers", strings.NewReader(`{"name":"deepseek","api_key":"sk","base_url":"https://api.deepseek.com","default_model":"deepseek-chat","protocol":"openai_chat_completions"}`))

	CreateProviderHandler(backend)(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
