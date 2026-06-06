package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

type fakeAgentTurnRunner struct {
	request contract.AgentTurnRequest
	calls   int
}

func (r *fakeAgentTurnRunner) RunAgentTurn(ctx context.Context, req contract.AgentTurnRequest, emit func(contract.AgentTurnEvent)) (contract.AgentTurnResult, error) {
	r.calls++
	r.request = req
	if emit != nil {
		emit(contract.AgentTurnEvent{Type: contract.EventTurnCompleted, Payload: map[string]any{"ok": true}})
	}
	return contract.AgentTurnResult{Message: "ok"}, nil
}

func TestAgentTurnStreamHandlerTrimsAndStreamsEvents(t *testing.T) {
	runner := &fakeAgentTurnRunner{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{"protocol_version":"v2","message":"  agent 如何落地  ","control_action":" retry_pipeline "}`))

	AgentTurnStreamHandler(runner)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "application/x-ndjson") {
		t.Fatalf("content-type=%q", got)
	}
	if runner.calls != 1 {
		t.Fatalf("runner calls=%d", runner.calls)
	}
	if runner.request.Message != "agent 如何落地" {
		t.Fatalf("message=%q", runner.request.Message)
	}
	if runner.request.ControlAction != contract.ControlRetryPipeline {
		t.Fatalf("control_action=%q", runner.request.ControlAction)
	}
	var event contract.AgentTurnEvent
	if err := json.Unmarshal(bytes.TrimSpace(rec.Body.Bytes()), &event); err != nil {
		t.Fatalf("decode event: %v body=%s", err, rec.Body.String())
	}
	if event.Type != contract.EventTurnCompleted {
		t.Fatalf("event type=%q", event.Type)
	}
}

func TestAgentTurnStreamHandlerRejectsBlankMessageWithoutAllowedControl(t *testing.T) {
	runner := &fakeAgentTurnRunner{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", bytes.NewBufferString(`{"protocol_version":"v2","message":" ","control_action":"unknown"}`))

	AgentTurnStreamHandler(runner)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if runner.calls != 0 {
		t.Fatalf("runner calls=%d", runner.calls)
	}
}
