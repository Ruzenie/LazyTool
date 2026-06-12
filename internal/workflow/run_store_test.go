package workflow

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunStoreCreateSnapshotAndAppendEvents(t *testing.T) {
	store := NewRunStore()
	now := time.Date(2026, 6, 10, 1, 0, 0, 0, time.UTC)
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Research flow",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes:  []Node{{ID: "node-start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady}},
	}

	run := store.CreateRun(CreateRunRequest{
		Workflow:  wf,
		Trigger:   RunTriggerManual,
		CreatedAt: now,
	})

	if run.ID == "" || run.WorkflowID != "workflow-1" || run.Status != RunStatusQueued {
		t.Fatalf("run = %#v", run)
	}
	if !strings.HasPrefix(run.ID, "workflow-run-") {
		t.Fatalf("run ID = %q, want workflow-run- prefix", run.ID)
	}
	if len(run.Nodes) != 1 || run.Nodes[0].NodeID != "node-start" || run.Nodes[0].Status != RunNodeStatusPending {
		t.Fatalf("nodes = %#v", run.Nodes)
	}

	event := store.AppendEvent(run.ID, RunEvent{
		Type:   RunEventRunQueued,
		RunID:  run.ID,
		NodeID: "",
		Payload: map[string]any{
			"workflow_id": "workflow-1",
		},
	})
	if event.Sequence != 1 || event.Type != RunEventRunQueued {
		t.Fatalf("event = %#v", event)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if len(snapshot.Events) != 1 || snapshot.Events[0].Sequence != 1 {
		t.Fatalf("events = %#v", snapshot.Events)
	}
}

func TestRunStoreUpdatesNodeOutput(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Notify flow",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes:  []Node{{ID: "node-notify", Type: NodeOutputNotify, Title: "Notify", Status: NodeStatusReady}},
		},
		Trigger: RunTriggerManual,
	})

	updated, ok := store.UpdateNode(run.ID, "node-notify", func(node *RunNode) {
		node.Status = RunNodeStatusSucceeded
		node.Input = map[string]any{"message": "hello"}
		node.Output = map[string]any{"delivered": true}
	})

	if !ok || updated.Status != RunNodeStatusSucceeded {
		t.Fatalf("updated=%#v ok=%v", updated, ok)
	}
	snapshot, _ := store.GetRun(run.ID)
	if snapshot.Nodes[0].Output["delivered"] != true {
		t.Fatalf("snapshot nodes = %#v", snapshot.Nodes)
	}
}

func TestRunStoreOnChangeRunsOutsideLock(t *testing.T) {
	var store *RunStore
	callbackDone := make(chan struct{})
	createDone := make(chan struct{})
	store = NewRunStore(RunStoreOptions{
		OnChange: func(run Run) {
			if _, ok := store.GetRun(run.ID); !ok {
				t.Errorf("run %q not readable from callback", run.ID)
			}
			close(callbackDone)
		},
	})

	go func() {
		store.CreateRun(CreateRunRequest{
			Workflow: Workflow{
				ID:     "workflow-1",
				Name:   "Reentrant callback flow",
				Status: StatusDraft,
				Source: SourceManual,
				Nodes:  []Node{{ID: "node-start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady}},
			},
			CreatedAt: time.Date(2026, 6, 10, 1, 0, 0, 0, time.UTC),
		})
		close(createDone)
	}()

	select {
	case <-callbackDone:
	case <-time.After(time.Second):
		t.Fatal("onChange did not complete; callback may be running under RunStore lock")
	}
	select {
	case <-createDone:
	case <-time.After(time.Second):
		t.Fatal("CreateRun did not return")
	}
}

func TestRunStoreOnChangePreservesMutationOrder(t *testing.T) {
	var store *RunStore
	firstEntered := make(chan string, 1)
	secondEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	callbacksDone := make(chan struct{})
	var callbackCount atomic.Uint64

	store = NewRunStore(RunStoreOptions{
		OnChange: func(run Run) {
			count := callbackCount.Add(1)
			if count == 1 {
				firstEntered <- run.ID
				<-releaseFirst
			} else {
				close(secondEntered)
			}
			if count == 2 {
				close(callbacksDone)
			}
		},
	})

	go store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Ordered callback flow",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes:  []Node{{ID: "node-start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady}},
		},
		CreatedAt: time.Date(2026, 6, 10, 1, 0, 0, 0, time.UTC),
	})

	var runID string
	select {
	case runID = <-firstEntered:
	case <-time.After(time.Second):
		t.Fatal("first onChange callback did not start")
	}
	go store.AppendEvent(runID, RunEvent{Type: RunEventRunQueued})

	select {
	case <-secondEntered:
		close(releaseFirst)
		t.Fatal("second onChange callback ran before first callback returned")
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseFirst)
	select {
	case <-callbacksDone:
	case <-time.After(time.Second):
		t.Fatal("callbacks did not complete")
	}
}

