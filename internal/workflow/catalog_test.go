package workflow

import "testing"

func TestCatalogTemplatesContainWorkflowNodeCapabilities(t *testing.T) {
	want := []string{
		"trigger.manual",
		"control.condition",
		"control.human_confirm",
		"macos.open_app",
		"macos.read_frontmost_context",
		"browser.open_url",
		"search.local",
		"search.web",
		"agent.codex",
		"agent.claude_code",
		"agent.opencode",
		"dev.run_cli_task",
		"internal.create_discussion",
		"internal.refresh_devices",
		"internal.refresh_tasks",
		"internal.kill_process",
		"output.notification",
	}
	seen := map[string]bool{}
	for _, tmpl := range CatalogTemplates() {
		if seen[tmpl.ID] {
			t.Fatalf("duplicate template id %q", tmpl.ID)
		}
		seen[tmpl.ID] = true
	}
	for _, id := range want {
		if !seen[id] {
			t.Fatalf("missing template %q in %#v", id, seen)
		}
	}
}

func TestNormalizeNodeStatusUsesCatalogRequiredFields(t *testing.T) {
	node := Node{
		ID:    "node-codex",
		Type:  NodeAgentStep,
		Title: "Codex",
		Config: map[string]any{
			"template_id": "agent.codex",
			"executor":    "codex",
			"mode":        "headless",
		},
	}

	if got := NormalizeNodeStatus(node); got != NodeStatusNeedsConfig {
		t.Fatalf("status = %q, want %q", got, NodeStatusNeedsConfig)
	}

	node.Config["prompt"] = "Summarize this repository"
	if got := NormalizeNodeStatus(node); got != NodeStatusReady {
		t.Fatalf("status = %q, want %q", got, NodeStatusReady)
	}
}

func TestTemplateForNodeFallsBackToCapability(t *testing.T) {
	node := Node{
		ID:    "node-open-url",
		Type:  NodeAutomationAction,
		Title: "Open URL",
		Config: map[string]any{
			"capability": "browser.open_url",
			"url":        "https://example.com",
		},
	}

	tmpl, ok := TemplateForNode(node)
	if !ok {
		t.Fatal("expected template for browser.open_url")
	}
	if tmpl.ID != "browser.open_url" {
		t.Fatalf("template id = %q", tmpl.ID)
	}
}
