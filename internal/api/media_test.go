package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/mediaproviders"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type fakeMediaService struct {
	imageReq mediaproviders.ImageRequest
	videoReq mediaproviders.VideoRequest
	taskID   string
	image    mediaproviders.ImageResult
	task     mediaproviders.MediaTask
}

func (s *fakeMediaService) GenerateImage(ctx context.Context, req mediaproviders.ImageRequest) (mediaproviders.ImageResult, error) {
	s.imageReq = req
	return s.image, nil
}

func (s *fakeMediaService) StartVideo(ctx context.Context, req mediaproviders.VideoRequest) (mediaproviders.MediaTask, error) {
	s.videoReq = req
	return s.task, nil
}

func (s *fakeMediaService) GetTask(ctx context.Context, id string) (mediaproviders.MediaTask, error) {
	s.taskID = id
	return s.task, nil
}

func TestMediaServerMethodsUseMediaService(t *testing.T) {
	service := &fakeMediaService{
		image: mediaproviders.ImageResult{Items: []mediaproviders.MediaItem{{ID: "img-1"}}},
		task:  mediaproviders.MediaTask{ID: "task-1", Kind: mediaproviders.KindVideo, Status: mediaproviders.TaskStatusQueued},
	}
	server := &Server{mediaService: service}

	image, err := server.GenerateImage(context.Background(), mediaproviders.ImageRequest{Prompt: "a red kite"})
	if err != nil {
		t.Fatalf("GenerateImage returned error: %v", err)
	}
	if service.imageReq.Prompt != "a red kite" || len(image.Items) != 1 {
		t.Fatalf("GenerateImage result=%#v req=%#v", image, service.imageReq)
	}

	task, err := server.StartVideo(context.Background(), mediaproviders.VideoRequest{Prompt: "city lights"})
	if err != nil {
		t.Fatalf("StartVideo returned error: %v", err)
	}
	if service.videoReq.Prompt != "city lights" || task.ID != "task-1" {
		t.Fatalf("StartVideo result=%#v req=%#v", task, service.videoReq)
	}

	got, err := server.GetMediaTask(context.Background(), "task-1")
	if err != nil {
		t.Fatalf("GetMediaTask returned error: %v", err)
	}
	if service.taskID != "task-1" || got.ID != "task-1" {
		t.Fatalf("GetMediaTask result=%#v taskID=%q", got, service.taskID)
	}
}

func TestServerMediaToolProviderPassesAdvancedMediaParams(t *testing.T) {
	service := &fakeMediaService{
		image: mediaproviders.ImageResult{Items: []mediaproviders.MediaItem{{ID: "img-1", Kind: mediaproviders.KindImage}}},
		task:  mediaproviders.MediaTask{ID: "task-1", Kind: mediaproviders.KindVideo, Status: mediaproviders.TaskStatusQueued},
	}
	server := &Server{mediaService: service}
	provider := serverMediaToolProvider{s: server}

	_, err := provider.GenerateImage(context.Background(), tools.MediaImageRequest{
		Prompt:   "a quiet workbench",
		Provider: "openai-image",
		Model:    "gpt-image-1",
		Size:     "1024x1024",
		Count:    2,
		Options:  map[string]any{"quality": "high"},
	})
	if err != nil {
		t.Fatalf("GenerateImage returned error: %v", err)
	}
	assertRequestJSONField(t, service.imageReq, "count", float64(2))
	assertRequestJSONOption(t, service.imageReq, "quality", "high")

	_, err = provider.StartVideo(context.Background(), tools.MediaVideoRequest{
		Prompt:          "camera pans across a desk",
		Provider:        "runway",
		Model:           "gen4_turbo",
		DurationSeconds: 8,
		AspectRatio:     "16:9",
		Options:         map[string]any{"fps": float64(24)},
	})
	if err != nil {
		t.Fatalf("StartVideo returned error: %v", err)
	}
	assertRequestJSONOption(t, service.videoReq, "fps", float64(24))
}

