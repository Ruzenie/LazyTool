package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestRunEngineExecutesNotifyAfterTrigger(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Notify after trigger",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-notify",
					Type:   NodeOutputNotify,
					Title:  "Notify",
					Status: NodeStatusReady,
					Config: map[string]any{
						"message": "Run {{run.id}} started by {{nodes.node-start.output.trigger}}",
					},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-notify", SourceNodeID: "node-start", TargetNodeID: "node-notify"},
			},
		},
		Trigger: RunTriggerManual,
	})

	delivered := []string{}
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeTriggerManual: NewTriggerExecutor(),
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			delivered = append(delivered, level+":"+message)
			return nil
		}),
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusSucceeded)
	}
	startNode := runNodeByIDForTest(t, snapshot, "node-start")
	if startNode.Status != RunNodeStatusSucceeded {
		t.Fatalf("start node status = %q, want %q", startNode.Status, RunNodeStatusSucceeded)
	}
	if startNode.Output["run_id"] != run.ID || startNode.Output["trigger"] != "manual" {
		t.Fatalf("start output = %#v", startNode.Output)
	}
	notifyNode := runNodeByIDForTest(t, snapshot, "node-notify")
	if notifyNode.Status != RunNodeStatusSucceeded {
		t.Fatalf("notify node status = %q, want %q", notifyNode.Status, RunNodeStatusSucceeded)
	}
	if notifyNode.Output["delivered"] != true {
		t.Fatalf("notify output = %#v", notifyNode.Output)
	}
	wantMessage := "Run " + run.ID + " started by manual"
	if notifyNode.Output["message"] != wantMessage {
		t.Fatalf("notify message = %q, want %q", notifyNode.Output["message"], wantMessage)
	}
	if got := strings.Join(delivered, "\n"); got != "info:"+wantMessage {
		t.Fatalf("delivered = %#v, want info:%q", delivered, wantMessage)
	}
}

func TestRunEngineSkipsDownstreamOnFailure(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Notify failure",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-bad-notify",
					Type:   NodeOutputNotify,
					Title:  "Bad notify",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-downstream",
					Type:   NodeOutputNotify,
					Title:  "Downstream notify",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "should be skipped"},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-bad", SourceNodeID: "node-start", TargetNodeID: "node-bad-notify"},
				{ID: "edge-bad-downstream", SourceNodeID: "node-bad-notify", TargetNodeID: "node-downstream"},
			},
		},
		Trigger: RunTriggerManual,
	})

	deliverCount := 0
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeTriggerManual: NewTriggerExecutor(),
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			deliverCount++
			return nil
		}),
	})

	err := engine.Run(context.Background(), run.ID)
	if err == nil || !strings.Contains(err.Error(), "message is required") {
		t.Fatalf("Run() error = %v, want message is required", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusFailed)
	}
	badNotify := runNodeByIDForTest(t, snapshot, "node-bad-notify")
	if badNotify.Status != RunNodeStatusFailed {
		t.Fatalf("bad notify status = %q, want %q", badNotify.Status, RunNodeStatusFailed)
	}
	if !strings.Contains(badNotify.Error, "message is required") {
		t.Fatalf("bad notify error = %q", badNotify.Error)
	}
	downstream := runNodeByIDForTest(t, snapshot, "node-downstream")
	if downstream.Status != RunNodeStatusSkipped {
		t.Fatalf("downstream status = %q, want %q", downstream.Status, RunNodeStatusSkipped)
	}
	if deliverCount != 0 {
		t.Fatalf("deliverCount = %d, want 0", deliverCount)
	}
}

