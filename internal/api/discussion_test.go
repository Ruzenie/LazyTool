package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type discussionMockLLM struct {
	mu        sync.Mutex
	calls     []discussionLLMCall
	providers []discussion.ProviderInfo
	responses []string
	streams   [][]string
	block     <-chan struct{}
}

type discussionLLMCall struct {
	provider  string
	model     string
	system    string
	prompt    string
	maxTokens int
}

func (m *discussionMockLLM) Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error) {
	m.mu.Lock()
	m.calls = append(m.calls, discussionLLMCall{provider: provider, model: model, system: system, prompt: prompt, maxTokens: maxTokens})
	m.mu.Unlock()

	if m.block != nil {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-m.block:
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nextResponseLocked(system, prompt), nil
}

func (m *discussionMockLLM) ChatStream(ctx context.Context, provider, model, system, prompt string, maxTokens int, onDelta func(string) error) (string, error) {
	m.mu.Lock()
	m.calls = append(m.calls, discussionLLMCall{provider: provider, model: model, system: system, prompt: prompt, maxTokens: maxTokens})
	var chunks []string
	if len(m.streams) > 0 {
		chunks = append([]string(nil), m.streams[0]...)
		m.streams = m.streams[1:]
	}
	m.mu.Unlock()
	// Honor the block channel so tests can hold a round open mid-flight, matching
	// Chat's behavior (the round path prefers ChatStream when available).
	if m.block != nil {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-m.block:
		}
	}
	if len(chunks) == 0 {
		m.mu.Lock()
		response := m.nextResponseLocked(system, prompt)
		m.mu.Unlock()
		if strings.TrimSpace(response) != "" {
			if err := onDelta(response); err != nil {
				return response, err
			}
		}
		return response, nil
	}
	var full strings.Builder
	for _, chunk := range chunks {
		if err := ctx.Err(); err != nil {
			return full.String(), err
		}
		full.WriteString(chunk)
		if err := onDelta(chunk); err != nil {
			return full.String(), err
		}
	}
	return full.String(), nil
}

func (m *discussionMockLLM) nextResponseLocked(system, prompt string) string {
	if len(m.responses) > 0 {
		response := m.responses[0]
		m.responses = m.responses[1:]
		return response
	}
	if strings.Contains(system, "consensus") || strings.Contains(prompt, "consensus") {
		return "0.90"
	}
	return "mock response"
}

func (m *discussionMockLLM) ListProviders() []discussion.ProviderInfo {
	return append([]discussion.ProviderInfo(nil), m.providers...)
}

func (m *discussionMockLLM) ListModels(ctx context.Context, provider string) ([]string, error) {
	return nil, nil
}

func (m *discussionMockLLM) ChatWithImages(ctx context.Context, provider, model, system, prompt string, maxTokens int, images []discussion.ImageContent) (string, error) {
	return m.Chat(ctx, provider, model, system, prompt, maxTokens)
}

func (m *discussionMockLLM) IsMultimodal(provider string) bool {
	return false
}

func (m *discussionMockLLM) lastCalls() []discussionLLMCall {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]discussionLLMCall(nil), m.calls...)
}

func TestResolveDiscussionParticipantsKeepsManualParticipants(t *testing.T) {
	req := discussion.StartRequest{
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

func TestResolveDiscussionParticipantsFillsManualParticipantDefaults(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "ds", DefaultModel: "deepseek-v4-pro", Available: true},
		},
	}
	req := discussion.StartRequest{
		Participants: []discussion.Participant{
			{ID: "architecture_engineer", Name: "架构工程师", Role: "设计模块边界", System: "system"},
			{ID: "custom-risk", Name: "风险审查", Role: "反方质疑", Provider: "manual", Model: "model", System: "risk"},
		},
	}
	server := &Server{}

	participants, err := server.resolveDiscussionParticipants(req, llm)
	if err != nil {
		t.Fatal(err)
	}
	if participants[0].Provider != "ds" || participants[0].Model != "deepseek-v4-pro" {
		t.Fatalf("manual participant defaults not applied: %#v", participants[0])
	}
	if participants[1].Provider != "manual" || participants[1].Model != "model" {
		t.Fatalf("explicit manual provider/model should be preserved: %#v", participants[1])
	}
}