func TestRunStoreCopiesNestedNodeOutput(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Research flow",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes:  []Node{{ID: "node-research", Type: NodeSearchStep, Title: "Research", Status: NodeStatusReady}},
		},
		Trigger: RunTriggerManual,
	})
	store.UpdateNode(run.ID, "node-research", func(node *RunNode) {
		node.Output = map[string]any{
			"stats": map[string]any{"count": 1},
			"evidence": []any{
				map[string]any{"title": "original"},
			},
			"rows": []map[string]any{
				{"source": "original"},
			},
			"refs": map[string]string{"primary": "original"},
			"tags": []string{"original"},
		}
	})

	snapshot, _ := store.GetRun(run.ID)
	output := snapshot.Nodes[0].Output
	output["stats"].(map[string]any)["count"] = 2
	output["evidence"].([]any)[0].(map[string]any)["title"] = "changed"
	output["rows"].([]map[string]any)[0]["source"] = "changed"
	output["refs"].(map[string]string)["primary"] = "changed"
	output["tags"].([]string)[0] = "changed"

	fresh, _ := store.GetRun(run.ID)
	freshOutput := fresh.Nodes[0].Output
	if freshOutput["stats"].(map[string]any)["count"] != 1 {
		t.Fatalf("nested stats were mutated: %#v", freshOutput)
	}
	if freshOutput["evidence"].([]any)[0].(map[string]any)["title"] != "original" {
		t.Fatalf("nested evidence was mutated: %#v", freshOutput)
	}
	if freshOutput["rows"].([]map[string]any)[0]["source"] != "original" {
		t.Fatalf("nested rows were mutated: %#v", freshOutput)
	}
	if freshOutput["refs"].(map[string]string)["primary"] != "original" {
		t.Fatalf("nested refs were mutated: %#v", freshOutput)
	}
	if freshOutput["tags"].([]string)[0] != "original" {
		t.Fatalf("nested tags were mutated: %#v", freshOutput)
	}
}

func TestRunStoreCopiesOutputRefs(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Output refs",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes:  []Node{{ID: "node-1", Type: NodeOutputNotify, Title: "Notify", Status: NodeStatusReady}},
		},
	})
	store.UpdateNode(run.ID, "node-1", func(node *RunNode) {
		node.OutputRefs = []OutputRef{{PortID: "summary", Type: IOTypeReport, Status: OutputCaptureStored, ResultID: "result-1"}}
	})

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	snapshot.Nodes[0].OutputRefs[0].ResultID = "mutated"

	fresh, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if fresh.Nodes[0].OutputRefs[0].ResultID != "result-1" {
		t.Fatalf("stored output refs mutated: %#v", fresh.Nodes[0].OutputRefs)
	}
}

