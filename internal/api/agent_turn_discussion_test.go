package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

func newAgentTurnDiscussionServer(llm *discussionMockLLM) *Server {
	return &Server{
		cfg:                &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		discussionCfg:      DiscussionCfg{MaxRounds: 2, MaxTokensPerTurn: 100},
		discussionSessions: discussion.NewSessionStore(),
		llmClient:          llm,
	}
}

func TestAgentTurnDiscussionInitialRouteReturnsProposalWithoutSession(t *testing.T) {
	server := newAgentTurnDiscussionServer(nil)
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"turn_id":"turn-discussion-proposal",
		"message":"帮我讨论 agent 如何落地",
		"force_kind":"discussion"
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var sawProposalCreated bool
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == "discussion.proposal.created" {
			sawProposalCreated = true
			proposal := decodeEventPayload[contract.AgentProposal](t, event.Payload, "proposal")
			if proposal.ID != "turn-discussion-proposal-discussion-proposal" {
				t.Fatalf("proposal id = %q", proposal.ID)
			}
			if proposal.Payload["proposal_id"] != proposal.ID {
				t.Fatalf("event proposal payload = %#v", proposal.Payload)
			}
			if proposal.Payload["topic"] != "帮我讨论 agent 如何落地" || proposal.Payload["status"] != string(contract.DiscussionProposalCreated) {
				t.Fatalf("event proposal payload = %#v", proposal.Payload)
			}
		}
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if !sawProposalCreated {
		t.Fatalf("missing discussion.proposal.created event: %s", rec.Body.String())
	}
	if len(result.Proposals) != 1 {
		t.Fatalf("result proposals = %#v", result.Proposals)
	}
	proposal := result.Proposals[0]
	if proposal.Type != "discussion.start" || proposal.ID != "turn-discussion-proposal-discussion-proposal" || proposal.Title != "开始讨论" {
		t.Fatalf("result proposal = %#v", proposal)
	}
	if proposal.Payload["proposal_id"] != proposal.ID || proposal.Payload["status"] != string(contract.DiscussionProposalCreated) {
		t.Fatalf("result proposal payload = %#v", proposal.Payload)
	}
	if sessions := server.discussionStore().List(); len(sessions) != 0 {
		t.Fatalf("initial discussion route must not create sessions: %#v", sessions)
	}
}

func TestAgentTurnDiscussionControlActionCreatesSession(t *testing.T) {
	llm := &discussionMockLLM{
		providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
	}
	server := newAgentTurnDiscussionServer(llm)
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"turn_id":"turn-discussion-confirm",
		"message":"",
		"control_action":"start_discussion",
		"context":{
			"previous_route":{"kind":"discussion","name":"start_discussion_proposal","query":"Agent 落地方案","confidence":1},
			"params":{"proposal_id":"turn-discussion-proposal-discussion-proposal","topic":"Agent 落地方案","preset_id":"implementation_plan","max_rounds":2}
		}
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if result.Error != nil {
		t.Fatalf("result error = %#v body=%s", result.Error, rec.Body.String())
	}
	sessions := server.discussionStore().List()
	if len(sessions) != 1 {
		t.Fatalf("sessions = %#v", sessions)
	}
	session := sessions[0]
	if session.Topic != "Agent 落地方案" || session.PresetID != "implementation_plan" || session.MaxRounds != 2 {
		t.Fatalf("session = %#v", session)
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0].Type != "discussion.session" {
		t.Fatalf("artifacts = %#v", result.Artifacts)
	}
	payload := result.Artifacts[0].Payload
	if payload["session_id"] != session.ID || payload["proposal_id"] != "turn-discussion-proposal-discussion-proposal" || payload["status"] != string(contract.DiscussionSessionCreated) {
		t.Fatalf("artifact payload = %#v", payload)
	}
}

func TestAgentTurnDiscussionControlActionRejectsMissingTopicWithStructuredError(t *testing.T) {
	server := newAgentTurnDiscussionServer(nil)
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"turn_id":"turn-discussion-missing-topic",
		"message":"",
		"control_action":"start_discussion",
		"context":{"params":{"proposal_id":"proposal-1"}}
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if result.Error == nil || result.Error.Code != "discussion_start_invalid" {
		t.Fatalf("result error = %#v body=%s", result.Error, rec.Body.String())
	}
	if sessions := server.discussionStore().List(); len(sessions) != 0 {
		t.Fatalf("invalid start must not create sessions: %#v", sessions)
	}
}

func TestAgentTurnDiscussionCancelledBeforeConfirmationCreatesNoSession(t *testing.T) {
	server := newAgentTurnDiscussionServer(&discussionMockLLM{
		providers: []discussion.ProviderInfo{{Name: "openai", DefaultModel: "gpt-4o", Available: true}},
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := agentTurnDiscussionHandler{s: server}.Handle(ctx, pipeline.Turn{
		Request: contract.AgentTurnRequest{
			TurnID:        "turn-discussion-cancelled",
			Message:       "Agent 落地方案",
			ControlAction: contract.ControlStartDiscussion,
			Context: &contract.AgentTurnContext{Params: map[string]any{
				"proposal_id": "proposal-1",
				"topic":       "Agent 落地方案",
			}},
		},
		Route: contract.AgentRoute{Kind: contract.IntentKindDiscussion, Name: contract.IntentNameStartDiscussionProposal, Query: "Agent 落地方案"},
	}, nil)
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if sessions := server.discussionStore().List(); len(sessions) != 0 {
		t.Fatalf("cancelled confirmation must not create sessions: %#v", sessions)
	}
}
