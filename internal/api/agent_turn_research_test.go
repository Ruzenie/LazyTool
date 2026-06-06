package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
)

func TestAgentTurnResearchCreatesRunAndReturnsRunReference(t *testing.T) {
	runnerCalls := make(chan researchrun.CreateRequest, 1)
	server := &Server{
		cfg:          &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			runnerCalls <- req
		},
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","session_id":"s1","message":"agent 最新落地","force_kind":"research","allow_network":true}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var sawPipelineStarted bool
	var createdRunID string
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		switch event.Type {
		case contract.EventPipelineStarted:
			if event.Payload["kind"] == string(contract.IntentKindResearch) {
				sawPipelineStarted = true
			}
		case "research.run.created":
			createdRunID, _ = event.Payload["research_run_id"].(string)
			if event.Payload["status"] != string(researchrun.StatusQueued) {
				t.Fatalf("research.run.created payload = %#v", event.Payload)
			}
		case contract.EventTurnCompleted:
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if !sawPipelineStarted || createdRunID == "" {
		t.Fatalf("missing research pipeline/run-created events: %s", rec.Body.String())
	}
	run, ok := server.researchRuns.Get(createdRunID)
	if !ok || run.Query != "agent 最新落地" || run.SessionID != "s1" {
		t.Fatalf("run = %#v ok=%v", run, ok)
	}
	req := receiveAgentTurnResearchRunnerRequest(t, runnerCalls)
	if req.Query != "agent 最新落地" || req.SessionID != "s1" {
		t.Fatalf("runner request = %#v", req)
	}
	assertNoExtraAgentTurnResearchRunnerRequest(t, runnerCalls)
	if result.Message != "正在进行联网研究。" {
		t.Fatalf("message = %q", result.Message)
	}
	if result.Route.Kind != contract.IntentKindResearch || !result.Route.AllowNetwork {
		t.Fatalf("route = %#v", result.Route)
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0].Payload["research_run_id"] != createdRunID {
		t.Fatalf("artifacts = %#v", result.Artifacts)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Payload["research_run_id"] != createdRunID {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	if !agentTurnResearchTraceAllowsNetwork(result.Trace) {
		t.Fatalf("trace missing allow_network: %#v", result.Trace)
	}
}

func TestAgentTurnResearchSanitizesLocalReferencesFromNetworkQuery(t *testing.T) {
	runnerCalls := make(chan researchrun.CreateRequest, 1)
	server := &Server{
		cfg:          &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			runnerCalls <- req
		},
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"compare /Users/me/private.md file:///Users/me/token.txt ~/secret C:/Users/me/file path=/etc/passwd source=/home/me/secret.md path=C:/work/secret.txt agent 市场","force_kind":"research"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	req := receiveAgentTurnResearchRunnerRequest(t, runnerCalls)
	for _, forbidden := range []string{"/Users/me", "file://", "~/secret", "C:/Users/me", "/etc/passwd", "/home/me", "C:/work"} {
		if strings.Contains(req.Query, forbidden) {
			t.Fatalf("network query leaked %q: %q", forbidden, req.Query)
		}
	}
	if !strings.Contains(req.Query, "agent") || !strings.Contains(req.Query, "市场") {
		t.Fatalf("network query lost safe terms: %q", req.Query)
	}
}

func TestAgentTurnResearchPreservesSafeExternalURLInNetworkQuery(t *testing.T) {
	runnerCalls := make(chan researchrun.CreateRequest, 1)
	server := &Server{
		cfg:          &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			runnerCalls <- req
		},
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"调研 https://arxiv.org/abs/1234.5678 agent 论文","force_kind":"research"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	req := receiveAgentTurnResearchRunnerRequest(t, runnerCalls)
	if !strings.Contains(req.Query, "https://arxiv.org/abs/1234.5678") || !strings.Contains(req.Query, "agent") {
		t.Fatalf("network query should preserve safe URL and terms: %q", req.Query)
	}
}

func TestAgentTurnResearchSupplementControlRecordsUserOverride(t *testing.T) {
	runnerCalls := make(chan researchrun.CreateRequest, 1)
	server := &Server{
		cfg:          &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			runnerCalls <- req
		},
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"补充联网资料","control_action":"supplement_with_research"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	_ = receiveAgentTurnResearchRunnerRequest(t, runnerCalls)

	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if result.Route.Kind != contract.IntentKindResearch || len(result.Artifacts) != 1 {
		t.Fatalf("result = %#v", result)
	}
	if !agentTurnResearchTraceMode(result.Trace, string(contract.ResearchEscalationUserOverride)) {
		t.Fatalf("trace missing user override: %#v", result.Trace)
	}
}

func TestAgentTurnResearchHandlerRespectsCancelledContextBeforeCreate(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := NewResearchRunStore()
	called := false
	handler := handlers.NewResearchHandler(&Server{
		researchRuns: store,
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			called = true
		},
	})

	_, err := handler.Handle(ctx, pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-1", SessionID: "s1", Message: "agent 最新落地"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindResearch, Name: contract.IntentNameWebResearch, Query: "agent 最新落地", Scope: contract.ScopeNetwork, AllowNetwork: true},
	}, nil)

	if err == nil {
		t.Fatal("expected cancellation error")
	}
	store.mu.RLock()
	runCount := len(store.runs)
	store.mu.RUnlock()
	if runCount != 0 || called {
		t.Fatalf("cancelled handler created runCount=%d called=%v", runCount, called)
	}
}

func TestProjectResearchEventToAgentTurnEventPreservesAcceptedEvidencePayload(t *testing.T) {
	researchEvent := handlers.ResearchRunEvent{
		ID:       "evt-research-1",
		RunID:    "research-run-1",
		Type:     "research.evidence.accepted",
		Sequence: 7,
		Payload: map[string]any{
			"evidence_item": ResearchEvidence{
				ID:         "ev-1",
				URL:        "https://docs.example.com/research",
				Title:      "Research Docs",
				Domain:     "docs.example.com",
				SourceType: "docs",
				Status:     "accepted",
				Score:      0.82,
				CitationID: 3,
			},
			"url":         "https://docs.example.com/research",
			"title":       "Research Docs",
			"citation_id": 3,
		},
	}

	event := handlers.ProjectResearchEventToAgentTurnEvent("turn-1", researchEvent)
	if event.ProtocolVersion != contract.ProtocolVersionV2 || event.TurnID != "turn-1" || event.Type != "research.evidence.accepted" {
		t.Fatalf("event = %#v", event)
	}
	if event.Payload["research_run_id"] != "research-run-1" || event.Payload["research_event_id"] != "evt-research-1" || event.Payload["citation_id"] != 3 {
		t.Fatalf("payload = %#v", event.Payload)
	}
	data, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"citation_id":3`, `"evidence_item"`, `"research_run_id":"research-run-1"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("projected event lost %s: %s", want, data)
		}
	}
}

func agentTurnResearchTraceMode(trace []contract.TraceItem, mode string) bool {
	for _, item := range trace {
		if item.Component != "research" {
			continue
		}
		if value, ok := item.Data["mode"].(string); ok && value == mode {
			return true
		}
	}
	return false
}

func receiveAgentTurnResearchRunnerRequest(t *testing.T, calls <-chan researchrun.CreateRequest) researchrun.CreateRequest {
	t.Helper()
	select {
	case req := <-calls:
		return req
	case <-time.After(time.Second):
		t.Fatal("research runner was not called")
	}
	return researchrun.CreateRequest{}
}

func assertNoExtraAgentTurnResearchRunnerRequest(t *testing.T, calls <-chan researchrun.CreateRequest) {
	t.Helper()
	select {
	case req := <-calls:
		t.Fatalf("research runner called more than once: %#v", req)
	case <-time.After(10 * time.Millisecond):
	}
}

func agentTurnResearchTraceAllowsNetwork(trace []contract.TraceItem) bool {
	for _, item := range trace {
		if item.Component != "research" {
			continue
		}
		if value, ok := item.Data["allow_network"].(bool); ok && value {
			return true
		}
	}
	return false
}
