package modelproviders

import (
	"errors"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestProviderFromRequestValidatesAndCleansModels(t *testing.T) {
	apiKey := " sk-test "
	provider, err := ProviderFromRequest(UpsertRequest{
		APIKey:       &apiKey,
		BaseURL:      " https://api.example.com/v1/ ",
		DefaultModel: " model-a ",
		Protocol:     "openai_chat_completions",
		Models:       []string{"model-a", " model-b ", "model-a", ""},
	}, config.Provider{})
	if err != nil {
		t.Fatal(err)
	}
	if provider.APIKey != "sk-test" {
		t.Fatalf("APIKey = %q", provider.APIKey)
	}
	if provider.BaseURL != "https://api.example.com/v1" {
		t.Fatalf("BaseURL = %q", provider.BaseURL)
	}
	if provider.DefaultModel != "model-a" {
		t.Fatalf("DefaultModel = %q", provider.DefaultModel)
	}
	if got := provider.Models; len(got) != 2 || got[0] != "model-a" || got[1] != "model-b" {
		t.Fatalf("Models = %#v", got)
	}
}

func TestProviderFromRequestReturnsInvalidInputError(t *testing.T) {
	_, err := ProviderFromRequest(UpsertRequest{
		BaseURL:      "https://api.example.com/v1",
		DefaultModel: "model-a",
		Protocol:     "unsupported",
	}, config.Provider{})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input error, got %v", err)
	}
	if err == nil || err.Error() != "unsupported protocol" {
		t.Fatalf("error = %v", err)
	}
}

func TestProviderResponseRedactsAPIKey(t *testing.T) {
	resp := ProviderResponse("openai", config.Provider{
		APIKey:       "sk-test",
		BaseURL:      "https://api.openai.com/v1",
		DefaultModel: "gpt-4o",
		Protocol:     "openai_chat_completions",
		Models:       []string{"gpt-4o"},
	})
	if resp.Name != "openai" || !resp.APIKeyConfigured || !resp.Available {
		t.Fatalf("response = %#v", resp)
	}
}
