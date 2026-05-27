package rules

import (
	"testing"
	"time"
	"github.com/ruzenie/lazy-tool/internal/probes"
)

func TestEngine_EvaluateForeground(t *testing.T) {
	rule := Rule{
		Name: "xcode rule",
		When: Condition{Device: "mac-001", App: "Xcode", Condition: "foreground"},
		Then: []Action{{Execute: &ExecuteAction{Executor: "script", Prompt: "test"}}},
	}
	engine := NewEngine([]Rule{rule})

	ev := probes.DeviceEvent{
		DeviceID: "mac-001",
		Platform: "macos",
		Apps: []probes.RunningApp{
			{Name: "Xcode", IsFront: true},
			{Name: "Chrome", IsFront: false},
		},
		Timestamp: time.Now(),
	}

	triggered := engine.Evaluate(ev)
	if len(triggered) != 1 {
		t.Fatalf("expected 1 triggered rule, got %d", len(triggered))
	}
	if triggered[0].Name != "xcode rule" {
		t.Fatalf("expected xcode rule, got %s", triggered[0].Name)
	}
}

func TestEngine_NoMatch(t *testing.T) {
	rule := Rule{
		Name: "xcode rule",
		When: Condition{Device: "mac-001", App: "Xcode", Condition: "foreground"},
		Then: []Action{{Notify: &NotifyAction{Channel: "desktop", Message: "hi"}}},
	}
	engine := NewEngine([]Rule{rule})

	ev := probes.DeviceEvent{
		DeviceID: "mac-001",
		Apps:     []probes.RunningApp{{Name: "Chrome", IsFront: true}},
	}

	triggered := engine.Evaluate(ev)
	if len(triggered) != 0 {
		t.Fatalf("expected 0 triggered, got %d", len(triggered))
	}
}

func TestEngine_AppAny(t *testing.T) {
	rule := Rule{
		Name: "moyu",
		When: Condition{Device: "phone", AppAny: []string{"Bilibili", "Douyin"}, Condition: "foreground"},
		Then: []Action{{Notify: &NotifyAction{Channel: "desktop", Message: "摸鱼了"}}},
	}
	engine := NewEngine([]Rule{rule})

	ev := probes.DeviceEvent{
		DeviceID: "phone",
		Apps:     []probes.RunningApp{{Name: "Bilibili", IsFront: true}},
	}

	triggered := engine.Evaluate(ev)
	if len(triggered) != 1 {
		t.Fatalf("expected 1 triggered, got %d", len(triggered))
	}
}
