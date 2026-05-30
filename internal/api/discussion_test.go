package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type discussionMockLLM struct {
	mu        sync.Mutex
	calls     []discussionLLMCall
	providers []discussion.ProviderInfo
}

type discussionLLMCall struct {
	provider string
	model    string
	system   string
	prompt   string
}

func (m *discussionMockLLM) Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls = append(m.calls, discussionLLMCall{provider: provider, model: model, system: system, prompt: prompt})
	if strings.Contains(system, "consensus") || strings.Contains(prompt, "consensus") {
		return "0.90", nil
	}
	return "mock response", nil
}

func (m *discussionMockLLM) ListProviders() []discussion.ProviderInfo {
	return append([]discussion.ProviderInfo(nil), m.providers...)
}

func (m *discussionMockLLM) ListModels(ctx context.Context, provider string) ([]string, error) {
	return nil, nil
}

func (m *discussionMockLLM) lastCalls() []discussionLLMCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]discussionLLMCall(nil), m.calls...)
}

func TestResolveDiscussionParticipantsKeepsManualParticipants(t *testing.T) {
	req := StartDiscussionRequest{
		Participants: []discussion.Participant{
			{Name: "Manual", Role: "custom", Provider: "manual-provider", Model: "manual-model", System: "manual system"},
		},
		PresetID: "technical_architecture",
	}
	server := &Server{}

	participants, err := server.resolveDiscussionParticipants(req, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(participants) != 1 || participants[0].Name != "Manual" {
		t.Fatalf("manual participants were not preserved: %#v", participants)
	}
}

func TestResolveDiscussionParticipantsExpandsPresetWithProviderDefaults(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{llmClient: llm}
	req := StartDiscussionRequest{PresetID: "technical_architecture"}

	participants, err := server.resolveDiscussionParticipants(req, llm)
	if err != nil {
		t.Fatal(err)
	}
	if len(participants) != 6 {
		t.Fatalf("expected 6 preset participants, got %d", len(participants))
	}
	if participants[0].Provider != "openai" || participants[0].Model != "gpt-4o" {
		t.Fatalf("provider/model not resolved: %#v", participants[0])
	}
	if !strings.Contains(participants[0].System, "输出契约") {
		t.Fatalf("system prompt did not include output contract: %q", participants[0].System)
	}
}

func TestResolveDiscussionParticipantsUsesRequestedProviderDefaultModel(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "claude", DefaultModel: "claude-sonnet", Available: true},
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{llmClient: llm}
	req := StartDiscussionRequest{
		PresetID: "implementation_plan",
		Provider: "openai",
	}

	participants, err := server.resolveDiscussionParticipants(req, llm)
	if err != nil {
		t.Fatal(err)
	}
	if participants[0].Provider != "openai" || participants[0].Model != "gpt-4o" {
		t.Fatalf("expected openai/gpt-4o, got %s/%s", participants[0].Provider, participants[0].Model)
	}
}

func TestResolveDiscussionParticipantsRejectsModelWithoutProvider(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "claude", DefaultModel: "claude-sonnet", Available: true},
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{}
	_, err := server.resolveDiscussionParticipants(StartDiscussionRequest{
		PresetID: "implementation_plan",
		Model:    "gpt-4o",
	}, llm)
	if err == nil {
		t.Fatal("expected model without provider to be rejected")
	}
	if !strings.Contains(err.Error(), "provider is required when model is specified") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveDiscussionParticipantsRejectsUnavailableProvider(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: false},
		},
	}
	server := &Server{}
	_, err := server.resolveDiscussionParticipants(StartDiscussionRequest{
		PresetID: "implementation_plan",
		Provider: "openai",
		Model:    "gpt-4o",
	}, llm)
	if err == nil {
		t.Fatal("expected unavailable provider to be rejected")
	}
	if !strings.Contains(err.Error(), "provider is not available") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveDiscussionParticipantsChoosesStableDefaultProvider(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
			{Name: "claude", DefaultModel: "claude-sonnet", Available: true},
		},
	}
	server := &Server{}
	req := StartDiscussionRequest{PresetID: "implementation_plan"}

	participants, err := server.resolveDiscussionParticipants(req, llm)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"openai", "claude"}
	sort.Strings(names)
	if participants[0].Provider != names[0] {
		t.Fatalf("expected stable alphabetical provider %q, got %q", names[0], participants[0].Provider)
	}
	if participants[0].Model != "claude-sonnet" {
		t.Fatalf("expected claude-sonnet model, got %q", participants[0].Model)
	}
}

