package api

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func TestExecuteWorkflowLLMNodeUsesNodeProvider(t *testing.T) {
	llm := &discussionMockLLM{responses: []string{"hello from llm"}}
	server := &Server{llmClient: llm, cfg: &config.Config{}}

	out, err := server.executeWorkflowLLMNode(context.Background(), workflow.NodeExecuteRequest{
		Node: workflow.Node{ID: "node-llm", Type: workflow.NodeLLM},
		Input: map[string]any{
			"provider":   "openai",
			"model":      "gpt-4o",
			"system":     "be brief",
			"prompt":     "say hi",
			"max_tokens": "256",
		},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["text"] != "hello from llm" {
		t.Fatalf("expected text output, got %v", out["text"])
	}
	if out["provider"] != "openai" || out["model"] != "gpt-4o" {
		t.Fatalf("expected provider/model echoed, got %v/%v", out["provider"], out["model"])
	}
	if len(llm.calls) != 1 {
		t.Fatalf("expected one chat call, got %d", len(llm.calls))
	}
	call := llm.calls[0]
	if call.provider != "openai" || call.model != "gpt-4o" || call.maxTokens != 256 || call.system != "be brief" {
		t.Fatalf("unexpected call params: %#v", call)
	}
}

func TestExecuteWorkflowLLMNodeFallsBackToDefaultProvider(t *testing.T) {
	llm := &discussionMockLLM{responses: []string{"ok"}}
	server := &Server{
		llmClient: llm,
		cfg: &config.Config{
			Agent: config.AgentConfig{Provider: "openai", Model: "gpt-4o-mini"},
			Providers: map[string]config.Provider{
				"openai": {Kind: "text", APIKey: "secret", DefaultModel: "gpt-4o-mini"},
			},
		},
	}

	_, err := server.executeWorkflowLLMNode(context.Background(), workflow.NodeExecuteRequest{
		Node:  workflow.Node{ID: "node-llm", Type: workflow.NodeLLM},
		Input: map[string]any{"prompt": "hi"},
	}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(llm.calls) != 1 {
		t.Fatalf("expected one chat call, got %d", len(llm.calls))
	}
	if llm.calls[0].provider != "openai" || llm.calls[0].model != "gpt-4o-mini" {
		t.Fatalf("expected default provider/model, got %s/%s", llm.calls[0].provider, llm.calls[0].model)
	}
}

func TestExecuteWorkflowLLMNodeRequiresPrompt(t *testing.T) {
	server := &Server{llmClient: &discussionMockLLM{}, cfg: &config.Config{}}
	if _, err := server.executeWorkflowLLMNode(context.Background(), workflow.NodeExecuteRequest{
		Node:  workflow.Node{ID: "node-llm", Type: workflow.NodeLLM},
		Input: map[string]any{"provider": "openai"},
	}, nil); err == nil {
		t.Fatal("expected error when prompt is missing")
	}
}

func TestExecuteWorkflowLLMNodeRequiresProvider(t *testing.T) {
	server := &Server{llmClient: &discussionMockLLM{}, cfg: &config.Config{}}
	if _, err := server.executeWorkflowLLMNode(context.Background(), workflow.NodeExecuteRequest{
		Node:  workflow.Node{ID: "node-llm", Type: workflow.NodeLLM},
		Input: map[string]any{"prompt": "hi"},
	}, nil); err == nil {
		t.Fatal("expected error when no provider is available")
	}
}
