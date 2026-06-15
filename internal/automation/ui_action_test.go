package automation

import (
	"context"
	"testing"
)

type fakeUIActionBroadcaster struct {
	actions []UIActionResult
}

func (f *fakeUIActionBroadcaster) BroadcastUIAction(result UIActionResult) {
	f.actions = append(f.actions, result)
}

func TestUIActionAdapter_NavigateTo(t *testing.T) {
	broadcaster := &fakeUIActionBroadcaster{}
	adapter := NewUIActionAdapter(broadcaster)
	preview := Preview{
		ID:     "preview-1",
		Action: "ui.navigate_to",
		Target: "tasks",
		Risk:   RiskLow,
	}
	receipt, err := adapter.Execute(context.Background(), preview)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.Status != "success" {
		t.Fatalf("expected success, got %q", receipt.Status)
	}
	if len(broadcaster.actions) != 1 {
		t.Fatalf("expected 1 broadcast, got %d", len(broadcaster.actions))
	}
	if broadcaster.actions[0].Target != "tasks" {
		t.Fatalf("expected target tasks, got %q", broadcaster.actions[0].Target)
	}
}

func TestUIActionAdapter_NavigateToMissingTarget(t *testing.T) {
	broadcaster := &fakeUIActionBroadcaster{}
	adapter := NewUIActionAdapter(broadcaster)
	preview := Preview{
		ID:     "preview-1",
		Action: "ui.navigate_to",
		Risk:   RiskLow,
	}
	_, err := adapter.Execute(context.Background(), preview)
	if err == nil {
		t.Fatal("expected error for missing target")
	}
}

func TestUIActionAdapter_BroadcasterNotConfigured(t *testing.T) {
	adapter := NewUIActionAdapter(nil)
	preview := Preview{
		ID:     "preview-1",
		Action: "ui.navigate_to",
		Target: "tasks",
	}
	receipt, err := adapter.Execute(context.Background(), preview)
	if err == nil {
		t.Fatal("expected error when broadcaster is nil")
	}
	if receipt.Status != "failed" {
		t.Fatalf("expected failed status, got %q", receipt.Status)
	}
}
