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
	plan := newPreviewPlan()
	if len(wf.Edges) > 0 {
		return buildConnectedPreviewPlan(wf)
	}

	for _, node := range wf.Nodes {
		appendPreviewForNode(&plan, node)
	}
	return plan
}

func buildConnectedPreviewPlan(wf Workflow) PreviewPlan {
	plan := newPreviewPlan()
	nodesByID := make(map[string]Node, len(wf.Nodes))
	incomingRemaining := make(map[string]int, len(wf.Nodes))
	outgoing := make(map[string][]string, len(wf.Nodes))
	for _, node := range wf.Nodes {
		nodesByID[node.ID] = node
		incomingRemaining[node.ID] = 0
	}
	for _, edge := range wf.Edges {
		if _, ok := nodesByID[edge.SourceNodeID]; !ok {
			continue
		}
		if _, ok := nodesByID[edge.TargetNodeID]; !ok {
			continue
		}
		outgoing[edge.SourceNodeID] = append(outgoing[edge.SourceNodeID], edge.TargetNodeID)
		incomingRemaining[edge.TargetNodeID]++
	}

	queue := previewStartNodeIDs(wf, incomingRemaining)
	enqueued := make(map[string]bool, len(queue))
	for _, id := range queue {
		enqueued[id] = true
	}
	processed := map[string]bool{}

	for len(queue) > 0 {
		nodeID := queue[0]
		queue = queue[1:]
		if processed[nodeID] {
			continue
		}
		node, ok := nodesByID[nodeID]
		if !ok {
			continue
		}
		processed[nodeID] = true
		if !appendPreviewForNode(&plan, node) {
			continue
		}
		for _, targetID := range outgoing[nodeID] {
			incomingRemaining[targetID]--
			if incomingRemaining[targetID] <= 0 && !processed[targetID] && !enqueued[targetID] {
				queue = append(queue, targetID)
				enqueued[targetID] = true
			}
		}
	}

	return plan
}

func newPreviewPlan() PreviewPlan {
	return PreviewPlan{
		Nodes:   []PreviewNode{},
		Blocked: []BlockedNode{},
	}
}

func appendPreviewForNode(plan *PreviewPlan, node Node) bool {
	action, reason, ok := previewAction(node)
	if !ok {
		if reason != "" {
			plan.Blocked = append(plan.Blocked, BlockedNode{
				NodeID: node.ID,
				Title:  node.Title,
				Reason: reason,
			})
			return false
		}
		return true
	}
	plan.Nodes = append(plan.Nodes, PreviewNode{
		NodeID: node.ID,
		Title:  node.Title,
		Action: action,
	})
	return true
}

func previewStartNodeIDs(wf Workflow, incomingRemaining map[string]int) []string {
	starts := []string{}
	for _, node := range wf.Nodes {
		if node.Type == NodeTriggerManual {
			starts = append(starts, node.ID)
		}
	}
	if len(starts) > 0 {
		return starts
	}
	for _, node := range wf.Nodes {
		if incomingRemaining[node.ID] == 0 {
			starts = append(starts, node.ID)
		}
	}
	if len(starts) > 0 {
		return starts
	}
	if len(wf.Nodes) > 0 {
		return []string{wf.Nodes[0].ID}
	}
	return starts
}

func previewAction(node Node) (PreviewAction, string, bool) {
	if node.Status == NodeStatusUnsupported {
		return PreviewAction{}, "node is unsupported", false
	}
	switch node.Type {
	case NodeTriggerManual:
		return PreviewAction{}, "", false
	case NodeAutomationAction:
		if configString(node.Config, "internal_action") != "" {
			return internalPreviewAction(node)
		}
		return automationPreviewAction(node)
	case NodeAgentStep:
		return agentPreviewAction(node)
	case NodeSearchStep:
		return searchPreviewAction(node)
	case NodeOutputNotify:
		return notifyPreviewAction(node)
	case NodeHumanConfirm:
		return humanConfirmPreviewAction(node)
	case NodeConditionIf:
		if configString(node.Config, "expression") == "" {
			return PreviewAction{}, "expression is required", false
		}
		return PreviewAction{Type: "condition", Payload: map[string]string{"expression": configString(node.Config, "expression")}}, "", true
	default:
		return PreviewAction{}, "node type is not previewable", false
	}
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
	case "macos.read_frontmost_context":
		actionTarget = "frontmost"
	default:
		return PreviewAction{}, "capability is not supported for preview", false
	}
	return PreviewAction{Type: "automation_request", Target: actionTarget, Payload: payload}, "", true
}

