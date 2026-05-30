package api

import (
	"context"
	"encoding/json"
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
	responses []string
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
	if len(m.responses) > 0 {
		response := m.responses[0]
		m.responses = m.responses[1:]
		return response, nil
	}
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

	server.CreateDiscussionArtifact(rec, req)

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

	server.CreateDiscussionArtifact(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp DiscussionArtifactResponse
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

	server.CreateDiscussionArtifact(rec, req)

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
	var actionResp DiscussionStageActionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &actionResp); err != nil {
		t.Fatal(err)
	}
	if actionResp.Stage != string(discussion.StageDiscussion) || actionResp.Status != string(discussion.StatusWaitingUser) {
		t.Fatalf("expected discussion waiting_user, got %#v", actionResp)
	}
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
	if len(got.Artifacts) != 0 {
		t.Fatalf("run_round should not auto-generate artifacts before confirmation: %#v", got.Artifacts)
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
	if len(got.Artifacts) != 3 {
		t.Fatalf("expected three artifacts, got %#v", got.Artifacts)
	}
	wantTypes := []discussion.ArtifactType{discussion.ArtifactSolutionDraft, discussion.ArtifactPlanDraft, discussion.ArtifactDispatchDraft}
	for i, want := range wantTypes {
		if got.Artifacts[i].Type != want || got.Artifacts[i].Status != discussion.ArtifactReady || got.Artifacts[i].Version != 1 {
			t.Fatalf("artifact %d mismatch: %#v", i, got.Artifacts[i])
		}
		if got.Artifacts[i].Content == "" {
			t.Fatalf("artifact %d has empty content", i)
		}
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
	var msgResp DiscussionMessageResponse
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
	var msgResp DiscussionMessageResponse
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
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+session.ID+"/stream?run_id="+action.RunID, nil))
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

func postStageAction(t *testing.T, router http.Handler, id, action, clientRequestID string) DiscussionStageActionResponse {
	t.Helper()
	body := `{"action":"` + action + `","client_request_id":"` + clientRequestID + `"}`
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/discussions/"+id+"/stage-actions", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("stage action %s status %d body %s", action, rec.Code, rec.Body.String())
	}
	var resp DiscussionStageActionResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}