func TestRunEngineFailsNodeWhenRequiredInputPortMissing(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Typed input",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-notify",
				Type:   NodeOutputNotify,
				Title:  "Notify",
				Status: NodeStatusReady,
				Config: map[string]any{},
				InputPorts: []Port{{
					ID:       "message",
					Type:     IOTypeText,
					Required: true,
				}},
			}},
		},
		Trigger: RunTriggerManual,
	})
	deliverCount := 0
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			deliverCount++
			return nil
		}),
	})

	err := engine.Run(context.Background(), run.ID)
	if err == nil || !strings.Contains(err.Error(), `required input "message" is missing`) {
		t.Fatalf("Run() error = %v, want required input missing", err)
	}
	if deliverCount != 0 {
		t.Fatalf("deliverCount = %d, want executor not called", deliverCount)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want failed", snapshot.Status)
	}
	node := runNodeByIDForTest(t, snapshot, "node-notify")
	if node.Status != RunNodeStatusFailed || !strings.Contains(node.Error, "required input") {
		t.Fatalf("node = %#v", node)
	}
}

func TestRunEngineConditionFalseExecutesFalseBranchOnly(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Condition branch",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-condition",
					Type:   NodeConditionIf,
					Title:  "Condition",
					Status: NodeStatusReady,
					Config: map[string]any{
						"expression": `nodes.node-start.status == "failed"`,
					},
				},
				{
					ID:     "node-true",
					Type:   NodeOutputNotify,
					Title:  "True branch",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "true branch"},
				},
				{
					ID:     "node-false",
					Type:   NodeOutputNotify,
					Title:  "False branch",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "false branch"},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-condition", SourceNodeID: "node-start", TargetNodeID: "node-condition"},
				{ID: "edge-condition-true", SourceNodeID: "node-condition", TargetNodeID: "node-true", Label: "true"},
				{ID: "edge-condition-false", SourceNodeID: "node-condition", TargetNodeID: "node-false", Label: "false"},
			},
		},
		Trigger: RunTriggerManual,
	})

	delivered := []string{}
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			delivered = append(delivered, message)
			return nil
		}),
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusSucceeded)
	}
	condition := runNodeByIDForTest(t, snapshot, "node-condition")
	if condition.Output["matched"] != false {
		t.Fatalf("condition output = %#v, want matched=false", condition.Output)
	}
	trueBranch := runNodeByIDForTest(t, snapshot, "node-true")
	if trueBranch.Status != RunNodeStatusSkipped {
		t.Fatalf("true branch status = %q, want %q", trueBranch.Status, RunNodeStatusSkipped)
	}
	falseBranch := runNodeByIDForTest(t, snapshot, "node-false")
	if falseBranch.Status != RunNodeStatusSucceeded {
		t.Fatalf("false branch status = %q, want %q", falseBranch.Status, RunNodeStatusSucceeded)
	}
	if got := strings.Join(delivered, "\n"); got != "false branch" {
		t.Fatalf("delivered = %#v, want only false branch", delivered)
	}
}

func TestRunEngineConditionTrueKeepsSharedJoin(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Condition join",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-condition",
					Type:   NodeConditionIf,
					Title:  "Condition",
					Status: NodeStatusReady,
					Config: map[string]any{
						"expression": `nodes.node-start.status == "succeeded"`,
					},
				},
				{
					ID:     "node-true",
					Type:   NodeOutputNotify,
					Title:  "True branch",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "true branch"},
				},
				{
					ID:     "node-false",
					Type:   NodeOutputNotify,
					Title:  "False branch",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "false branch"},
				},
				{
					ID:     "node-join",
					Type:   NodeOutputNotify,
					Title:  "Join",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "join"},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-condition", SourceNodeID: "node-start", TargetNodeID: "node-condition"},
				{ID: "edge-condition-true", SourceNodeID: "node-condition", TargetNodeID: "node-true", Label: "true"},
				{ID: "edge-condition-false", SourceNodeID: "node-condition", TargetNodeID: "node-false", Label: "false"},
				{ID: "edge-true-join", SourceNodeID: "node-true", TargetNodeID: "node-join"},
				{ID: "edge-false-join", SourceNodeID: "node-false", TargetNodeID: "node-join"},
			},
		},
		Trigger: RunTriggerManual,
	})

	delivered := []string{}
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			delivered = append(delivered, message)
			return nil
		}),
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusSucceeded {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusSucceeded)
	}
	trueBranch := runNodeByIDForTest(t, snapshot, "node-true")
	if trueBranch.Status != RunNodeStatusSucceeded {
		t.Fatalf("true branch status = %q, want %q", trueBranch.Status, RunNodeStatusSucceeded)
	}
	falseBranch := runNodeByIDForTest(t, snapshot, "node-false")
	if falseBranch.Status != RunNodeStatusSkipped {
		t.Fatalf("false branch status = %q, want %q", falseBranch.Status, RunNodeStatusSkipped)
	}
	join := runNodeByIDForTest(t, snapshot, "node-join")
	if join.Status != RunNodeStatusSucceeded {
		t.Fatalf("join status = %q, want %q", join.Status, RunNodeStatusSucceeded)
	}
	if got := strings.Join(delivered, "\n"); got != "true branch\njoin" {
		t.Fatalf("delivered = %#v, want true branch then join", delivered)
	}
}