func TestRunStoreCopiesNestedEventPayload(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Research flow",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes:  []Node{{ID: "node-research", Type: NodeSearchStep, Title: "Research", Status: NodeStatusReady}},
		},
		Trigger: RunTriggerManual,
	})

	event := store.AppendEvent(run.ID, RunEvent{
		Type:   RunEventNodeOutput,
		RunID:  run.ID,
		NodeID: "node-research",
		Payload: map[string]any{
			"stats": map[string]any{"count": 1},
			"evidence": []any{
				map[string]any{"title": "original"},
			},
			"rows": []map[string]any{
				{"source": "original"},
			},
			"refs": map[string]string{"primary": "original"},
			"tags": []string{"original"},
		},
	})

	event.Payload["stats"].(map[string]any)["count"] = 2
	event.Payload["evidence"].([]any)[0].(map[string]any)["title"] = "changed"
	event.Payload["rows"].([]map[string]any)[0]["source"] = "changed"
	event.Payload["refs"].(map[string]string)["primary"] = "changed"
	event.Payload["tags"].([]string)[0] = "changed"

	events, ok := store.EventsAfter(run.ID, 0)
	if !ok || len(events) != 1 {
		t.Fatalf("events=%#v ok=%v", events, ok)
	}
	payload := events[0].Payload
	if payload["stats"].(map[string]any)["count"] != 1 {
		t.Fatalf("nested stats were mutated: %#v", payload)
	}
	if payload["evidence"].([]any)[0].(map[string]any)["title"] != "original" {
		t.Fatalf("nested evidence was mutated: %#v", payload)
	}
	if payload["rows"].([]map[string]any)[0]["source"] != "original" {
		t.Fatalf("nested rows were mutated: %#v", payload)
	}
	if payload["refs"].(map[string]string)["primary"] != "original" {
		t.Fatalf("nested refs were mutated: %#v", payload)
	}
	if payload["tags"].([]string)[0] != "original" {
		t.Fatalf("nested tags were mutated: %#v", payload)
	}
}

func TestRunStoreCopiesNestedWorkflowSnapshotConfig(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Configured flow",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-research",
				Type:   NodeSearchStep,
				Title:  "Research",
				Status: NodeStatusReady,
				Config: map[string]any{
					"stats": map[string]any{"count": 1},
					"evidence": []any{
						map[string]any{"title": "original"},
					},
					"rows": []map[string]any{
						{"source": "original"},
					},
					"refs": map[string]string{"primary": "original"},
					"tags": []string{"original"},
				},
			}},
		},
		Trigger: RunTriggerManual,
	})

	snapshot, _ := store.GetRun(run.ID)
	config := snapshot.WorkflowSnapshot.Nodes[0].Config
	config["stats"].(map[string]any)["count"] = 2
	config["evidence"].([]any)[0].(map[string]any)["title"] = "changed"
	config["rows"].([]map[string]any)[0]["source"] = "changed"
	config["refs"].(map[string]string)["primary"] = "changed"
	config["tags"].([]string)[0] = "changed"

	fresh, _ := store.GetRun(run.ID)
	freshConfig := fresh.WorkflowSnapshot.Nodes[0].Config
	if freshConfig["stats"].(map[string]any)["count"] != 1 {
		t.Fatalf("nested stats were mutated: %#v", freshConfig)
	}
	if freshConfig["evidence"].([]any)[0].(map[string]any)["title"] != "original" {
		t.Fatalf("nested evidence was mutated: %#v", freshConfig)
	}
	if freshConfig["rows"].([]map[string]any)[0]["source"] != "original" {
		t.Fatalf("nested rows were mutated: %#v", freshConfig)
	}
	if freshConfig["refs"].(map[string]string)["primary"] != "original" {
		t.Fatalf("nested refs were mutated: %#v", freshConfig)
	}
	if freshConfig["tags"].([]string)[0] != "original" {
		t.Fatalf("nested tags were mutated: %#v", freshConfig)
	}
}