func TestProviderMutationsRebuildMediaService(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := &config.Config{
		Server: config.ServerConfig{DataDir: dir},
		Providers: map[string]config.Provider{
			"image-main": {
				Kind:         "image",
				APIKey:       "sk-old",
				BaseURL:      "https://example-old.invalid",
				DefaultModel: "image-old",
				Protocol:     "custom_http_json",
				Models:       []string{"image-old"},
			},
		},
		Media: config.MediaConfig{
			Image: config.MediaProviderConfig{Provider: "image-main", Model: "image-old"},
		},
	}
	if err := config.Save(cfgPath, cfg); err != nil {
		t.Fatalf("save config: %v", err)
	}

	var backendBody map[string]any
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk-new" {
			t.Fatalf("Authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&backendBody); err != nil {
			t.Fatal(err)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString([]byte("png"))}},
		})
	}))
	defer backend.Close()

	server := NewServer(nil, nil, nil, DiscussionCfg{}, cfg, cfgPath, nil)
	initial := server.mediaService
	if initial == nil {
		t.Fatal("media service was not initialized")
	}

	apiKey := "sk-new"
	_, err := server.UpsertProviderConfig("image-main", modelproviders.UpsertRequest{
		Kind:         "image",
		APIKey:       &apiKey,
		BaseURL:      backend.URL,
		DefaultModel: "image-new",
		Protocol:     "custom_http_json",
		Models:       []string{"image-new"},
	})
	if err != nil {
		t.Fatalf("upsert provider: %v", err)
	}
	updated := server.mediaService
	if updated == initial {
		t.Fatal("media service was not rebuilt after provider update")
	}
	result, err := server.GenerateImage(context.Background(), mediaproviders.ImageRequest{
		Prompt:   "fresh provider",
		Provider: "image-main",
		Model:    "image-new",
	})
	if err != nil {
		t.Fatalf("GenerateImage after provider update returned error: %v", err)
	}
	if len(result.Items) != 1 {
		t.Fatalf("image result items = %d, want 1", len(result.Items))
	}
	if backendBody["model"] != "image-new" || backendBody["prompt"] != "fresh provider" {
		t.Fatalf("backend body = %#v", backendBody)
	}

	deleted, err := server.DeleteProviderConfig("image-main")
	if err != nil {
		t.Fatalf("delete provider: %v", err)
	}
	if !deleted {
		t.Fatal("provider was not deleted")
	}
	if server.mediaService == updated {
		t.Fatal("media service was not rebuilt after provider delete")
	}
	_, err = server.GenerateImage(context.Background(), mediaproviders.ImageRequest{
		Prompt:   "deleted provider",
		Provider: "image-main",
		Model:    "image-new",
	})
	var mediaErr mediaproviders.Error
	if !errors.As(err, &mediaErr) || mediaErr.Code != mediaproviders.ErrProviderNotConfigured {
		t.Fatalf("GenerateImage after provider delete error = %v, want %s", err, mediaproviders.ErrProviderNotConfigured)
	}
}

func TestServeMediaFileUsesBaseNameUnderOutputDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "safe.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write safe file: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	server := &Server{cfg: &config.Config{Media: config.MediaConfig{OutputDir: dir}}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/media/files/../safe.txt", nil)
	server.ServeMediaFile(rec, req, "../safe.txt")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "ok")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/media/files/"+filepath.Base(outside), nil)
	server.ServeMediaFile(rec, req, outside)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("outside status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func assertRequestJSONField(t *testing.T, req any, key string, want any) {
	t.Helper()
	fields := requestJSONFields(t, req)
	if got := fields[key]; got != want {
		t.Fatalf("%s = %#v, want %#v; fields=%#v", key, got, want, fields)
	}
}

func assertRequestJSONOption(t *testing.T, req any, key string, want any) {
	t.Helper()
	fields := requestJSONFields(t, req)
	options, ok := fields["options"].(map[string]any)
	if !ok {
		t.Fatalf("options = %#v, want map containing %q", fields["options"], key)
	}
	if got := options[key]; got != want {
		t.Fatalf("options[%q] = %#v, want %#v; options=%#v", key, got, want, options)
	}
}

func requestJSONFields(t *testing.T, req any) map[string]any {
	t.Helper()
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	return fields
}
