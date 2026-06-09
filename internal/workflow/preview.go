package workflow

type PreviewAction struct {
	Type    string            `json:"type"`
	Target  string            `json:"target,omitempty"`
	Payload map[string]string `json:"payload,omitempty"`
}

type PreviewNode struct {
	NodeID string        `json:"node_id"`
	Title  string        `json:"title"`
	Action PreviewAction `json:"action"`
}

type BlockedNode struct {
	NodeID string `json:"node_id"`
	Title  string `json:"title"`
	Reason string `json:"reason"`
}

type PreviewPlan struct {
	Nodes   []PreviewNode `json:"nodes"`
	Blocked []BlockedNode `json:"blocked"`
}

func BuildPreviewPlan(wf Workflow) PreviewPlan {
	wf = Normalize(wf)
	plan := PreviewPlan{
		Nodes:   []PreviewNode{},
		Blocked: []BlockedNode{},
	}
	for _, node := range wf.Nodes {
		if node.Type != NodeAutomationAction {
			plan.Blocked = append(plan.Blocked, BlockedNode{
				NodeID: node.ID,
				Title:  node.Title,
				Reason: "node type is not previewable in v1",
			})
			continue
		}
		action, reason, ok := automationPreviewAction(node)
		if !ok {
			plan.Blocked = append(plan.Blocked, BlockedNode{
				NodeID: node.ID,
				Title:  node.Title,
				Reason: reason,
			})
			continue
		}
		plan.Nodes = append(plan.Nodes, PreviewNode{
			NodeID: node.ID,
			Title:  node.Title,
			Action: action,
		})
	}
	return plan
}

func automationPreviewAction(node Node) (PreviewAction, string, bool) {
	capability := configString(node.Config, "capability")
	if capability == "" {
		return PreviewAction{}, "capability is required", false
	}
	payload := map[string]string{
		"capability": capability,
		"device_id":  firstNonEmpty(configString(node.Config, "device_id"), "local-mac"),
	}
	actionTarget := ""
	switch capability {
	case "macos.open_app":
		target := configString(node.Config, "target")
		if target == "" {
			return PreviewAction{}, "target is required", false
		}
		payload["target"] = target
		actionTarget = target
	case "browser.open_url":
		url := configString(node.Config, "url")
		if url == "" {
			return PreviewAction{}, "url is required", false
		}
		payload["url"] = url
	case "shortcut.run":
		target := firstNonEmpty(configString(node.Config, "target"), configString(node.Config, "shortcut"))
		if target == "" {
			return PreviewAction{}, "shortcut is required", false
		}
		payload["target"] = target
		actionTarget = target
	case "dev.run_cli_task":
		prompt := configString(node.Config, "prompt")
		if prompt == "" {
			return PreviewAction{}, "prompt is required", false
		}
		payload["prompt"] = prompt
		if target := configString(node.Config, "target"); target != "" {
			payload["target"] = target
			actionTarget = target
		}
		if workdir := configString(node.Config, "workdir"); workdir != "" {
			payload["workdir"] = workdir
		}
	default:
		return PreviewAction{}, "capability is not supported for preview", false
	}
	return PreviewAction{Type: "automation_request", Target: actionTarget, Payload: payload}, "", true
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
