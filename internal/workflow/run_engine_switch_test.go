package workflow

import (
	"context"
	"strings"
	"testing"
)

func TestRunEngineSwitchExecutesSelectedBranchOnly(t *testing.T) {
	store := NewRunStore()
	run := store.CreateRun(CreateRunRequest{
		Workflow: Workflow{
			ID:     "workflow-switch",
			Name:   "Switch branch",
			Status: StatusDraft,
			Source: SourceManual,
			Nodes: []Node{
				{ID: "node-start", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady},
				{
					ID:     "node-switch",
					Type:   NodeSwitch,
					Title:  "Switch",
					Status: NodeStatusReady,
					Config: map[string]any{
						"cases": map[string]any{
							"manual": `nodes.node-start.output.trigger == "manual"`,
							"auto":   `nodes.node-start.output.trigger == "auto"`,
						},
					},
				},
				{ID: "node-manual", Type: NodeOutputNotify, Title: "Manual", Status: NodeStatusReady, Config: map[string]any{"message": "manual branch"}},
				{ID: "node-auto", Type: NodeOutputNotify, Title: "Auto", Status: NodeStatusReady, Config: map[string]any{"message": "auto branch"}},
				{ID: "node-else", Type: NodeOutputNotify, Title: "Else", Status: NodeStatusReady, Config: map[string]any{"message": "else branch"}},
			},
			Edges: []Edge{
				{ID: "edge-start-switch", SourceNodeID: "node-start", TargetNodeID: "node-switch"},
				{ID: "edge-switch-manual", SourceNodeID: "node-switch", TargetNodeID: "node-manual", Label: "manual"},
				{ID: "edge-switch-auto", SourceNodeID: "node-switch", TargetNodeID: "node-auto", Label: "auto"},
				{ID: "edge-switch-else", SourceNodeID: "node-switch", TargetNodeID: "node-else", Label: "else"},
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
	switchNode := runNodeByIDForTest(t, snapshot, "node-switch")
	if switchNode.Output["selected_case"] != "manual" {
		t.Fatalf("switch output = %#v, want selected_case=manual", switchNode.Output)
	}
	if got := runNodeByIDForTest(t, snapshot, "node-manual").Status; got != RunNodeStatusSucceeded {
		t.Fatalf("manual branch status = %q, want succeeded", got)
	}
	if got := runNodeByIDForTest(t, snapshot, "node-auto").Status; got != RunNodeStatusSkipped {
		t.Fatalf("auto branch status = %q, want skipped", got)
	}
	if got := runNodeByIDForTest(t, snapshot, "node-else").Status; got != RunNodeStatusSkipped {
		t.Fatalf("else branch status = %q, want skipped", got)
	}
	if got := strings.Join(delivered, "\n"); got != "manual branch" {
		t.Fatalf("delivered = %#v, want only manual branch", delivered)
	}
}