func TestResolveDiscussionParticipantsExpandsPresetWithProviderDefaults(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{llmClient: llm}
	req := discussion.StartRequest{PresetID: "technical_architecture"}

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
	req := discussion.StartRequest{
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

func TestResolveDiscussionParticipantsAppliesAgentModelOverrides(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
			{Name: "zdeepseek", DefaultModel: "deepseek-chat", Available: true},
		},
	}
	server := &Server{llmClient: llm}
	req := discussion.StartRequest{
		AgentIDs: []string{"requirements_analyst", "product_analyst"},
		AgentModels: map[string]discussion.AgentModelSelection{
			"requirements_analyst": {Provider: "zdeepseek", Model: "deepseek-reasoner"},
		},
	}

	participants, err := server.resolveDiscussionParticipants(req, llm)
	if err != nil {
		t.Fatal(err)
	}
	if len(participants) != 2 {
		t.Fatalf("expected 2 participants, got %d", len(participants))
	}
	if participants[0].ID != "requirements_analyst" || participants[0].Provider != "zdeepseek" || participants[0].Model != "deepseek-reasoner" {
		t.Fatalf("agent override not applied: %#v", participants[0])
	}
	if participants[1].ID != "product_analyst" || participants[1].Provider != "openai" || participants[1].Model != "gpt-4o" {
		t.Fatalf("default model should still apply to other agents: %#v", participants[1])
	}
}

