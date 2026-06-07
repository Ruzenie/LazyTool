package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type fakeMediaConfigBackend struct {
	cfg        config.MediaConfig
	updatedCfg config.MediaConfig
	err        error
}

func (b *fakeMediaConfigBackend) MediaConfigSnapshot() config.MediaConfig {
	return b.cfg
}

func (b *fakeMediaConfigBackend) UpdateMediaConfigSnapshot(cfg config.MediaConfig) (config.MediaConfig, error) {
	b.updatedCfg = cfg
	return cfg, b.err
}

func TestGetMediaConfigHandler(t *testing.T) {
	backend := &fakeMediaConfigBackend{cfg: config.MediaConfig{
		Image: config.MediaProviderConfig{Provider: "openai", Model: "gpt-image-1"},
		Video: config.MediaProviderConfig{Provider: "gemini", Model: "veo"},
	}}
	rec := httptest.NewRecorder()

	GetMediaConfigHandler(backend)(rec, httptest.NewRequest(http.MethodGet, "/api/media/config", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"provider":"openai"`) || !strings.Contains(rec.Body.String(), `"model":"veo"`) {
		t.Fatalf("body=%s", rec.Body.String())
	}
}

func TestUpdateMediaConfigHandlerTrimsRequest(t *testing.T) {
	backend := &fakeMediaConfigBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/media/config", strings.NewReader(`{"image":{"provider":" openai ","model":" gpt-image-1 "},"video":{"provider":" gemini ","model":" veo "},"output_dir":" ./media "}`))

	UpdateMediaConfigHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.updatedCfg.Image.Provider != "openai" || backend.updatedCfg.Image.Model != "gpt-image-1" {
		t.Fatalf("image config=%#v", backend.updatedCfg.Image)
	}
	if backend.updatedCfg.Video.Provider != "gemini" || backend.updatedCfg.Video.Model != "veo" {
		t.Fatalf("video config=%#v", backend.updatedCfg.Video)
	}
	if backend.updatedCfg.OutputDir != "./media" {
		t.Fatalf("output dir=%q", backend.updatedCfg.OutputDir)
	}
}

func TestUpdateMediaConfigHandlerMapsValidationError(t *testing.T) {
	backend := &fakeMediaConfigBackend{err: errors.New("image provider not found")}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/media/config", strings.NewReader(`{"image":{"provider":"missing","model":"gpt-image-1"}}`))

	UpdateMediaConfigHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
