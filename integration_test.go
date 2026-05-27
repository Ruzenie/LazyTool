//go:build integration

package lazytool_test

import (
	"context"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/notify"
	"github.com/ruzenie/lazy-tool/internal/probes"
	"github.com/ruzenie/lazy-tool/internal/rules"
)

func TestEndToEnd_ProbeTriggersRule(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer store.Close()

	bus := core.NewEventBus()
	execMgr := executors.NewManager()
	execMgr.Register(executors.NewScriptExecutor())

	ruleList := []rules.Rule{{
		Name: "e2e test",
		When: rules.Condition{
			Device:    "test-device",
			App:       "TestApp",
			Condition: "foreground",
		},
		Then: []rules.Action{{
			Execute: &rules.ExecuteAction{
				Executor: "script",
				Prompt:   "echo e2e-success",
			},
		}},
	}}
	engine := rules.NewEngine(ruleList)
	notifiers := map[string]notify.Notifier{
		"desktop": notify.NewDesktopNotifier(),
	}

	scheduler := core.NewScheduler(bus, store, engine, execMgr, notifiers)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go scheduler.Start(ctx)

	bus.Publish(core.Event{
		Type: "device.update",
		Payload: probes.DeviceEvent{
			DeviceID:   "test-device",
			DeviceName: "Test",
			Platform:   "macos",
			Apps:       []probes.RunningApp{{Name: "TestApp", IsFront: true, PID: 1}},
			Timestamp:  time.Now(),
		},
	})

	// Wait for async executor goroutine to complete
	time.Sleep(2 * time.Second)

	results, err := store.ListTaskResults(10)
	if err != nil {
		t.Fatalf("failed to list task results: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("no task results — rule did not trigger")
	}
	if results[0].Status != "success" {
		t.Fatalf("expected success, got %s: %s", results[0].Status, results[0].Output)
	}
	t.Logf("E2E passed: output=%q", results[0].Output)
}