func TestResolveDiscussionParticipantsRejectsAgentModelOverrideWithoutProvider(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := &Server{llmClient: llm}
	_, err := server.resolveDiscussionParticipants(discussion.StartRequest{
		AgentIDs: []string{"requirements_analyst"},
		AgentModels: map[string]discussion.AgentModelSelection{
			"requirements_analyst": {Model: "gpt-4o"},
		},
	}, llm)
	if err == nil {
		t.Fatal("expected agent model override without provider to be rejected")
	}
	if !strings.Contains(err.Error(), "provider is required when model is specified") {
		t.Fatalf("unexpected error: %v", err)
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
	_, err := server.resolveDiscussionParticipants(discussion.StartRequest{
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
	_, err := server.resolveDiscussionParticipants(discussion.StartRequest{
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
	req := discussion.StartRequest{PresetID: "implementation_plan"}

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
	req := discussion.StartRequest{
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
	_, err := server.resolveDiscussionParticipants(discussion.StartRequest{PresetID: "missing"}, nil)
	if err == nil {
		t.Fatal("expected unknown preset error")
	}
	if !strings.Contains(err.Error(), "unknown discussion preset") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDeleteDiscussionSessionRemovesSession(t *testing.T) {
	server := &Server{discussionSessions: discussion.NewSessionStore()}
	session := server.discussionStore().Save(discussion.DiscussionSession{
		ID:        "discussion-delete-me",
		Topic:     "temporary discussion",
		Stage:     discussion.StageDiscussion,
		Status:    discussion.StatusIdle,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/discussions/"+session.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE discussion status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if _, ok := server.discussionStore().Get(session.ID); ok {
		t.Fatal("deleted discussion still exists")
	}
}

func TestDeleteDiscussionSessionRemovesSearchDocument(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	source := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	server := &Server{discussionSessions: discussion.NewSessionStore(), searchStore: searchStore}
	session := server.discussionStore().Save(discussion.DiscussionSession{
		ID:        "discussion-indexed-delete",
		Topic:     "冒烟测试讨论",
		Stage:     discussion.StageDiscussion,
		Status:    discussion.StatusIdle,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	})
	document := search.Document{
		ID:          search.NewSourceID(search.SourceApp, "lazytool://discussions/"+session.ID, "讨论 冒烟测试讨论"),
		SourceID:    source.ID,
		URI:         "lazytool://discussions/" + session.ID,
		Title:       "讨论 冒烟测试讨论",
		ContentHash: "hash-discussion-delete",
		ModifiedAt:  time.Now(),
	}
	if err := searchStore.ReplaceDocument(context.Background(), document, []search.Chunk{{
		ID:         "chunk-discussion-delete",
		DocumentID: document.ID,
		Text:       "冒烟测试讨论内容",
	}}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/discussions/"+session.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE discussion status = %d, body = %s", rec.Code, rec.Body.String())
	}
	result, err := searchStore.Query(context.Background(), search.QueryRequest{Query: "冒烟测试讨论内容", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 0 {
		t.Fatalf("deleted discussion remained searchable: %#v", result.Hits)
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

	server.Router().ServeHTTP(rec, req)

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

func TestDiscussionRouterKeepsLegacyStreamRoute(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{
		MaxRounds:        1,
		MaxTokensPerTurn: 100,
		ConsensusThresh:  0.8,
	}, nil, "", llm)
	body := strings.NewReader(`{"topic":"设计系统 Agent 库","preset_id":"implementation_plan","max_rounds":1}`)
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/stream", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"type":"final"`) {
		t.Fatalf("legacy stream route was not handled by stream endpoint: %s", rec.Body.String())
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

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	output := rec.Body.String()
	if !strings.Contains(output, `"artifact_type":"plan"`) {
		t.Fatalf("response missing artifact type: %s", output)
	}
	if !strings.Contains(output, `"content_json"`) {
		t.Fatalf("response missing structured artifact content: %s", output)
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

func TestCreateDiscussionArtifactParsesStructuredJSON(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{`{"milestones":["后端持久化"],"tasks":[{"title":"实现 JSON store","goal":"重启恢复 session","validation":"go test ./internal/discussion/..."}],"dependencies":["session store"],"test_strategy":["持久化往返测试"],"rollback_points":["保留内存 store"]}`},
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
	body := strings.NewReader(`{"topic":"讨论室优化","artifact_type":"plan","summary":"方案"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/artifacts", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp discussion.ArtifactResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Content != "后端持久化" {
		t.Fatalf("expected summary content from structured json, got %q", resp.Content)
	}
	tasks, ok := resp.ContentJSON["tasks"].([]any)
	if !ok || len(tasks) != 1 {
		t.Fatalf("expected structured tasks, got %#v", resp.ContentJSON)
	}
}

func TestCreateDiscussionArtifactRejectsUnknownType(t *testing.T) {
	server := &Server{}
	body := strings.NewReader(`{"topic":"讨论室优化","artifact_type":"execute"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/artifacts", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
}

func TestCreateDiscussionSessionCanStartIdleFromPreset(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 2, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()

	body := strings.NewReader(`{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"max_rounds":2,
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions", body))

	if rec.Code != http.StatusCreated {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var session discussion.DiscussionSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.ID == "" || session.Topic != "讨论室优化" {
		t.Fatalf("session identity not returned: %#v", session)
	}
	if session.Stage != discussion.StageDiscussion || session.Status != discussion.StatusIdle {
		t.Fatalf("expected idle discussion session, got %s/%s", session.Stage, session.Status)
	}
	if len(session.Participants) != 4 {
		t.Fatalf("expected preset participants, got %d", len(session.Participants))
	}
	if session.Participants[0].ID == "" || session.Participants[0].Provider != "openai" || session.Participants[0].Model != "gpt-4o" {
		t.Fatalf("participants were not materialized with ids/provider/model: %#v", session.Participants[0])
	}
	if session.StreamURL == "" {
		t.Fatalf("session missing stream url: %#v", session)
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if messages, ok := raw["messages"].([]any); !ok || len(messages) != 0 {
		t.Fatalf("messages must be an empty array, got %#v", raw["messages"])
	}
	if artifacts, ok := raw["artifacts"].([]any); !ok || len(artifacts) != 0 {
		t.Fatalf("artifacts must be an empty array, got %#v", raw["artifacts"])
	}
}

func TestListDiscussionSessionsReturnsPersistedSessions(t *testing.T) {
	server := &Server{
		discussionCfg:      DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100},
		discussionSessions: discussion.NewSessionStore(),
		llmClient: &discussionMockLLM{
			providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
		},
	}
	server.discussionSessions.Save(discussion.DiscussionSession{
		ID:        "discussion-old",
		Topic:     "第一场",
		Stage:     discussion.StageDiscussion,
		Status:    discussion.StatusWaitingUser,
		CreatedAt: time.Now().Add(-time.Minute).UTC(),
		UpdatedAt: time.Now().Add(-time.Minute).UTC(),
	})
	server.discussionSessions.Save(discussion.DiscussionSession{
		ID:        "discussion-new",
		Topic:     "第二场",
		Stage:     discussion.StageDiscussion,
		Status:    discussion.StatusWaitingUser,
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	})
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/discussions", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var sessions []discussion.DiscussionSession
	if err := json.Unmarshal(rec.Body.Bytes(), &sessions); err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 || sessions[0].ID != "discussion-new" || sessions[1].ID != "discussion-old" {
		t.Fatalf("expected recent sessions first, got %#v", sessions)
	}
}

func TestListDiscussionSessionsIncludesCreatedSessions(t *testing.T) {
	server := &Server{
		discussionCfg:      DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100},
		discussionSessions: discussion.NewSessionStore(),
		llmClient: &discussionMockLLM{
			providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
		},
	}
	router := server.Router()
	first := createTestDiscussionSession(t, router, `{
		"topic":"第一场",
		"participants":[{"id":"requirements_analyst","name":"需求分析师","role":"澄清目标","system":"system"}],
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	second := createTestDiscussionSession(t, router, `{
		"topic":"第二场",
		"participants":[{"id":"architecture_engineer","name":"架构工程师","role":"设计方案","system":"system"}],
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/discussions", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var sessions []discussion.DiscussionSession
	if err := json.Unmarshal(rec.Body.Bytes(), &sessions); err != nil {
		t.Fatal(err)
	}
	if len(sessions) < 2 || sessions[0].ID != second.ID || sessions[1].ID != first.ID {
		t.Fatalf("expected recent sessions first, got %#v", sessions)
	}
}

func TestDiscussionSessionRunRoundStopsAtWaitingUser(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 3, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"max_rounds":3,
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stage-actions", strings.NewReader(`{
		"action":"run_round",
		"client_request_id":"round-1"
	}`)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var actionResp discussion.StageActionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &actionResp); err != nil {
		t.Fatal(err)
	}
	if actionResp.Stage != string(discussion.StageDiscussion) || actionResp.Status != string(discussion.StatusRunning) {
		t.Fatalf("expected discussion running response, got %#v", actionResp)
	}
	waitForDiscussionRunFinal(t, router, session.ID, actionResp.RunID)
	got := getTestDiscussionSession(t, router, session.ID)
	if got.Status != discussion.StatusWaitingUser || got.Stage != discussion.StageDiscussion {
		t.Fatalf("session did not stop for user confirmation: %s/%s", got.Stage, got.Status)
	}
	if got.SuggestedNextAction != "generate_solution" {
		t.Fatalf("expected generate_solution suggestion, got %q", got.SuggestedNextAction)
	}
	if len(got.Messages) != 4 {
		t.Fatalf("expected one message per implementation_plan participant, got %d", len(got.Messages))
	}
	if findTestArtifact(got, discussion.ArtifactWorkingNote) == nil {
		t.Fatalf("run_round should maintain a working note artifact: %#v", got.Artifacts)
	}
	if findTestArtifact(got, discussion.ArtifactSolutionDraft) != nil || findTestArtifact(got, discussion.ArtifactPlanDraft) != nil || findTestArtifact(got, discussion.ArtifactDispatchDraft) != nil {
		t.Fatalf("run_round should not auto-generate solution/plan/dispatch artifacts before confirmation: %#v", got.Artifacts)
	}
}

func TestDiscussionSessionRunRoundMaintainsWorkingNote(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
		responses: []string{
			"结论：先明确 MVP 边界。\n风险：全网搜索范围过大。\n待确认：先做垂直搜索吗？",
			"结论：采用 RAG 分层架构。\n约束：必须保留引用来源。\n下一步：后端评估 API。不要丢掉这个关键结论。",
			"结论：API 需要异步任务状态。\n风险：长请求会超时。",
			"结论：需要灰度与回滚。",
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"AI 搜索引擎",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	postStageAction(t, router, session.ID, "run_round", "round-note")

	got := getTestDiscussionSession(t, router, session.ID)
	note := findTestArtifact(got, discussion.ArtifactWorkingNote)
	if note == nil {
		t.Fatalf("expected working note artifact, got %#v", got.Artifacts)
	}
	if note.Content == "" || !strings.Contains(note.Content, "AI 搜索引擎") || !strings.Contains(note.Content, "RAG 分层架构") {
		t.Fatalf("working note did not retain important context: %q", note.Content)
	}
	if note.Version != len(got.Messages) {
		t.Fatalf("working note should update once per agent message, version=%d messages=%d", note.Version, len(got.Messages))
	}
	if len(note.SourceMessageIDs) != len(got.Messages) {
		t.Fatalf("working note should reference all source messages, got %#v", note.SourceMessageIDs)
	}
}

func TestSessionRoundPromptUsesWorkingNoteInsteadOfFullHistory(t *testing.T) {
	longMessage := strings.Repeat("很长的历史内容", 120)
	session := discussion.DiscussionSession{
		ID:    "discussion-1",
		Topic: "AI 搜索引擎",
		Participants: []discussion.Participant{
			{ID: "backend_engineer", Name: "后端工程师", Role: "API"},
		},
		Messages: []discussion.DiscussionMessage{
			{ID: "m1", SenderType: discussion.SenderAgent, SenderID: "requirements_analyst", Content: longMessage, Round: 1, Stage: discussion.StageDiscussion},
			{ID: "m2", SenderType: discussion.SenderAgent, SenderID: "architecture_engineer", Content: "保留这条最近短消息", Round: 1, Stage: discussion.StageDiscussion},
		},
		Artifacts: []discussion.DiscussionArtifact{
			{
				ID:      "discussion-1:working_note",
				Type:    discussion.ArtifactWorkingNote,
				Stage:   discussion.StageDiscussion,
				Status:  discussion.ArtifactReady,
				Content: "工作文档：当前共识是采用 RAG 分层架构，并保留引用来源。",
			},
		},
	}

	prompt := buildSessionRoundPrompt(session, session.Participants[0], 1)
	if !strings.Contains(prompt, "工作文档：当前共识是采用 RAG 分层架构") {
		t.Fatalf("prompt did not include working note: %s", prompt)
	}
	if strings.Contains(prompt, longMessage) {
		t.Fatalf("prompt should not include full long history when working note exists")
	}
	if !strings.Contains(prompt, "保留这条最近短消息") {
		t.Fatalf("prompt should keep recent compact source context: %s", prompt)
	}
}

func TestDiscussionStageActionReturnsBeforeRoundCompletes(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
		block: block,
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stage-actions", strings.NewReader(`{
			"action":"run_round",
			"client_request_id":"round-async"
		}`)))
		done <- rec
	}()

	var rec *httptest.ResponseRecorder
	select {
	case rec = <-done:
	case <-time.After(150 * time.Millisecond):
		t.Fatal("stage action blocked while waiting for LLM round to finish")
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var actionResp discussion.StageActionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &actionResp); err != nil {
		t.Fatal(err)
	}
	if actionResp.RunID == "" || actionResp.Status != string(discussion.StatusRunning) {
		t.Fatalf("expected running action response with run id, got %#v", actionResp)
	}

	got := getTestDiscussionSession(t, router, session.ID)
	if got.Status != discussion.StatusRunning || len(got.Messages) != 0 {
		t.Fatalf("expected running session before blocked model returns, got %s with %d messages", got.Status, len(got.Messages))
	}
}

func TestDiscussionSessionStreamEmitsMessageDeltas(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
		streams: [][]string{{"流式", "输出"}},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"participants":[{"id":"architecture_engineer","name":"架构工程师","role":"设计方案","system":"system"}],
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	action := postStageAction(t, router, session.ID, "run_round", "delta-round")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stream?run_id="+action.RunID, nil)
	ctx, cancel := context.WithTimeout(req.Context(), time.Second)
	defer cancel()
	router.ServeHTTP(rec, req.WithContext(ctx))
	output := rec.Body.String()
	if !strings.Contains(output, `"type":"message_start"`) || !strings.Contains(output, `"type":"message_delta"`) {
		t.Fatalf("stream missing message delta events: %s", output)
	}
	if !strings.Contains(output, `"message_text":"流式"`) || !strings.Contains(output, `"message_text":"输出"`) {
		t.Fatalf("stream missing expected delta chunks: %s", output)
	}
	got := getTestDiscussionSession(t, router, session.ID)
	if len(got.Messages) != 1 || got.Messages[0].Content != "流式输出" {
		t.Fatalf("session should persist full streamed message, got %#v", got.Messages)
	}
}

func TestDiscussionSessionStreamAssignsUniqueMessageIDsPerParticipant(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
		streams: [][]string{{"需求"}, {"架构"}},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"participants":[
			{"id":"requirements_analyst","name":"需求分析师","role":"澄清目标","system":"system"},
			{"id":"architecture_engineer","name":"架构工程师","role":"设计方案","system":"system"}
		],
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	postStageAction(t, router, session.ID, "run_round", "unique-stream-ids")

	got := getTestDiscussionSession(t, router, session.ID)
	if len(got.Messages) != 2 {
		t.Fatalf("expected two participant messages, got %#v", got.Messages)
	}
	wantIDs := []string{session.ID + "-msg-1", session.ID + "-msg-2"}
	for index, message := range got.Messages {
		if message.ID != wantIDs[index] {
			t.Fatalf("message %d id = %q, want %q; messages=%#v", index, message.ID, wantIDs[index], got.Messages)
		}
	}
	note := findTestArtifact(got, discussion.ArtifactWorkingNote)
	if note == nil {
		t.Fatal("expected working note artifact")
	}
	if strings.Join(note.SourceMessageIDs, ",") != strings.Join(wantIDs, ",") {
		t.Fatalf("working note source ids = %#v, want %#v", note.SourceMessageIDs, wantIDs)
	}
}

func TestDiscussionSessionStageActionsCreateArtifacts(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	postStageAction(t, router, session.ID, "run_round", "round-1")
	postStageAction(t, router, session.ID, "generate_solution", "solution-1")
	postStageAction(t, router, session.ID, "decompose_plan", "plan-1")
	postStageAction(t, router, session.ID, "draft_dispatch", "dispatch-1")

	got := getTestDiscussionSession(t, router, session.ID)
	if got.Stage != discussion.StageDispatch || got.Status != discussion.StatusWaitingUser {
		t.Fatalf("expected dispatch waiting_user, got %s/%s", got.Stage, got.Status)
	}
	wantTypes := []discussion.ArtifactType{discussion.ArtifactSolutionDraft, discussion.ArtifactPlanDraft, discussion.ArtifactDispatchDraft}
	for _, want := range wantTypes {
		artifact := findTestArtifact(got, want)
		if artifact == nil || artifact.Status != discussion.ArtifactReady || artifact.Version != 1 {
			t.Fatalf("artifact %s mismatch: %#v", want, artifact)
		}
		if artifact.Content == "" {
			t.Fatalf("artifact %s has empty content", want)
		}
	}
	if findTestArtifact(got, discussion.ArtifactWorkingNote) == nil {
		t.Fatalf("expected working note to remain available: %#v", got.Artifacts)
	}
}

func TestDiscussionSessionMessagesSupportMentionScopedRound(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"technical_architecture",
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/messages", strings.NewReader(`{
		"content":"@架构工程师 这个方案会不会太重？",
		"mode":"mention"
	}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var msgResp discussion.MessageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &msgResp); err != nil {
		t.Fatal(err)
	}
	if msgResp.Classification != "mention" || msgResp.SuggestedAction != "run_round" {
		t.Fatalf("unexpected message classification: %#v", msgResp)
	}
	if msgResp.Confidence < 0.8 {
		t.Fatalf("expected high mention confidence, got %f", msgResp.Confidence)
	}
	if len(msgResp.TargetAgentIDs) != 1 || msgResp.TargetAgentIDs[0] != "architecture_engineer" {
		t.Fatalf("expected architecture engineer target, got %#v", msgResp.TargetAgentIDs)
	}

	before := len(llm.lastCalls())
	postStageAction(t, router, session.ID, "run_round", "mention-round")
	after := llm.lastCalls()
	newCalls := after[before:]
	if len(newCalls) != 1 {
		t.Fatalf("expected mention to scope round to one agent, got %d calls", len(newCalls))
	}
	if !strings.Contains(newCalls[0].system, "架构工程师") {
		t.Fatalf("mention did not target architecture engineer: %q", newCalls[0].system)
	}
}

func TestDiscussionMessageClassificationDetectsStageCommands(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/messages", strings.NewReader(`{
		"content":"进入方案阶段，先总结一下",
		"mode":"auto"
	}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var msgResp discussion.MessageResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &msgResp); err != nil {
		t.Fatal(err)
	}
	if msgResp.Classification != "command" || msgResp.SuggestedAction != "generate_solution" {
		t.Fatalf("expected generate_solution command, got %#v", msgResp)
	}
	if !strings.Contains(msgResp.Reason, "方案") {
		t.Fatalf("classification reason should explain command cue: %#v", msgResp)
	}
}

func TestDiscussionStageActionsAreIdempotent(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	first := postStageAction(t, router, session.ID, "run_round", "same-request")
	callCount := len(llm.lastCalls())
	second := postStageAction(t, router, session.ID, "run_round", "same-request")
	if first.RunID == "" || first.RunID != second.RunID {
		t.Fatalf("expected idempotent run id replay, got %q and %q", first.RunID, second.RunID)
	}
	if len(llm.lastCalls()) != callCount {
		t.Fatalf("idempotent replay started duplicate LLM calls")
	}
}

func TestDiscussionStageActionRejectsConcurrentRun(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	_, err := server.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
		session.Status = discussion.StatusRunning
		session.ActiveRunID = "run-active"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stage-actions", strings.NewReader(`{
		"action":"generate_solution",
		"client_request_id":"blocked"
	}`)))

	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d body %s", rec.Code, rec.Body.String())
	}
}

func TestDiscussionSessionStreamReturnsSessionEvents(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{
			{Name: "openai", DefaultModel: "gpt-4o", Available: true},
		},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"讨论室优化",
		"preset_id":"implementation_plan",
		"stage_mode":"guided",
		"start_immediately":false
	}`)
	action := postStageAction(t, router, session.ID, "generate_solution", "solution-1")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stream?run_id="+action.RunID, nil)
	ctx, cancel := context.WithTimeout(req.Context(), time.Second)
	defer cancel()
	router.ServeHTTP(rec, req.WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	output := rec.Body.String()
	if !strings.Contains(output, `"type":"started"`) || !strings.Contains(output, `"type":"artifact_updated"`) || !strings.Contains(output, `"type":"final"`) {
		t.Fatalf("stream missing expected session events: %s", output)
	}
}

func createTestDiscussionSession(t *testing.T, router http.Handler, body string) discussion.DiscussionSession {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions", strings.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create session status %d body %s", rec.Code, rec.Body.String())
	}
	var session discussion.DiscussionSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func getTestDiscussionSession(t *testing.T, router http.Handler, id string) discussion.DiscussionSession {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/discussions/"+id, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("get session status %d body %s", rec.Code, rec.Body.String())
	}
	var session discussion.DiscussionSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func findTestArtifact(session discussion.DiscussionSession, artifactType discussion.ArtifactType) *discussion.DiscussionArtifact {
	for index := range session.Artifacts {
		if session.Artifacts[index].Type == artifactType {
			return &session.Artifacts[index]
		}
	}
	return nil
}

func postStageAction(t *testing.T, router http.Handler, id, action, clientRequestID string) discussion.StageActionResponse {
	t.Helper()
	body := `{"action":"` + action + `","client_request_id":"` + clientRequestID + `"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+id+"/stage-actions", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("stage action %s status %d body %s", action, rec.Code, rec.Body.String())
	}
	var resp discussion.StageActionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	waitForDiscussionRunFinal(t, router, id, resp.RunID)
	return resp
}

func waitForDiscussionRunFinal(t *testing.T, router http.Handler, id, runID string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/discussions/"+id+"/stream?run_id="+runID, nil)
		ctx, cancel := context.WithTimeout(req.Context(), 60*time.Millisecond)
		router.ServeHTTP(rec, req.WithContext(ctx))
		cancel()
		if rec.Code != http.StatusOK {
			t.Fatalf("stream status %d body %s", rec.Code, rec.Body.String())
		}
		for _, line := range strings.Split(rec.Body.String(), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var event discussion.DiscussionRunEvent
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatalf("decode stream event %q: %v", line, err)
			}
			if event.Type == "error" {
				t.Fatalf("run failed: %s", event.Text)
			}
			if event.Type == "final" {
				return
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for discussion run %s", runID)
}

func TestDiscussionRunRoundComputesConsensus(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 3, MaxTokensPerTurn: 100, ConsensusThresh: 0.8}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"共识评分",
		"participants":[
			{"id":"architecture_engineer","name":"架构工程师","role":"设计","system":"system","provider":"openai","model":"gpt-4o"},
			{"id":"qa_engineer","name":"测试工程师","role":"质量","system":"system","provider":"openai","model":"gpt-4o"}
		],
		"max_rounds":3,
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	postStageAction(t, router, session.ID, "run_round", "round-1")

	got := getTestDiscussionSession(t, router, session.ID)
	// The mock judge returns 0.90 for consensus prompts, meeting the 0.8
	// threshold. With two participants the round is scored (not the solo shortcut).
	if got.ConsensusScore < 0.89 || got.ConsensusScore > 0.91 {
		t.Fatalf("expected consensus score ~0.90 after round, got %v", got.ConsensusScore)
	}
	if !got.ConsensusReached {
		t.Fatalf("expected consensus reached at score %v with threshold 0.8", got.ConsensusScore)
	}
}

func TestDiscussionStageActionEnforcesMaxRounds(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 1, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"轮次上限",
		"participants":[{"id":"architecture_engineer","name":"架构工程师","role":"设计","system":"system"}],
		"max_rounds":1,
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	// First round consumes the single allowed round.
	postStageAction(t, router, session.ID, "run_round", "round-1")

	// Second round must be rejected: the background run fails and the session
	// ends in failed status with an error event (not another agent message).
	resp := postStageActionExpectingFailure(t, router, session.ID, "run_round", "round-2")
	if resp.Status != string(discussion.StatusRunning) {
		t.Fatalf("expected running response before failure, got %s", resp.Status)
	}
	got := getTestDiscussionSession(t, router, session.ID)
	if got.Status != discussion.StatusFailed {
		t.Fatalf("expected failed session after exceeding max rounds, got %s", got.Status)
	}
	if currentSessionRound(got) > 1 {
		t.Fatalf("expected no round beyond max, got round %d", currentSessionRound(got))
	}
}

// postStageActionExpectingFailure posts a stage action and waits until the
// background run ends in an error event, returning the initial action response.
func postStageActionExpectingFailure(t *testing.T, router http.Handler, id, action, clientRequestID string) discussion.StageActionResponse {
	t.Helper()
	body := `{"action":"` + action + `","client_request_id":"` + clientRequestID + `"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+id+"/stage-actions", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("stage action %s status %d body %s", action, rec.Code, rec.Body.String())
	}
	var resp discussion.StageActionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got := getTestDiscussionSession(t, router, id)
		if got.Status == discussion.StatusFailed {
			return resp
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for run %s to fail", resp.RunID)
	return resp
}

func TestPersistentStoreResetsRunningSessionOnLoad(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/sessions.json"
	store, err := discussion.NewPersistentSessionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	store.Save(discussion.DiscussionSession{ID: "s1", Status: discussion.StatusRunning, ActiveRunID: "run-x"})

	reloaded, err := discussion.NewPersistentSessionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.Get("s1")
	if !ok {
		t.Fatal("session not reloaded")
	}
	if got.Status != discussion.StatusWaitingUser || got.ActiveRunID != "" {
		t.Fatalf("expected running session reset on load, got status=%s activeRun=%q", got.Status, got.ActiveRunID)
	}
}

func TestDiscussionStageActionAtomicConcurrentRun(t *testing.T) {
	block := make(chan struct{})
	defer close(block)
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
		block:     block,
	}
	server := NewServer(nil, nil, nil, DiscussionCfg{MaxRounds: 5, MaxTokensPerTurn: 100}, nil, "", llm)
	router := server.Router()
	session := createTestDiscussionSession(t, router, `{
		"topic":"并发竞争",
		"participants":[{"id":"architecture_engineer","name":"架构工程师","role":"设计","system":"system"}],
		"max_rounds":5,
		"stage_mode":"guided",
		"start_immediately":false
	}`)

	// Fire two run_round requests concurrently against a fresh idle session.
	// Exactly one must win; the other must be rejected with 409. Without the
	// atomic check-and-set both could observe Idle and spawn duplicate runs.
	const n = 2
	codes := make(chan int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			body := fmt.Sprintf(`{"action":"run_round","client_request_id":"race-%d"}`, i)
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stage-actions", strings.NewReader(body)))
			codes <- rec.Code
		}(i)
	}
	wg.Wait()
	close(codes)

	ok, conflict := 0, 0
	for code := range codes {
		switch code {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		default:
			t.Fatalf("unexpected status %d", code)
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("expected exactly 1 ok and 1 conflict, got ok=%d conflict=%d", ok, conflict)
	}
}
