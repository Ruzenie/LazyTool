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

func TestBuildPreviewPlanBlocksUnsupportedTemplateNode(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Unsupported template",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-unknown",
			Type:   NodeAutomationAction,
			Title:  "Unknown",
			Status: NodeStatusReady,
			Config: map[string]any{
				"template_id": "unknown.template",
				"capability":  "browser.open_url",
				"url":         "https://example.com",
			},
		}},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 0 {
		t.Fatalf("preview nodes = %#v", plan.Nodes)
	}
	if len(plan.Blocked) != 1 || plan.Blocked[0].Reason != "node is unsupported" {
		t.Fatalf("blocked = %#v", plan.Blocked)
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

func TestBuildPreviewPlanIncludesAgentExecutorNode(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Ask agent",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{{
			ID:     "node-agent",
			Type:   NodeAgentStep,
			Title:  "Codex",
			Status: NodeStatusReady,
			Config: map[string]any{
				"template_id": "agent.codex",
				"executor":    "codex",
				"mode":        "headless",
				"prompt":      "Summarize current task",
				"workdir":     "/tmp/project",
			},
		}},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 1 {
		t.Fatalf("preview nodes = %#v", plan.Nodes)
	}
	action := plan.Nodes[0].Action
	if action.Type != "run_executor" {
		t.Fatalf("action = %#v", action)
	}
	if action.Payload["executor"] != "codex" || action.Payload["mode"] != "headless" || action.Payload["prompt"] != "Summarize current task" || action.Payload["workdir"] != "/tmp/project" {
		t.Fatalf("payload = %#v", action.Payload)
	}
	if len(plan.Blocked) != 0 {
		t.Fatalf("blocked = %#v", plan.Blocked)
	}
}

func TestBuildPreviewPlanIncludesSearchAndInternalNodes(t *testing.T) {
	wf := Workflow{
		ID:     "workflow-1",
		Name:   "Search and refresh",
		Status: StatusDraft,
		Source: SourceManual,
		Nodes: []Node{
			{
				ID:     "node-search",
				Type:   NodeSearchStep,
				Title:  "Local Search",
				Status: NodeStatusReady,
				Config: map[string]any{
					"template_id": "search.local",
					"query":       "recent tasks",
				},
			},
			{
				ID:     "node-refresh",
				Type:   NodeAutomationAction,
				Title:  "Refresh Devices",
				Status: NodeStatusReady,
				Config: map[string]any{
					"template_id":     "internal.refresh_devices",
					"internal_action": "refresh_devices",
				},
			},
			{
				ID:     "node-notify",
				Type:   NodeOutputNotify,
				Title:  "Notify",
				Status: NodeStatusReady,
				Config: map[string]any{
					"template_id": "output.notification",
					"message":     "Workflow finished",
				},
			},
		},
	}

	plan := BuildPreviewPlan(wf)

	if len(plan.Nodes) != 3 {
		t.Fatalf("preview nodes = %#v blocked=%#v", plan.Nodes, plan.Blocked)
	}
	if plan.Nodes[0].Action.Type != "automation_request" || plan.Nodes[0].Action.Payload["capability"] != "search.local" || plan.Nodes[0].Action.Payload["query"] != "recent tasks" {
		t.Fatalf("search action = %#v", plan.Nodes[0].Action)
	}
	if plan.Nodes[1].Action.Type != "refresh" || plan.Nodes[1].Action.Target != "devices" {
		t.Fatalf("refresh action = %#v", plan.Nodes[1].Action)
	}
	if plan.Nodes[2].Action.Type != "notify" || plan.Nodes[2].Action.Payload["message"] != "Workflow finished" {
		t.Fatalf("notify action = %#v", plan.Nodes[2].Action)
	}
}
