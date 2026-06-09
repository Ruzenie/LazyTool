package workflow

import "testing"

func TestBuildPreviewPlanIncludesReadyAutomationNodes(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Open docs",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-open-url",
			Type:   NodeAutomationAction,
			Title:  "Open docs",
			Status: NodeStatusReady,
			Config: map[string]any{
				"capability": "browser.open_url",
				"url":        "https://example.com/docs",
			},
		}},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 1 {
		t.Fatalf("preview nodes = %#v", plan.Nodes)
	}
	got := plan.Nodes[0]
	if got.NodeID != "node-open-url" || got.Action.Type != "automation_request" {
		t.Fatalf("preview node = %#v", got)
	}
	if got.Action.Payload["capability"] != "browser.open_url" || got.Action.Payload["url"] != "https://example.com/docs" {
		t.Fatalf("payload = %#v", got.Action.Payload)
	}
	if len(plan.Blocked) != 0 {
		t.Fatalf("blocked = %#v", plan.Blocked)
	}
}

func TestBuildPreviewPlanReportsMissingConfig(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Open app",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-open-app",
			Type:   NodeAutomationAction,
			Title:  "Open app",
			Status: NodeStatusNeedsConfig,
			Config: map[string]any{"capability": "macos.open_app"},
		}},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 0 {
		t.Fatalf("preview nodes = %#v", plan.Nodes)
	}
	if len(plan.Blocked) != 1 || plan.Blocked[0].NodeID != "node-open-app" {
		t.Fatalf("blocked = %#v", plan.Blocked)
	}
	if plan.Blocked[0].Reason != "target is required" {
		t.Fatalf("reason = %q", plan.Blocked[0].Reason)
	}
}

func TestBuildPreviewPlanSetsTargetForOpenApp(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Open app",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-open-app",
			Type:   NodeAutomationAction,
			Title:  "Open app",
			Status: NodeStatusReady,
			Config: map[string]any{
				"capability": "macos.open_app",
				"target":     "Calendar",
			},
		}},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 1 {
		t.Fatalf("preview nodes = %#v", plan.Nodes)
	}
	if plan.Nodes[0].Action.Target != "Calendar" {
		t.Fatalf("target = %q, want Calendar", plan.Nodes[0].Action.Target)
	}
}

func TestBuildPreviewPlanMarksAgentNodeUnsupportedForPreview(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Ask agent",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-agent",
			Type:   NodeAgentStep,
			Title:  "Summarize",
			Status: NodeStatusReady,
			Config: map[string]any{"goal": "Summarize current task"},
		}},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 0 {
		t.Fatalf("preview nodes = %#v", plan.Nodes)
	}
	if len(plan.Blocked) != 1 || plan.Blocked[0].Reason != "node type is not previewable in v1" {
		t.Fatalf("blocked = %#v", plan.Blocked)
	}
}
