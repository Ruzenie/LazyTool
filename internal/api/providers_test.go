package api

import (
	"context"
	"errors"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
)

func TestListProviderModelsRejectsNonTextProvider(t *testing.T) {
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"openai-image": {
					Kind:         "image",
					APIKey:       "sk-test",
					BaseURL:      "https://api.openai.com/v1",
					DefaultModel: "gpt-image-1",
					Protocol:     "openai_images",
				},
			},
		},
	}

	_, err := server.ListProviderModels(context.Background(), "openai-image")
	if !errors.Is(err, modelproviders.ErrInvalidInput) {
		t.Fatalf("expected invalid input, got %v", err)
	}
	if err == nil || err.Error() != "provider kind does not support model listing" {
		t.Fatalf("err=%v", err)
	}
}
