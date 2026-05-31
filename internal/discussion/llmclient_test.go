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
