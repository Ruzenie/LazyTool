package workflow

import (
	"strings"
	"testing"
	"time"
)

func TestWorkflowValidateAcceptsMinimalManualWorkflow(t *testing.T) {
	wf := Workflow{
		ID:          "workflow-1",
		Name:        "Morning setup",
		Description: "Open tools for work",
		Status:      StatusDraft,
		Source:      SourceManual,
		Nodes: []Node{{
			ID:       "node-1",
			Type:     NodeTriggerManual,
			Title:    "Start",
			Summary:  "Manual start",
			Position: Position{X: 120, Y: 180},
			Status:   NodeStatusReady,
			Config:   map[string]any{},
		}},
		Edges:     []Edge{},
		CreatedAt: time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC),
	}

	if err := wf.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestWorkflowValidateRejectsDuplicateNodeIDs(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Duplicate nodes",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{
			{ID: "node-1", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady},
			{ID: "node-1", Type: NodeOutputNotify, Title: "Notify", Status: NodeStatusReady},
		},
	}

	err := wf.Validate()
	if err == nil || !strings.Contains(err.Error(), "duplicate node id") {
		t.Fatalf("Validate() error = %v, want duplicate node id", err)
	}
}

func TestWorkflowValidateRejectsEdgesToMissingNodes(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Missing target",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes:  []Node{{ID: "node-1", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady}},
		Edges:  []Edge{{ID: "edge-1", SourceNodeID: "node-1", TargetNodeID: "missing"}},
	}

	err := wf.Validate()
	if err == nil || !strings.Contains(err.Error(), "missing target node") {
		t.Fatalf("Validate() error = %v, want missing target node", err)
	}
}

func TestWorkflowValidateRejectsWhitespacePaddedNodeIDs(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Padded node",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{
			{ID: " node-1 ", Type: NodeTriggerManual, Title: "Start", Status: NodeStatusReady},
			{ID: "node-2", Type: NodeOutputNotify, Title: "Notify", Status: NodeStatusReady},
		},
		Edges: []Edge{{ID: "edge-1", SourceNodeID: "node-1", TargetNodeID: "node-2"}},
	}

	err := wf.Validate()
	if err == nil || !strings.Contains(err.Error(), "node id has leading or trailing whitespace") {
		t.Fatalf("Validate() error = %v, want padded node id", err)
	}
}

func TestNormalizeNodeStatusMarksIncompleteAutomationNode(t *testing.T) {
	node := Node{
		ID:     "node-1",
		Type:   NodeAutomationAction,
		Title:  "Open URL",
		Config: map[string]any{"capability": "browser.open_url"},
	}

	got := NormalizeNodeStatus(node)
	if got != NodeStatusNeedsConfig {
		t.Fatalf("NormalizeNodeStatus() = %q, want %q", got, NodeStatusNeedsConfig)
	}
}

func TestNormalizeDoesNotMutateOriginalWorkflowNodesOrConfig(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Open app",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-1",
			Type:   NodeAutomationAction,
			Title:  "Open app",
			Status: NodeStatusReady,
			Config: map[string]any{"capability": "macos.open_app"},
		}},
	}

	normalized := Normalize(wf)
	normalized.Nodes[0].Config["target"] = "Calendar"

	if wf.Nodes[0].Status != NodeStatusReady {
		t.Fatalf("original status = %q, want %q", wf.Nodes[0].Status, NodeStatusReady)
	}
	if _, ok := wf.Nodes[0].Config["target"]; ok {
		t.Fatalf("original config was mutated: %#v", wf.Nodes[0].Config)
	}
	if normalized.Nodes[0].Status != NodeStatusNeedsConfig {
		t.Fatalf("normalized status = %q, want %q", normalized.Nodes[0].Status, NodeStatusNeedsConfig)
	}
}