func TestRunEngineDoesNotRerunTerminalRun(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Idempotent run",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-notify",
					Type:   NodeOutputNotify,
					Title:  "Notify",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "deliver once"},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-notify", SourceNodeID: "node-start", TargetNodeID: "node-notify"},
			},
		},
		Trigger: RunTriggerManual,
	})

	deliverCount := 0
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			deliverCount++
			return nil
		}),
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}
	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if deliverCount != 1 {
		t.Fatalf("deliverCount = %d, want 1", deliverCount)
	}
	if got := runEventCountForNode(snapshot.Events, RunEventNodeStarted, "node-notify"); got != 1 {
		t.Fatalf("notify start event count = %d, want 1", got)
	}
}

func TestRunEngineFailsWhenNodesRemainUnprocessed(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Partial graph",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-notify",
					Type:   NodeOutputNotify,
					Title:  "Notify",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "reachable"},
				},
				{
					ID:     "node-unprocessed",
					Type:   NodeOutputNotify,
					Title:  "Unprocessed",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "unreachable"},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-notify", SourceNodeID: "node-start", TargetNodeID: "node-notify"},
			},
		},
		Trigger: RunTriggerManual,
	})

	engine := NewRunEngine(store, nil)

	err := engine.Run(context.Background(), run.ID)
	if err == nil || !strings.Contains(err.Error(), "unprocessed") {
		t.Fatalf("Run() error = %v, want unprocessed error", err)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusFailed)
	}
	unprocessed := runNodeByIDForTest(t, snapshot, "node-unprocessed")
	if unprocessed.Status != RunNodeStatusSkipped && unprocessed.Status != RunNodeStatusFailed {
		t.Fatalf("unprocessed status = %q, want terminal failed/skipped", unprocessed.Status)
	}
	if !strings.Contains(unprocessed.Error, "unprocessed") {
		t.Fatalf("unprocessed error = %q, want clear unprocessed reason", unprocessed.Error)
	}
}

func TestRunEngineRejectsPureCycle(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Pure cycle",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-a",
					Type:   NodeOutputNotify,
					Title:  "A",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "a"},
				},
				{
					ID:     "node-b",
					Type:   NodeOutputNotify,
					Title:  "B",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "b"},
				},
			},
			Edges: []Edge{
				{ID: "edge-a-b", SourceNodeID: "node-a", TargetNodeID: "node-b"},
				{ID: "edge-b-a", SourceNodeID: "node-b", TargetNodeID: "node-a"},
			},
		},
		Trigger: RunTriggerManual,
	})

	deliverCount := 0
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			deliverCount++
			return nil
		}),
	})

	err := engine.Run(context.Background(), run.ID)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("Run() error = %v, want cycle error", err)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusFailed)
	}
	nodeA := runNodeByIDForTest(t, snapshot, "node-a")
	nodeB := runNodeByIDForTest(t, snapshot, "node-b")
	if nodeA.Status == RunNodeStatusSucceeded || nodeB.Status == RunNodeStatusSucceeded {
		t.Fatalf("cycle nodes should not succeed: nodeA=%#v nodeB=%#v", nodeA, nodeB)
	}
	if deliverCount != 0 {
		t.Fatalf("deliverCount = %d, want 0", deliverCount)
	}
}

