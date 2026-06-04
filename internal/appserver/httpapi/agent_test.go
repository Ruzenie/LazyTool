package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

type fakeAgentBackend struct {
	chatReq        agentapi.ChatRequest
	chatResponse   agentapi.ChatResponse
	chatErr        error
	streamReq      agentapi.ChatRequest
	streamSteps    []agentapi.SearchStep
	streamResponse agentapi.ChatResponse
	streamErr      error
}

func (b *fakeAgentBackend) RunAgentChat(ctx context.Context, req agentapi.ChatRequest) (agentapi.ChatResponse, error) {
	b.chatReq = req
	return b.chatResponse, b.chatErr
}

func (b *fakeAgentBackend) RunAgentSearchStream(ctx context.Context, req agentapi.ChatRequest, onStep func(agentapi.SearchStep)) (agentapi.ChatResponse, error) {
	b.streamReq = req
	for _, step := range b.streamSteps {
		onStep(step)
	}
	return b.streamResponse, b.streamErr
}

func TestAgentChatHandlerDelegatesRequest(t *testing.T) {
	backend := &fakeAgentBackend{
		chatResponse: agentapi.ChatResponse{Message: "ok", Pipeline: "qa"},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/chat", strings.NewReader(`{"message":"agent 如何落地","session_id":"s1"}`))

	AgentChatHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.chatReq.Message != "agent 如何落地" || backend.chatReq.SessionID != "s1" {
		t.Fatalf("chatReq = %#v", backend.chatReq)
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Message != "ok" || response.Pipeline != "qa" {
		t.Fatalf("response = %#v", response)
	}
}

func TestAgentSearchStreamHandlerRejectsEmptyQuery(t *testing.T) {
	backend := &fakeAgentBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/search-stream", strings.NewReader(`{"message":"   "}`))

	AgentSearchStreamHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.streamReq.Message != "" {
		t.Fatalf("backend should not be called: %#v", backend.streamReq)
	}
}

func TestAgentSearchStreamHandlerWritesStartedStepAndDone(t *testing.T) {
	backend := &fakeAgentBackend{
		streamSteps: []agentapi.SearchStep{{Kind: "thought", Summary: "searching", OK: true}},
		streamResponse: agentapi.ChatResponse{
			Message:  "done",
			Pipeline: "search",
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent/search-stream", strings.NewReader(`{"message":"找搜索模块"}`))

	AgentSearchStreamHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{`"type":"started"`, `"type":"step"`, `"type":"done"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %s in body: %s", want, body)
		}
	}
	if backend.streamReq.Message != "找搜索模块" {
		t.Fatalf("streamReq = %#v", backend.streamReq)
	}
}
