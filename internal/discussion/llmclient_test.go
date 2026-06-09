package discussion

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestMultiLLMClient_Claude(t *testing.T) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		t.Skip("ANTHROPIC_API_KEY not set")
	}

	client := NewMultiLLMClient(map[string]config.Provider{
		"claude": {
			APIKey:       key,
			BaseURL:      "https://api.anthropic.com/v1",
			Protocol:     "anthropic",
			DefaultModel: "claude-haiku-4-5-20251001",
		},
	})

	resp, err := client.Chat(context.Background(), "claude", "claude-haiku-4-5-20251001", "You are helpful.", "Say hello in one word.", 50)
	if err != nil {
		t.Fatal(err)
	}
	if resp == "" {
		t.Fatal("expected non-empty response")
	}
	t.Logf("Response: %s", resp)
}

func TestChatReturnsParseErrorWithBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		_, _ = w.Write([]byte("this is not json"))
	}))
	defer srv.Close()

	client := NewMultiLLMClient(map[string]config.Provider{
		"p": {APIKey: "k", BaseURL: srv.URL, Protocol: "openai_chat_completions", DefaultModel: "m"},
	})
	_, err := client.Chat(context.Background(), "p", "m", "sys", "hi", 100)
	if err == nil {
		t.Fatal("expected parse error")
	}
	if !strings.Contains(err.Error(), "this is not json") {
		t.Errorf("error should include body snippet, got %v", err)
	}
}

func TestChatOpenAIStreamEmitsDeltas(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
			t.Fatalf("expected text/event-stream accept header, got %q", r.Header.Get("Accept"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"流式\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"输出\"}}]}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewMultiLLMClient(map[string]config.Provider{
		"p": {APIKey: "k", BaseURL: srv.URL, Protocol: "openai_chat_completions", DefaultModel: "m"},
	})
	var chunks []string
	full, err := client.ChatStream(context.Background(), "p", "m", "sys", "hi", 100, func(delta string) error {
		chunks = append(chunks, delta)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if full != "流式输出" {
		t.Fatalf("expected full streamed content, got %q", full)
	}
	if strings.Join(chunks, "") != "流式输出" || len(chunks) != 2 {
		t.Fatalf("unexpected chunks: %#v", chunks)
	}
}

func TestListModelsOpenAINormalizesCompletionBaseURL(t *testing.T) {
	var gotPath string
	var gotAccept string
	var gotContentType string
	var gotUserAgent string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAccept = r.Header.Get("Accept")
		gotContentType = r.Header.Get("Content-Type")
		gotUserAgent = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"model-a"},{"id":"model-b"}]}`))
	}))
	defer srv.Close()

	client := NewMultiLLMClient(map[string]config.Provider{
		"p": {
			APIKey:   "sk-test",
			BaseURL:  srv.URL + "/openai/v1/chat/completions",
			Protocol: "openai_chat_completions",
		},
	})
	models, err := client.ListModels(context.Background(), "p")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/openai/v1/models" {
		t.Fatalf("path=%q", gotPath)
	}
	if gotAccept != "application/json" {
		t.Fatalf("Accept=%q", gotAccept)
	}
	if gotContentType != "application/json" {
		t.Fatalf("Content-Type=%q", gotContentType)
	}
	if !strings.HasPrefix(gotUserAgent, "LazyTool/") {
		t.Fatalf("User-Agent=%q", gotUserAgent)
	}
	if len(models) != 2 || models[0] != "model-a" || models[1] != "model-b" {
		t.Fatalf("models=%#v", models)
	}
}