func TestRunEngineRejectsCycleWithManualStart(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Manual cycle",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{
					ID:     "node-start",
					Type:   NodeTriggerManual,
					Title:  "Start",
					Status: NodeStatusReady,
				},
				{
					ID:     "node-notify",
					Type:   NodeOutputNotify,
					Title:  "Notify",
					Status: NodeStatusReady,
					Config: map[string]any{"message": "must not deliver"},
				},
			},
			Edges: []Edge{
				{ID: "edge-start-notify", SourceNodeID: "node-start", TargetNodeID: "node-notify"},
				{ID: "edge-notify-start", SourceNodeID: "node-notify", TargetNodeID: "node-start"},
			},
		},
		Trigger: RunTriggerManual,
	})

	deliverCount := 0
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeOutputNotify: NewNotifyExecutor(func(message string, level string) error {
			deliverCount++
			return nil
		}),
	})

	err := engine.Run(context.Background(), run.ID)
	if err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatalf("Run() error = %v, want cycle error", err)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusFailed {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusFailed)
	}
	startNode := runNodeByIDForTest(t, snapshot, "node-start")
	notifyNode := runNodeByIDForTest(t, snapshot, "node-notify")
	if startNode.Status == RunNodeStatusSucceeded || notifyNode.Status == RunNodeStatusSucceeded {
		t.Fatalf("cycle nodes should not succeed: start=%#v notify=%#v", startNode, notifyNode)
	}
	if deliverCount != 0 {
		t.Fatalf("deliverCount = %d, want 0", deliverCount)
	}
}

func TestRunEngineMapsTopLevelExternalRefOutput(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "External ref",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-research",
				Type:   NodeSearchStep,
				Title:  "Research",
				Status: NodeStatusReady,
			}},
		},
		Trigger: RunTriggerManual,
	})
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeSearchStep: nodeExecutorFunc(func(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error) {
			return NodeOutput{"research_run_id": "research-run-1"}, nil
		}),
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	node := runNodeByIDForTest(t, snapshot, "node-research")
	if node.ExternalRef["research_run_id"] != "research-run-1" {
		t.Fatalf("external refs = %#v", node.ExternalRef)
	}
}

func TestRunEngineCapturesDeclaredOutputPorts(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Output capture",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-data",
				Type:   NodeDataSet,
				Title:  "Data",
				Status: NodeStatusReady,
				Config: map[string]any{"assignments": map[string]any{
					"summary": "Reusable summary",
				}},
				OutputPorts: []Port{{ID: "summary", Type: IOTypeReport}},
			}},
		},
		Trigger: RunTriggerManual,
	})
	var captureReq OutputCaptureRequest
	engine := NewRunEngineWithOptions(store, ExecutorRegistry{}, RunEngineOptions{
		OutputCapture: func(ctx context.Context, req OutputCaptureRequest) OutputRef {
			captureReq = req
			return OutputRef{
				PortID:   req.Port.ID,
				Type:     req.Port.Type,
				Status:   OutputCaptureStored,
				ResultID: "result-1",
			}
		},
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if captureReq.RunID != run.ID || captureReq.WorkflowID != "workflow-1" || captureReq.Node.ID != "node-data" || captureReq.Value != "Reusable summary" {
		t.Fatalf("capture request = %#v", captureReq)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	node := runNodeByIDForTest(t, snapshot, "node-data")
	if len(node.OutputRefs) != 1 || node.OutputRefs[0].ResultID != "result-1" || node.OutputRefs[0].Status != OutputCaptureStored {
		t.Fatalf("output refs = %#v", node.OutputRefs)
	}
}

func TestRunEngineCapturesExistingAssetOutputPort(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Asset output capture",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-data",
				Type:   NodeDataSet,
				Title:  "Data",
				Status: NodeStatusReady,
				Config: map[string]any{"assignments": map[string]any{
					"asset": "asset-1",
				}},
				OutputPorts: []Port{{ID: "asset", Type: IOTypeAsset}},
			}},
		},
		Trigger: RunTriggerManual,
	})
	engine := NewRunEngineWithOptions(store, ExecutorRegistry{}, RunEngineOptions{
		OutputCapture: func(ctx context.Context, req OutputCaptureRequest) OutputRef {
			return OutputRef{
				PortID:  req.Port.ID,
				Type:    req.Port.Type,
				Status:  OutputCaptureStored,
				AssetID: req.Value.(string),
				URI:     req.Value.(string),
			}
		},
	})

	if err := engine.Run(context.Background(), run.ID); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	node := runNodeByIDForTest(t, snapshot, "node-data")
	if len(node.OutputRefs) != 1 || node.OutputRefs[0].AssetID != "asset-1" || node.OutputRefs[0].Status != OutputCaptureStored {
		t.Fatalf("output refs = %#v", node.OutputRefs)
	}
}

