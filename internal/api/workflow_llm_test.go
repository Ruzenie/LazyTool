package api

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func TestParseWorkflowImages(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47}
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)
	dataURL := fmt.Sprintf("data:image/png;base64,%s", pngB64)

	tests := []struct {
		name    string
		config  map[string]any
		input   map[string]any
		want    int
		wantErr bool
	}{
		{
			name:   "data URL string array in config",
			config: map[string]any{"images": []any{dataURL}},
			want:   1,
		},
		{
			name:   "plain base64 string array",
			config: map[string]any{"images": []any{pngB64}},
			want:   1,
		},
		{
			name: "object with data and mime type",
			config: map[string]any{"images": []any{
				map[string]any{"data": pngB64, "mime_type": "image/jpeg"},
			}},
			want: 1,
		},
		{
			name:   "input overrides config",
			config: map[string]any{"images": []any{"bad-base64!!!"}},
			input:  map[string]any{"images": []any{dataURL}},
			want:   1,
		},
		{
			name:    "invalid base64 returns error",
			config:  map[string]any{"images": []any{"not-base64!!!"}},
			wantErr: true,
		},
		{
			name:   "no images returns empty",
			config: map[string]any{"prompt": "hello"},
			want:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := workflow.NodeExecuteRequest{
				Node: workflow.Node{
					Config: tt.config,
				},
				Input: tt.input,
			}
			imgs, err := parseWorkflowImages(req)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(imgs) != tt.want {
				t.Fatalf("expected %d images, got %d", tt.want, len(imgs))
			}
			if tt.want > 0 {
				if len(imgs[0].Data) == 0 {
					t.Fatalf("expected non-empty image data")
				}
			}
		})
	}
}

func TestParseWorkflowImageObjectMimeType(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47}
	pngB64 := base64.StdEncoding.EncodeToString(pngBytes)
	req := workflow.NodeExecuteRequest{
		Node: workflow.Node{
			Config: map[string]any{"images": []any{
				map[string]any{"data": pngB64, "mimeType": "image/webp"},
			}},
		},
	}
	imgs, err := parseWorkflowImages(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(imgs) != 1 {
		t.Fatalf("expected 1 image, got %d", len(imgs))
	}
	if imgs[0].MIMEType != "image/webp" {
		t.Fatalf("expected image/webp, got %s", imgs[0].MIMEType)
	}
}

type multimodalMockLLM struct {
	discussionMockLLM
	multimodal bool
}

func (m *multimodalMockLLM) ChatWithImages(ctx context.Context, provider, model, system, prompt string, maxTokens int, images []discussion.ImageContent) (string, error) {
	return fmt.Sprintf("multimodal:%d:%s", len(images), prompt), nil
}

func (m *multimodalMockLLM) IsMultimodal(provider string) bool {
	return m.multimodal
}

func TestExecuteWorkflowLLMNodeUsesChatWithImagesForMultimodalProvider(t *testing.T) {
	llm := &multimodalMockLLM{multimodal: true}
	s := &Server{llmClient: llm}
	req := workflow.NodeExecuteRequest{
		Node: workflow.Node{
			Config: map[string]any{
				"provider": "openai",
				"model":    "gpt-4o",
				"prompt":   "describe the image",
				"images": []any{
					"data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte{0x89, 0x50, 0x4E, 0x47}),
				},
			},
		},
	}
	out, err := s.executeWorkflowLLMNode(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, _ := out["text"].(string)
	if !strings.HasPrefix(got, "multimodal:1:") {
		t.Fatalf("expected multimodal image call, got %q", got)
	}
}

func TestExecuteWorkflowLLMNodeFallsBackToChatWithoutImages(t *testing.T) {
	llm := &multimodalMockLLM{
		discussionMockLLM: discussionMockLLM{responses: []string{"text-only answer"}},
		multimodal:        false,
	}
	s := &Server{llmClient: llm}
	req := workflow.NodeExecuteRequest{
		Node: workflow.Node{
			Config: map[string]any{
				"provider": "openai",
				"model":    "gpt-3.5",
				"prompt":   "hello",
			},
		},
	}
	out, err := s.executeWorkflowLLMNode(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["text"] != "text-only answer" {
		t.Fatalf("expected text-only answer, got %q", out["text"])
	}
}