func agentPreviewAction(node Node) (PreviewAction, string, bool) {
	executor := firstNonEmpty(configString(node.Config, "executor"), executorForTemplate(configString(node.Config, "template_id")))
	if executor == "" {
		return PreviewAction{}, "executor is required", false
	}
	prompt := configString(node.Config, "prompt")
	if prompt == "" {
		return PreviewAction{}, "prompt is required", false
	}
	mode := firstNonEmpty(configString(node.Config, "mode"), "headless")
	payload := map[string]string{
		"executor": executor,
		"prompt":   prompt,
		"mode":     mode,
	}
	if workdir := configString(node.Config, "workdir"); workdir != "" {
		payload["workdir"] = workdir
	}
	if timeout := configString(node.Config, "timeout_seconds"); timeout != "" {
		payload["timeout_seconds"] = timeout
	}
	return PreviewAction{Type: "run_executor", Target: executor, Payload: payload}, "", true
}

func searchPreviewAction(node Node) (PreviewAction, string, bool) {
	capability := searchCapability(node)
	if capability == "" {
		return PreviewAction{}, "search capability is required", false
	}
	query := configString(node.Config, "query")
	if query == "" {
		return PreviewAction{}, "query is required", false
	}
	payload := map[string]string{
		"capability": capability,
		"query":      query,
		"device_id":  firstNonEmpty(configString(node.Config, "device_id"), "local-mac"),
	}
	if scope := configString(node.Config, "scope"); scope != "" {
		payload["scope"] = scope
	}
	if maxResults := configString(node.Config, "max_results"); maxResults != "" {
		payload["max_results"] = maxResults
	}
	return PreviewAction{Type: "automation_request", Payload: payload}, "", true
}

func internalPreviewAction(node Node) (PreviewAction, string, bool) {
	action := configString(node.Config, "internal_action")
	switch action {
	case "create_discussion":
		topic := configString(node.Config, "topic")
		if topic == "" {
			return PreviewAction{}, "topic is required", false
		}
		payload := map[string]string{"topic": topic}
		if rounds := configString(node.Config, "max_rounds"); rounds != "" {
			payload["max_rounds"] = rounds
		}
		return PreviewAction{Type: "start_discussion", Payload: payload}, "", true
	case "refresh_devices":
		return PreviewAction{Type: "refresh", Target: "devices"}, "", true
	case "refresh_tasks":
		return PreviewAction{Type: "refresh", Target: "tasks"}, "", true
	case "kill_process":
		pid := configString(node.Config, "pid")
		if pid == "" {
			return PreviewAction{}, "pid is required", false
		}
		payload := map[string]string{"pid": pid}
		if name := configString(node.Config, "name"); name != "" {
			payload["name"] = name
		}
		if deviceID := configString(node.Config, "device_id"); deviceID != "" {
			payload["device_id"] = deviceID
		}
		if force := configString(node.Config, "force"); force != "" {
			payload["force"] = force
		}
		return PreviewAction{Type: "confirm_kill_process", Payload: payload}, "", true
	default:
		return PreviewAction{}, "internal_action is not supported", false
	}
}

func notifyPreviewAction(node Node) (PreviewAction, string, bool) {
	message := firstNonEmpty(configString(node.Config, "message"), configString(node.Config, "note"))
	if message == "" {
		return PreviewAction{}, "message is required", false
	}
	payload := map[string]string{"message": message}
	if title := configString(node.Config, "title"); title != "" {
		payload["title"] = title
	}
	if level := configString(node.Config, "level"); level != "" {
		payload["level"] = level
	}
	return PreviewAction{Type: "notify", Payload: payload}, "", true
}

func humanConfirmPreviewAction(node Node) (PreviewAction, string, bool) {
	message := configString(node.Config, "message")
	if message == "" {
		return PreviewAction{}, "message is required", false
	}
	return PreviewAction{Type: "human_confirm", Payload: map[string]string{"message": message}}, "", true
}

func searchCapability(node Node) string {
	capability := configString(node.Config, "capability")
	if capability == "search.local" || capability == "search.web" {
		return capability
	}
	switch configString(node.Config, "template_id") {
	case "search.local", "search.web":
		return configString(node.Config, "template_id")
	}
	switch configString(node.Config, "scope") {
	case "web", "network":
		return "search.web"
	default:
		return "search.local"
	}
}

func executorForTemplate(templateID string) string {
	switch templateID {
	case "agent.codex":
		return "codex"
	case "agent.claude_code":
		return "claude-code"
	case "agent.opencode":
		return "opencode"
	default:
		return ""
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
