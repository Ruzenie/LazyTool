package discussion

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestChatWithImages_OpenAIChatCompletions(t *testing.T) {
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &reqBody)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"choices":[{"message":{"content":"hello image"}}]}`))
	}))
	defer server.Close()

	client := NewMultiLLMClient(map[string]config.Provider{
		"openai": {
			Kind:         "openai",
			APIKey:       "sk-test",
			BaseURL:      server.URL,
			DefaultModel: "gpt-4o",
			Protocol:     "openai_chat_completions",
			Multimodal:   true,
		},
	})

	resp, err := client.ChatWithImages(context.Background(), "openai", "", "", "describe", 100, []ImageContent{
		{MIMEType: "image/png", Data: []byte{0x89, 0x50, 0x4E, 0x47}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "hello image" {
		t.Fatalf("unexpected response: %q", resp)
	}

	messages, ok := reqBody["messages"].([]any)
	if !ok || len(messages) != 2 {
		t.Fatalf("expected 2 messages, got %#v", reqBody["messages"])
	}
	userMsg := messages[1].(map[string]any)
	content, ok := userMsg["content"].([]any)
	if !ok || len(content) != 2 {
		t.Fatalf("expected user content with text and image, got %#v", userMsg["content"])
	}
	imagePart := content[1].(map[string]any)
	if imagePart["type"] != "image_url" {
		t.Fatalf("expected image_url part, got %#v", imagePart)
	}
	imageURL := imagePart["image_url"].(map[string]any)["url"].(string)
	if !strings.HasPrefix(imageURL, "data:image/png;base64,") {
		t.Fatalf("expected data URL, got %q", imageURL)
	}
}

func TestChatWithImages_Anthropic(t *testing.T) {
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &reqBody)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"content":[{"text":"anthropic sees it"}]}`))
	}))
	defer server.Close()

	client := NewMultiLLMClient(map[string]config.Provider{
		"anthropic": {
			Kind:         "anthropic",
			APIKey:       "sk-test",
			BaseURL:      server.URL,
			DefaultModel: "claude-3-sonnet",
			Protocol:     "anthropic_messages",
			Multimodal:   true,
		},
	})

	resp, err := client.ChatWithImages(context.Background(), "anthropic", "", "sys", "prompt", 100, []ImageContent{
		{MIMEType: "image/jpeg", Data: []byte{0xFF, 0xD8}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "anthropic sees it" {
		t.Fatalf("unexpected response: %q", resp)
	}

	messages := reqBody["messages"].([]any)
	userMsg := messages[0].(map[string]any)
	content := userMsg["content"].([]any)
	if len(content) != 2 {
		t.Fatalf("expected 2 content parts, got %d", len(content))
	}
	imagePart := content[1].(map[string]any)
	if imagePart["type"] != "image" {
		t.Fatalf("expected image part, got %#v", imagePart)
	}
	source := imagePart["source"].(map[string]any)
	if source["media_type"] != "image/jpeg" {
		t.Fatalf("expected image/jpeg, got %v", source["media_type"])
	}
	if source["data"] != base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8}) {
		t.Fatalf("unexpected base64 data")
	}
}

func TestChatWithImages_Gemini(t *testing.T) {
	var reqBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		json.Unmarshal(data, &reqBody)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"gemini sees it"}]}}]}`))
	}))
	defer server.Close()

	client := NewMultiLLMClient(map[string]config.Provider{
		"gemini": {
			Kind:         "gemini",
			APIKey:       "api-key",
			BaseURL:      server.URL,
			DefaultModel: "gemini-pro-vision",
			Protocol:     "gemini_generate_content",
			Multimodal:   true,
		},
	})

	resp, err := client.ChatWithImages(context.Background(), "gemini", "", "sys", "prompt", 100, []ImageContent{
		{MIMEType: "image/png", Data: []byte{0x89, 0x50}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp != "gemini sees it" {
		t.Fatalf("unexpected response: %q", resp)
	}

	contents := reqBody["contents"].([]any)
	userContent := contents[0].(map[string]any)
	parts := userContent["parts"].([]any)
	if len(parts) != 2 {
		t.Fatalf("expected 2 parts, got %d", len(parts))
	}
	inline := parts[1].(map[string]any)["inlineData"].(map[string]any)
	if inline["mimeType"] != "image/png" {
		t.Fatalf("expected image/png, got %v", inline["mimeType"])
	}
}

func TestIsMultimodal(t *testing.T) {
	client := NewMultiLLMClient(map[string]config.Provider{
		"vision": {Multimodal: true},
		"text":   {Multimodal: false},
	})
	if !client.IsMultimodal("vision") {
		t.Fatalf("expected vision provider to be multimodal")
	}
	if client.IsMultimodal("text") {
		t.Fatalf("expected text provider not to be multimodal")
	}
	if client.IsMultimodal("missing") {
		t.Fatalf("expected unknown provider not to be multimodal")
	}
}