func TestResolveDiscussionParticipantsAgentIDsOverridePreset(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{llmClient: llm}
	req := StartDiscussionRequest{
		PresetID: "technical_architecture",
		AgentIDs: []string{"risk_assessor", "test_engineer"},
	}

	participants, err := server.resolveDiscussionParticipants(req, llm)
	if err != nil {
		t.Fatal(err)
	}
	if len(participants) != 2 {
		t.Fatalf("expected 2 participants, got %d", len(participants))
	}
	if participants[0].Name != "风险评估员" || participants[1].Name != "测试工程师" {
		t.Fatalf("agent_ids did not override preset: %#v", participants)
	}
}

func TestResolveDiscussionParticipantsRejectsUnknownPreset(t *testing.T) {
	server := &Server{}
	_, err := server.resolveDiscussionParticipants(StartDiscussionRequest{PresetID: "missing"}, nil)
	if err == nil {
		t.Fatal("expected unknown preset error")
	}
	if !strings.Contains(err.Error(), "unknown discussion preset") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStreamDiscussionExpandsPreset(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{
		llmClient: llm,
		discussionCfg: DiscussionCfg{
			MaxRounds:        1,
			MaxTokensPerTurn: 100,
			ConsensusThresh:  0.8,
		},
	}
	body := strings.NewReader(`{"topic":"设计系统 Agent 库","preset_id":"implementation_plan","max_rounds":1}`)
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/stream", body)
	rec := httptest.NewRecorder()

	server.StreamDiscussion(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	output := rec.Body.String()
	if !strings.Contains(output, `"type":"message"`) {
		t.Fatalf("stream missing message event: %s", output)
	}
	if !strings.Contains(output, `"type":"final"`) {
		t.Fatalf("stream missing final event: %s", output)
	}
	calls := llm.lastCalls()
	if len(calls) < 4 {
		t.Fatalf("expected preset participants to call LLM, got %d calls", len(calls))
	}
	first := calls[0]
	if first.provider != "openai" || first.model != "gpt-4o" {
		t.Fatalf("provider/model not used in LLM call: %#v", first)
	}
	if !strings.Contains(first.system, "输出契约") {
		t.Fatalf("system prompt missing catalog contract: %q", first.system)
	}
}

func TestCreateDiscussionArtifactUsesSpecializedAgent(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{
		llmClient: llm,
		discussionCfg: DiscussionCfg{
			MaxTokensPerTurn: 512,
		},
	}
	body := strings.NewReader(`{
		"topic":"讨论室优化",
		"artifact_type":"plan",
		"summary":"方案：改造讨论室为方案指挥台",
		"plan_draft":"阶段一：实现指挥台",
		"messages":[{"participant":"架构工程师","content":"需要拆分阶段","round":1}]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/artifacts", body)
	rec := httptest.NewRecorder()

	server.CreateDiscussionArtifact(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	output := rec.Body.String()
	if !strings.Contains(output, `"artifact_type":"plan"`) {
		t.Fatalf("response missing artifact type: %s", output)
	}
	if !strings.Contains(output, `"content":"mock response"`) {
		t.Fatalf("response missing generated content: %s", output)
	}
	calls := llm.lastCalls()
	if len(calls) != 1 {
		t.Fatalf("expected one artifact LLM call, got %d", len(calls))
	}
	if calls[0].provider != "openai" || calls[0].model != "gpt-4o" {
		t.Fatalf("provider/model not used in artifact call: %#v", calls[0])
	}
	if !strings.Contains(calls[0].system, "计划拆解员") {
		t.Fatalf("artifact call did not use plan decomposer: %q", calls[0].system)
	}
	if !strings.Contains(calls[0].prompt, "讨论室优化") || !strings.Contains(calls[0].prompt, "需要拆分阶段") {
		t.Fatalf("artifact prompt missing discussion context: %q", calls[0].prompt)
	}
	if !strings.Contains(calls[0].prompt, "阶段一：实现指挥台") {
		t.Fatalf("artifact prompt missing plan draft: %q", calls[0].prompt)
	}
}

func TestCreateDiscussionArtifactRejectsUnknownType(t *testing.T) {
	server := &Server{}
	body := strings.NewReader(`{"topic":"讨论室优化","artifact_type":"execute"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/artifacts", body)
	rec := httptest.NewRecorder()

	server.CreateDiscussionArtifact(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}