func TestRunEngineDoesNotSucceedNodeWhenContextCancelledBeforeExecutorReturns(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Cancel race",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-work",
				Type:   NodeAgentStep,
				Title:  "Work",
				Status: NodeStatusReady,
			}},
		},
		Trigger: RunTriggerManual,
	})
	ctx, cancel := context.WithCancel(context.Background())
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeAgentStep: nodeExecutorFunc(func(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error) {
			cancel()
			return NodeOutput{"result": "late success"}, nil
		}),
	})

	err := engine.Run(ctx, run.ID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusCancelled {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusCancelled)
	}
	node := runNodeByIDForTest(t, snapshot, "node-work")
	if node.Status == RunNodeStatusSucceeded || node.Output != nil {
		t.Fatalf("node should not be succeeded after cancel: %#v", node)
	}
}

func TestRunEngineWaitErrorAfterCancelDoesNotMoveRunBackToWaiting(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-1",
			Name:   "Wait cancel race",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{{
				ID:     "node-confirm",
				Type:   NodeHumanConfirm,
				Title:  "Confirm",
				Status: NodeStatusReady,
			}},
		},
		Trigger: RunTriggerManual,
	})
	ctx, cancel := context.WithCancel(context.Background())
	engine := NewRunEngine(store, ExecutorRegistry{
		NodeHumanConfirm: nodeExecutorFunc(func(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error) {
			cancel()
			return nil, WaitError{Message: "wait", Output: NodeOutput{"approved": false}}
		}),
	})

	err := engine.Run(ctx, run.ID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
	snapshot, ok := store.GetRun(run.ID)
	if !ok {
		t.Fatal("expected run snapshot")
	}
	if snapshot.Status != RunStatusCancelled {
		t.Fatalf("run status = %q, want %q", snapshot.Status, RunStatusCancelled)
	}
	if runEventCountForNode(snapshot.Events, RunEventNodeWaiting, "node-confirm") != 0 {
		t.Fatalf("node waiting events = %#v", snapshot.Events)
	}
}

func runNodeByIDForTest(t *testing.T, run Run, nodeID string) RunNode {
	t.Helper()
	for _, node := range run.Nodes {
		if node.NodeID == nodeID {
			return node
		}
	}
	t.Fatalf("run node %q not found in %#v", nodeID, run.Nodes)
	return RunNode{}
}

func runEventCountForNode(events []RunEvent, eventType string, nodeID string) int {
	count := 0
	for _, event := range events {
		if event.Type == eventType && event.NodeID == nodeID {
			count++
		}
	}
	return count
}

type nodeExecutorFunc func(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error)

func (f nodeExecutorFunc) Execute(ctx context.Context, req NodeExecuteRequest, emit NodeEventSink) (NodeOutput, error) {
	return f(ctx, req, emit)
}
