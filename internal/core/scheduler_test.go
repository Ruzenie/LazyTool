package core

import (
	"context"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/notify"
	"github.com/ruzenie/lazy-tool/internal/probes"
	"github.com/ruzenie/lazy-tool/internal/rules"
)

func TestScheduler_ProcessesEvent(t *testing.T) {
	bus := NewEventBus()
	store, _ := NewStore(":memory:")
	defer store.Close()

	execMgr := executors.NewManager()
	execMgr.Register(executors.NewScriptExecutor())

	ruleSet := []rules.Rule{{
		Name: "test",
		When: rules.Condition{Device: "mac", App: "Xcode", Condition: "foreground"},
		Then: []rules.Action{{Execute: &rules.ExecuteAction{Executor: "script", Prompt: "echo triggered"}}},
	}}
	engine := rules.NewEngine(ruleSet)

	notifiers := map[string]notify.Notifier{}

	sched := NewScheduler(bus, store, engine, execMgr, notifiers)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	go sched.Start(ctx)

	bus.Publish(Event{
		Type: "device.update",
		Payload: probes.DeviceEvent{
			DeviceID: "mac",
			Apps:     []probes.RunningApp{{Name: "Xcode", IsFront: true}},
		},
	})

	time.Sleep(500 * time.Millisecond)

	results, _ := store.ListTaskResults(10)
	if len(results) == 0 {
		t.Fatal("expected at least one task result")
	}
	if results[0].Status != "success" {
		t.Fatalf("expected success, got %s", results[0].Status)
	}
}
