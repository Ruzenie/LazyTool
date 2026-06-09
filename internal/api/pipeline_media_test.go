package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestAgentMediaPipelineGeneratesImageMedia(t *testing.T) {
	var gotPath string
	var gotAuth string
	var gotPrompt string
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"b64_json":"aW1hZ2UtYnl0ZXM="}]}`))
	}))
	defer imageServer.Close()

	server := &Server{cfg: &config.Config{
		Providers: map[string]config.Provider{
			"openai-image": {
				Kind:     "image",
				APIKey:   "sk-test",
				BaseURL:  imageServer.URL,
				Protocol: "openai_images",
			},
		},
		Media: config.MediaConfig{
			Image: config.MediaProviderConfig{Provider: "openai-image", Model: "gpt-image-1"},
		},
	}}

	response := server.runAgentMediaPipeline(
		context.Background(),
		AgentRoute{Intent: AgentIntentMedia, Query: "生成一张小狗的照片"},
		agentapi.ChatRequest{Message: "生成一张小狗的照片"},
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
}
