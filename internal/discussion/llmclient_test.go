package discussion

import (
	"context"
	"os"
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
