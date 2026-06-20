package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestAgentMediaPipelineGeneratesImageMedia(t *testing.T) {
	var gotPath string
	var gotAuth string
	var gotPrompt string
	originalClient := imageGenerationHTTPClient
	imageGenerationHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		var body struct {
			Model  string `json:"model"`
			Prompt string `json:"prompt"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		gotPrompt = body.Prompt
		if body.Model != "gpt-image-1" {
			t.Fatalf("model = %q", body.Model)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"b64_json":"aW1hZ2UtYnl0ZXM="}]}`)),
			Request:    r,
		}, nil
	})}
	defer func() { imageGenerationHTTPClient = originalClient }()

	dataDir := t.TempDir()
	assetStore, err := assets.NewStore(filepath.Join(dataDir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer assetStore.Close()
	server := &Server{cfg: &config.Config{
		Providers: map[string]config.Provider{
			"openai-image": {
				Kind:     "image",
				APIKey:   "sk-test",
				BaseURL:  "https://image-provider.test",
				Protocol: "openai_images",
			},
		},
		Media: config.MediaConfig{
			Image: config.MediaProviderConfig{Provider: "openai-image", Model: "gpt-image-1"},
		},
	}, assetService: assets.NewService(assetStore, assets.Options{DataDir: dataDir})}

	response := server.runAgentMediaPipeline(
		context.Background(),
		AgentRoute{Intent: AgentIntentMedia, Query: "生成一张小狗的照片"},
		agentapi.ChatRequest{SessionID: "session-1", Message: "生成一张小狗的照片"},
	)

	if gotPath != "/v1/images/generations" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("auth header = %q", gotAuth)
	}
	if gotPrompt != "小狗的照片" {
		t.Fatalf("prompt = %q", gotPrompt)
	}
	if response.Pipeline != string(AgentIntentMedia) {
		t.Fatalf("pipeline = %q", response.Pipeline)
	}
	if response.Provider != "openai-image" {
		t.Fatalf("provider = %q", response.Provider)
	}
	if len(response.Media) != 1 {
		t.Fatalf("media count = %d", len(response.Media))
	}
	if response.Media[0].Kind != search.MediaImage || response.Media[0].Base64Data != "aW1hZ2UtYnl0ZXM=" {
		t.Fatalf("media = %#v", response.Media[0])
	}
	if response.Media[0].CaptureStatus != "stored" || response.Media[0].AssetID == "" {
		t.Fatalf("media capture = %#v", response.Media[0])
	}
	detail, err := assetStore.GetAsset(response.Media[0].AssetID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.OriginType != assets.OriginTypeMedia {
		t.Fatalf("asset origin = %#v", detail.Asset)
	}
	if detail.Metadata["prompt"] != "小狗的照片" || detail.Metadata["session_id"] != "session-1" {
		t.Fatalf("metadata = %#v", detail.Metadata)
	}
}

func TestAgentMediaPipelineStoresTemporaryImageURLAsLocalFile(t *testing.T) {
	var temporaryURL string
	temporaryImageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/generated.png" {
			t.Fatalf("unexpected temporary image request path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("temporary-image-bytes"))
	}))
	defer temporaryImageServer.Close()
	originalClient := imageGenerationHTTPClient
	imageGenerationHTTPClient = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/images/generations" {
			t.Fatalf("unexpected image generation request path %q", r.URL.Path)
		}
		temporaryURL = temporaryImageServer.URL + "/generated.png"
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"data":[{"url":"` + temporaryURL + `"}]}`)),
			Request:    r,
		}, nil
	})}
	defer func() { imageGenerationHTTPClient = originalClient }()

	dataDir := t.TempDir()
	assetStore, err := assets.NewStore(filepath.Join(dataDir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer assetStore.Close()
	server := &Server{cfg: &config.Config{
		Providers: map[string]config.Provider{
			"openai-image": {
				Kind:     "image",
				APIKey:   "sk-test",
				BaseURL:  "https://image-provider.test",
				Protocol: "openai_images",
			},
		},
		Media: config.MediaConfig{
			Image: config.MediaProviderConfig{Provider: "openai-image", Model: "gpt-image-1"},
		},
	}, assetService: assets.NewService(assetStore, assets.Options{DataDir: dataDir})}

	response := server.runAgentMediaPipeline(
		context.Background(),
		AgentRoute{Intent: AgentIntentMedia, Query: "临时 URL 图片"},
		agentapi.ChatRequest{SessionID: "session-url", Message: "生成一张图"},
	)

	if len(response.Media) != 1 {
		t.Fatalf("media count = %d", len(response.Media))
	}
	if response.Media[0].MediaURL == temporaryURL || !strings.HasPrefix(response.Media[0].MediaURL, "file://") {
		t.Fatalf("media URL should be local file URI, got %#v", response.Media[0])
	}
	if response.Media[0].AssetID == "" || response.Media[0].CaptureStatus != "stored" {
		t.Fatalf("capture = %#v", response.Media[0])
	}
	detail, err := assetStore.GetAsset(response.Media[0].AssetID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(detail.Asset.ManagedPath); err != nil || string(got) != "temporary-image-bytes" {
		t.Fatalf("managed bytes = %q err=%v", string(got), err)
	}
	if detail.Metadata["source_url"] != temporaryURL {
		t.Fatalf("metadata = %#v", detail.Metadata)
	}
}

func TestImageGenerationHTTPClientHasTimeout(t *testing.T) {
	if imageGenerationHTTPClient == nil {
		t.Fatal("image generation HTTP client is nil")
	}
	if imageGenerationHTTPClient.Timeout < 5*time.Second {
		t.Fatalf("image generation HTTP timeout is too small or disabled: %s", imageGenerationHTTPClient.Timeout)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestAgentMediaPipelinePreservesMediaWhenCaptureUnavailable(t *testing.T) {
	server := &Server{}
	media := []search.MediaResult{{
		ID:         "media-1",
		Kind:       search.MediaImage,
		Title:      "生成图片",
		Base64Data: "aW1hZ2U=",
		MIMEType:   "image/png",
	}}

	captured := server.captureGeneratedMedia(context.Background(), media, agentapi.ChatRequest{Message: "生成图片"}, "生成图片")

	if len(captured) != 1 || captured[0].Base64Data == "" {
		t.Fatalf("captured media = %#v", captured)
	}
	if captured[0].CaptureStatus != "skipped" || captured[0].CaptureError == "" {
		t.Fatalf("capture status = %#v", captured[0])
	}
}
