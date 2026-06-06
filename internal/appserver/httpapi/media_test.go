package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/mediaproviders"
)

type fakeMediaBackend struct {
	config config.MediaConfig
	image  mediaproviders.ImageResult
	err    error
	req    mediaproviders.ImageRequest
}

func (b *fakeMediaBackend) GetMediaConfig() config.MediaConfig {
	return b.config
}

func (b *fakeMediaBackend) UpdateMediaConfig(cfg config.MediaConfig) (config.MediaConfig, error) {
	b.config = cfg
	return b.config, b.err
}

func (b *fakeMediaBackend) GenerateImage(ctx context.Context, req mediaproviders.ImageRequest) (mediaproviders.ImageResult, error) {
	b.req = req
	return b.image, b.err
}

func (b *fakeMediaBackend) StartVideo(ctx context.Context, req mediaproviders.VideoRequest) (mediaproviders.MediaTask, error) {
	return mediaproviders.MediaTask{}, b.err
}

func (b *fakeMediaBackend) GetMediaTask(ctx context.Context, id string) (mediaproviders.MediaTask, error) {
	return mediaproviders.MediaTask{}, b.err
}

func (b *fakeMediaBackend) ServeMediaFile(w http.ResponseWriter, r *http.Request, name string) {
	http.NotFound(w, r)
}

func TestGenerateImageHandler(t *testing.T) {
	createdAt := time.Date(2026, 6, 7, 10, 0, 0, 0, time.UTC)
	backend := &fakeMediaBackend{
		image: mediaproviders.ImageResult{Items: []mediaproviders.MediaItem{{
			ID:        "img-1",
			Kind:      mediaproviders.KindImage,
			Provider:  "openai-image",
			Model:     "gpt-image-1",
			Prompt:    "a red kite",
			LocalURL:  "/api/media/files/img-1.png",
			CreatedAt: createdAt,
		}}},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/media/image/generate", strings.NewReader(`{"prompt":"a red kite"}`))
	rec := httptest.NewRecorder()

	GenerateImageHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if backend.req.Prompt != "a red kite" {
		t.Fatalf("prompt = %q, want %q", backend.req.Prompt, "a red kite")
	}
	var got mediaproviders.ImageResult
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(got.Items) != 1 || got.Items[0].LocalURL != "/api/media/files/img-1.png" {
		t.Fatalf("items = %#v", got.Items)
	}
}

func TestGenerateImageHandlerMapsMediaProviderErrors(t *testing.T) {
	backend := &fakeMediaBackend{
		err: mediaproviders.Error{Code: mediaproviders.ErrProviderNotConfigured, Message: "openai-image"},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/media/image/generate", strings.NewReader(`{"prompt":"a red kite"}`))
	rec := httptest.NewRecorder()

	GenerateImageHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
	var got mediaproviders.Error
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !errors.Is(backend.err, got) && got.Code != mediaproviders.ErrProviderNotConfigured {
		t.Fatalf("error = %#v", got)
	}
	if got.Message != "openai-image" {
		t.Fatalf("message = %q, want %q", got.Message, "openai-image")
	}
}
