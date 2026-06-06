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
	if provider.Kind != "text" {
		t.Fatalf("Kind = %q", provider.Kind)
	}
	if got := provider.Models; len(got) != 2 || got[0] != "model-a" || got[1] != "model-b" {
		t.Fatalf("Models = %#v", got)
	}
}

func TestProviderFromRequestValidatesProtocolByKind(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		protocol string
		wantKind string
		wantErr  string
	}{
		{
			name:     "image provider supports openai images",
			kind:     " image ",
			protocol: "openai_images",
			wantKind: "image",
		},
		{
			name:     "video provider supports runway video",
			kind:     "video",
			protocol: "runway_video",
			wantKind: "video",
		},
		{
			name:     "unsupported kind",
			kind:     "audio",
			protocol: "custom_http_json",
			wantErr:  "unsupported provider kind",
		},
		{
			name:     "text rejects image protocol",
			kind:     "text",
			protocol: "openai_images",
			wantErr:  "unsupported protocol",
		},
		{
			name:     "image rejects text protocol",
			kind:     "image",
			protocol: "openai_chat_completions",
			wantErr:  "unsupported protocol for provider kind",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			provider, err := ProviderFromRequest(UpsertRequest{
				Kind:         tc.kind,
				BaseURL:      "https://api.example.com/v1",
				DefaultModel: "model-a",
				Protocol:     tc.protocol,
			}, config.Provider{})
			if tc.wantErr != "" {
				if !errors.Is(err, ErrInvalidInput) {
					t.Fatalf("expected invalid input error, got %v", err)
				}
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if provider.Kind != tc.wantKind {
				t.Fatalf("Kind = %q, want %q", provider.Kind, tc.wantKind)
			}
			if provider.Protocol != tc.protocol {
				t.Fatalf("Protocol = %q, want %q", provider.Protocol, tc.protocol)
			}
		})
	}
}

func TestSupportedProtocolRemainsTextOnly(t *testing.T) {
	if !SupportedProtocol("openai_chat_completions") {
		t.Fatal("expected text protocol to be supported")
	}
	if SupportedProtocol("openai_images") {
		t.Fatal("image protocol should not be supported by text compatibility helper")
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
	if resp.Kind != "text" {
		t.Fatalf("Kind = %q", resp.Kind)
	}
}
