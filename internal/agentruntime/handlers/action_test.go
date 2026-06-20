package handlers

import (
	"context"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/automation"
)

type fakeActionPreviewer struct {
	intent  automation.Intent
	preview automation.Preview
	err     error
	calls   int
}

func (p *fakeActionPreviewer) PreviewAutomationAction(_ context.Context, intent automation.Intent) (automation.Preview, error) {
	p.calls++
	p.intent = intent
	return p.preview, p.err
}

func TestActionHandlerCreatesPreviewProposal(t *testing.T) {
	previewer := &fakeActionPreviewer{preview: automation.Preview{
		ID:                   "preview-1",
		Action:               "macos.open_app",
		Target:               "飞书",
		DeviceID:             "local-mac",
		Risk:                 automation.RiskLow,
		Summary:              "Open 飞书",
		RequiresConfirmation: true,
		AllowWhitelist:       true,
		CreatedAt:            time.Unix(100, 0),
		ExpiresAt:            time.Unix(200, 0),
	}}
	handler := NewActionHandler(previewer)
	events := []string{}

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-1", Message: "打开飞书"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindAction, Name: contract.IntentNameOpenApp, Query: "打开飞书"},
	}, func(eventType string, _ map[string]any) {
		events = append(events, eventType)
	})
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if previewer.calls != 1 {
		t.Fatalf("preview calls=%d", previewer.calls)
	}
	if previewer.intent.Capability != "macos.open_app" || previewer.intent.Target != "飞书" || previewer.intent.DeviceID != "local-mac" {
		t.Fatalf("intent = %#v", previewer.intent)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Type != "action.execute" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	if result.Proposals[0].Payload["preview_id"] != "preview-1" {
		t.Fatalf("proposal payload = %#v", result.Proposals[0].Payload)
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0].Type != "action.preview" {
		t.Fatalf("artifacts = %#v", result.Artifacts)
	}
	if !containsEventType(events, "action.preview.created") {
		t.Fatalf("events = %#v", events)
	}
}

func TestActionHandlerMapsKillProcessToProcessKillPreview(t *testing.T) {
	previewer := &fakeActionPreviewer{preview: automation.Preview{
		ID:                   "preview-kill",
		Action:               "process.kill",
		Target:               "123",
		DeviceID:             "local-mac",
		Risk:                 automation.RiskHigh,
		Summary:              "将终止 PID 123",
		RequiresConfirmation: true,
		CreatedAt:            time.Unix(100, 0),
		ExpiresAt:            time.Unix(200, 0),
	}}
	handler := NewActionHandler(previewer)

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-kill", Message: "终止 PID 123"},
		Route: contract.AgentRoute{
			Kind:   contract.IntentKindAction,
			Name:   contract.IntentNameKillProcess,
			Query:  "终止 PID 123",
			Params: map[string]any{"pid": "123", "force": "true", "name": "PreviewApp"},
		},
	}, nil)

	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if previewer.intent.Capability != "process.kill" || previewer.intent.Target != "123" {
		t.Fatalf("intent = %#v", previewer.intent)
	}
	if previewer.intent.Parameters["pid"] != "123" || previewer.intent.Parameters["force"] != "true" || previewer.intent.Parameters["name"] != "PreviewApp" {
		t.Fatalf("intent params = %#v", previewer.intent.Parameters)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Payload["capability"] != "process.kill" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
}

func containsEventType(events []string, want string) bool {
	for _, event := range events {
		if event == want {
			return true
		}
	}
	return false
}
