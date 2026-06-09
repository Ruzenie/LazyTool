package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestAgentTurnStreamEmitsV2Events(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"agent 如何落地"}`)
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sawRoute, sawDone bool
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var event contract.AgentTurnEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("decode event %q: %v", line, err)
		}
		if event.ProtocolVersion != contract.ProtocolVersionV2 {
			t.Fatalf("protocol version = %q", event.ProtocolVersion)
		}
		if event.Type == contract.EventRouteDecided {
			sawRoute = true
		}
		if event.Type == contract.EventTurnCompleted {
			sawDone = true
		}
	}
	if !sawRoute || !sawDone {
		t.Fatalf("sawRoute=%v sawDone=%v body=%s", sawRoute, sawDone, rec.Body.String())
	}
}

func TestAgentTurnStreamRejectsInvalidJSON(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAgentTurnStreamRejectsOversizedBody(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	body := `{"message":"` + strings.Repeat("x", 1<<20) + `"}`
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(body)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body_len=%d", rec.Code, rec.Body.Len())
	}
}

func TestAgentTurnStreamRejectsTrailingJSONTokens(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "garbage", body: `{"message":"ok"} garbage`},
		{name: "second object", body: `{"message":"ok"}{"message":"again"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
			rec := httptest.NewRecorder()
			server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(tt.body)))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestAgentTurnStreamRejectsBlankMessage(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{"protocol_version":"v2","message":"   "}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAgentTurnStreamRejectsBlankMessageWithUnknownControlAction(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{"protocol_version":"v2","message":"","control_action":"unknown"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAgentTurnStreamRejectsUnsupportedProtocolVersion(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{"protocol_version":"v1","message":"agent 如何落地"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAgentTurnStreamContentTypeIsNDJSON(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{"message":"agent 如何落地"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !bytes.Contains([]byte(got), []byte("application/x-ndjson")) {
		t.Fatalf("content-type=%q", got)
	}
}

func TestAgentTurnStreamDiscussionEmitsProposal(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"讨论 agent 如何落地","force_kind":"discussion"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var sawProposal bool
	var completedResult contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventDiscussionProposal {
			sawProposal = true
			proposal := decodeEventPayload[contract.AgentProposal](t, event.Payload, "proposal")
			if proposal.Type != "discussion.start" || proposal.ID == "" || proposal.Title == "" {
				t.Fatalf("proposal = %#v", proposal)
			}
		}
		if event.Type == contract.EventTurnCompleted {
			completedResult = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if !sawProposal {
		t.Fatalf("missing discussion proposal event: %s", rec.Body.String())
	}
	if len(completedResult.Proposals) != 1 {
		t.Fatalf("completed proposals = %#v", completedResult.Proposals)
	}
	if completedResult.Proposals[0].Type != "discussion.start" {
		t.Fatalf("completed proposal = %#v", completedResult.Proposals[0])
	}
}

func TestAgentTurnStreamWorkflowEmitsDraft(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"帮我生成一个打开飞书再总结待办的工作流","force_kind":"workflow"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var completedResult contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			completedResult = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if completedResult.Route.Kind != contract.IntentKindWorkflow {
		t.Fatalf("route = %#v", completedResult.Route)
	}
	if len(completedResult.Artifacts) != 1 || completedResult.Artifacts[0].Type != "workflow.draft" {
		t.Fatalf("artifacts = %#v", completedResult.Artifacts)
	}
	if len(completedResult.Proposals) != 1 || completedResult.Proposals[0].Type != "workflow.draft" {
		t.Fatalf("proposals = %#v", completedResult.Proposals)
	}
	payload := completedResult.Artifacts[0].Payload
	if payload["workflow"] == nil {
		t.Fatalf("payload missing workflow: %#v", payload)
	}
}

func decodeAgentTurnEvents(t *testing.T, body []byte) []contract.AgentTurnEvent {
	t.Helper()
	events := []contract.AgentTurnEvent{}
	scanner := bufio.NewScanner(bytes.NewReader(body))
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var event contract.AgentTurnEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("decode event %q: %v", line, err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan events: %v", err)
	}
	return events
}

func decodeEventPayload[T any](t *testing.T, payload map[string]any, key string) T {
	t.Helper()
	raw, ok := payload[key]
	if !ok {
		t.Fatalf("payload missing %q: %#v", key, payload)
	}
	body, err := json.Marshal(raw)
	if err != nil {
		t.Fatalf("encode payload %q: %v", key, err)
	}
	var decoded T
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode payload %q: %v", key, err)
	}
	return decoded
}
