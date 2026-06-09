package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
)

func TestListProviderModelsProbesImageProviderViaRealModelsEndpoint(t *testing.T) {
	var sawAuth bool
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			t.Fatalf("path=%q", r.URL.Path)
		}
		sawAuth = r.Header.Get("Authorization") == "Bearer sk-test"
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-image-real"}]}`))
	}))
	defer modelServer.Close()

	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"openai-image": {
					Kind:         "image",
					APIKey:       "sk-test",
					BaseURL:      modelServer.URL,
					DefaultModel: "gpt-image-1",
					Protocol:     "openai_images",
				},
			},
		},
	}

	models, err := server.ListProviderModels(context.Background(), "openai-image")
	if err != nil {
		t.Fatal(err)
	}
	if !sawAuth {
		t.Fatal("missing bearer auth header")
	}
	if len(models) != 1 || models[0] != "gpt-image-real" {
		t.Fatalf("models=%#v", models)
	}
}

func TestListProviderModelsProbesOpenAICompatibleImageEndpoint(t *testing.T) {
	var gotPath string
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-image-2"},{"id":"nano-banana"}]}`))
	}))
	defer modelServer.Close()

	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"rightcodes-image": {
					Kind:         "image",
					APIKey:       "sk-test",
					BaseURL:      modelServer.URL + "/draw/v1/chat/completions",
					DefaultModel: "gpt-image-2",
					Protocol:     "openai_chat_completions",
				},
			},
		},
	}

	models, err := server.ListProviderModels(context.Background(), "rightcodes-image")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/draw/v1/models" {
		t.Fatalf("path=%q", gotPath)
	}
	if len(models) != 2 || models[0] != "gpt-image-2" || models[1] != "nano-banana" {
		t.Fatalf("models=%#v", models)
	}
}

func TestProbeProviderModelsProbesOpenAICompatibleImageEndpoint(t *testing.T) {
	var gotPath string
	modelServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-image-2"}]}`))
	}))
	defer modelServer.Close()

	server := &Server{}
	models, err := server.ProbeProviderModels(context.Background(), modelproviders.ProbeModelsRequest{
		APIKey:   "sk-test",
		BaseURL:  modelServer.URL + "/draw/v1/chat/completions",
		Kind:     "image",
		Protocol: "openai_chat_completions",
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/draw/v1/models" {
		t.Fatalf("path=%q", gotPath)
	}
	if len(models) != 1 || models[0] != "gpt-image-2" {
		t.Fatalf("models=%#v", models)
	}
}

func TestProbeProviderModelsRejectsUnsupportedMediaProbeProtocol(t *testing.T) {
	server := &Server{}

	_, err := server.ProbeProviderModels(context.Background(), modelproviders.ProbeModelsRequest{
		APIKey:   "sk-test",
		BaseURL:  "https://api.dev.runwayml.com/v1",
		Kind:     "video",
		Protocol: "runway_video",
	})
	if !errors.Is(err, modelproviders.ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}
	if err == nil || err.Error() != "provider protocol does not support model probing; enter the model id manually" {
		t.Fatalf("err=%v", err)
	}
}
