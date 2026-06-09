package api

import (
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestUpdateMediaConfigRequiresMatchingProviderKind(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {
					Kind:         "text",
					APIKey:       "sk-test",
					BaseURL:      "https://api.deepseek.com",
					DefaultModel: "deepseek-chat",
					Protocol:     "openai_chat_completions",
				},
			},
		},
		cfgPath: cfgPath,
	}

	_, err := server.UpdateMediaConfigSnapshot(config.MediaConfig{
		Image: config.MediaProviderConfig{Provider: "deepseek", Model: "deepseek-chat"},
	})
	if err == nil || err.Error() != "image provider kind mismatch" {
		t.Fatalf("err=%v", err)
	}
}
