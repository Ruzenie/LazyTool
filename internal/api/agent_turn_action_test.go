package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/config"
)

type fakeAgentTurnActionAdapter struct {
	calls int
}

func (a *fakeAgentTurnActionAdapter) Execute(ctx context.Context, preview automation.Preview) (automation.Receipt, error) {
	a.calls++
	return automation.Receipt{Status: "success", Summary: "executed " + preview.Summary}, nil
}

func newAgentTurnActionServer(t *testing.T, adapter *fakeAgentTurnActionAdapter) *Server {
	t.Helper()
	store := automation.NewStore(t.TempDir())
	adapters := map[string]automation.Adapter{
		"macos.open_app": adapter,
	}
	return &Server{
		cfg:              &config.Config{Agent: config.AgentConfig{}},
		automationBridge: automation.NewBridge(store, automation.NewMacPermissionChecker(), adapters),
	}
}

func newAgentTurnActionLLMServer(t *testing.T, adapter *fakeAgentTurnActionAdapter) *Server {
	t.Helper()
	server := newAgentTurnActionServer(t, adapter)
	server.llmClient = &discussionMockLLM{
		responses: []string{`{"intent":"action","query":"打开飞书","confidence":0.9}`},
	}
	server.cfg = &config.Config{
		Providers: map[string]config.Provider{
			"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
		},
		Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
	}
	return server
}

func TestAgentTurnActionOpenAppReturnsPreviewAndDoesNotExecute(t *testing.T) {
	adapter := &fakeAgentTurnActionAdapter{}
	server := newAgentTurnActionLLMServer(t, adapter)
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"打开飞书"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var sawPreviewEvent bool
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == "action.preview.created" {
			sawPreviewEvent = true
		}
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if !sawPreviewEvent {
		t.Fatalf("missing action.preview.created event: %s", rec.Body.String())
	}
	if adapter.calls != 0 {
		t.Fatalf("agent turn executed action calls=%d", adapter.calls)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Type != "action.execute" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	previewID, _ := result.Proposals[0].Payload["preview_id"].(string)
	if previewID == "" || result.Proposals[0].Payload["capability"] != "macos.open_app" || result.Proposals[0].Payload["requires_confirmation"] != true {
		t.Fatalf("proposal payload = %#v", result.Proposals[0].Payload)
	}
	if result.Proposals[0].Payload["allow_whitelist"] != true || result.Proposals[0].Payload["whitelisted"] != false {
		t.Fatalf("proposal whitelist payload = %#v", result.Proposals[0].Payload)
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0].Payload["preview_id"] != previewID {
		t.Fatalf("artifacts = %#v", result.Artifacts)
	}
}

func TestAgentTurnActionPreviewIDCanBeExecutedByAutomationEndpoint(t *testing.T) {
	adapter := &fakeAgentTurnActionAdapter{}
	server := newAgentTurnActionLLMServer(t, adapter)
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"打开飞书"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	previewID, _ := result.Proposals[0].Payload["preview_id"].(string)

	execRec := httptest.NewRecorder()
	execBody := bytes.NewBufferString(`{"preview_id":"` + previewID + `","confirmed":true}`)
	server.Router().ServeHTTP(execRec, httptest.NewRequest(http.MethodPost, "/api/automation/execute", execBody))
	if execRec.Code != http.StatusOK {
		t.Fatalf("execute status=%d body=%s", execRec.Code, execRec.Body.String())
	}
	if adapter.calls != 1 {
		t.Fatalf("execute calls=%d", adapter.calls)
	}
}

func TestAgentTurnActionUnsupportedCompletesWithStructuredError(t *testing.T) {
	server := newAgentTurnActionServer(t, &fakeAgentTurnActionAdapter{})
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"message":"do unsupported",
		"force_kind":"action",
		"context":{"params":{"capability":"unsupported.action","target":"x"}}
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
	if result.Error == nil || result.Error.Code != "unsupported_action" {
		t.Fatalf("result error = %#v body=%s", result.Error, rec.Body.String())
	}
}

func TestAgentTurnActionMissingTargetReturnsSelectionProposal(t *testing.T) {
	server := newAgentTurnActionServer(t, &fakeAgentTurnActionAdapter{})
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"message":"打开",
		"force_kind":"action",
		"context":{"params":{"capability":"macos.open_app"}}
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
	if len(result.Proposals) != 1 || result.Proposals[0].Type != "action.select_target" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
}
