package api

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestLLMAgentQAResponseOmitsAppContextForGeneralQuestion(t *testing.T) {
	llm := &discussionMockLLM{responses: []string{"Agent 落地要先定义目标、工具和执行闭环。"}}
	server := testAgentLLMServer(llm)
	knowledge := []agentapi.KnowledgeItem{
		{Title: "应用控制", Content: "支持页面跳转、设置分类、刷新、讨论创建、托管会话启动、进程确认终止。"},
	}

	response, ok := server.llmAgentQAResponse(context.Background(), agentapi.ChatRequest{
		Message: "agent 如何落地",
	}, knowledge)
	if !ok {
		t.Fatal("expected qa response")
	}
	if strings.Contains(response.Message, "LazyTool") || strings.Contains(response.Message, "偷懒工具") {
		t.Fatalf("general QA response leaked app context: %q", response.Message)
	}
	calls := llm.lastCalls()
	if len(calls) != 1 {
		t.Fatalf("llm calls = %d, want 1", len(calls))
	}
	if strings.Contains(calls[0].system, "LazyTool") || strings.Contains(calls[0].system, "偷懒工具") {
		t.Fatalf("general QA system prompt should not mention app product: %q", calls[0].system)
	}
	if strings.Contains(calls[0].prompt, "当前应用知识") || strings.Contains(calls[0].prompt, "支持页面跳转") {
		t.Fatalf("general QA prompt should not include app knowledge: %q", calls[0].prompt)
	}
	if !strings.Contains(calls[0].prompt, "用户当前输入：agent 如何落地") {
		t.Fatalf("general QA prompt missing current input: %q", calls[0].prompt)
	}
}

func TestLLMAgentQAResponseKeepsAppContextWhenExplicitlyRequested(t *testing.T) {
	llm := &discussionMockLLM{responses: []string{"LazyTool 的规则模块用于配置条件和动作。"}}
	server := testAgentLLMServer(llm)
	knowledge := []agentapi.KnowledgeItem{
		{Title: "应用控制", Content: "支持页面跳转、设置分类、刷新、讨论创建、托管会话启动、进程确认终止。"},
	}

	_, ok := server.llmAgentQAResponse(context.Background(), agentapi.ChatRequest{
		Message: "LazyTool 的规则怎么用",
	}, knowledge)
	if !ok {
		t.Fatal("expected qa response")
	}
	calls := llm.lastCalls()
	if len(calls) != 1 {
		t.Fatalf("llm calls = %d, want 1", len(calls))
	}
	if !strings.Contains(calls[0].system, "LazyTool") {
		t.Fatalf("app QA system prompt should mention LazyTool: %q", calls[0].system)
	}
	if !strings.Contains(calls[0].prompt, "当前应用知识") || !strings.Contains(calls[0].prompt, "支持页面跳转") {
		t.Fatalf("app QA prompt should include app knowledge: %q", calls[0].prompt)
	}
}

func testAgentLLMServer(llm *discussionMockLLM) *Server {
	return &Server{
		llmClient: llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {
					APIKey:       "sk-test",
					BaseURL:      "https://api.deepseek.com",
					DefaultModel: "deepseek-chat",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
}
