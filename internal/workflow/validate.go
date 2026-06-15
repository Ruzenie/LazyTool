package workflow

import (
	"fmt"
	"strings"
)

func (w Workflow) Validate() error {
	if err := validateIdentifier("workflow id", w.ID); err != nil {
		return err
	}
	if strings.TrimSpace(w.Name) == "" {
		return fmt.Errorf("workflow name is required")
	}
	if !validWorkflowStatus(w.Status) {
		return fmt.Errorf("invalid workflow status %q", w.Status)
	}
	if !validWorkflowSource(w.Source) {
		return fmt.Errorf("invalid workflow source %q", w.Source)
	}
	nodeIDs := map[string]bool{}
	for _, node := range w.Nodes {
		if err := validateIdentifier("node id", node.ID); err != nil {
			return err
		}
		if nodeIDs[node.ID] {
			return fmt.Errorf("duplicate node id %q", node.ID)
		}
		nodeIDs[node.ID] = true
		if !validNodeType(node.Type) {
			return fmt.Errorf("invalid node type %q", node.Type)
		}
		if strings.TrimSpace(node.Title) == "" {
			return fmt.Errorf("node %q title is required", node.ID)
		}
		if !validNodeStatus(node.Status) {
			return fmt.Errorf("node %q invalid status %q", node.ID, node.Status)
		}
		if err := validatePorts(node.ID, "input", node.InputPorts); err != nil {
			return err
		}
		if err := validatePorts(node.ID, "output", node.OutputPorts); err != nil {
			return err
		}
	}
	edgeIDs := map[string]bool{}
	for _, edge := range w.Edges {
		if err := validateIdentifier("edge id", edge.ID); err != nil {
			return err
		}
		if err := validateIdentifier("edge source node id", edge.SourceNodeID); err != nil {
			return fmt.Errorf("edge %q %w", edge.ID, err)
		}
		if err := validateIdentifier("edge target node id", edge.TargetNodeID); err != nil {
			return fmt.Errorf("edge %q %w", edge.ID, err)
		}
		if edgeIDs[edge.ID] {
			return fmt.Errorf("duplicate edge id %q", edge.ID)
		}
		edgeIDs[edge.ID] = true
		if !nodeIDs[edge.SourceNodeID] {
			return fmt.Errorf("edge %q missing source node %q", edge.ID, edge.SourceNodeID)
		}
		if !nodeIDs[edge.TargetNodeID] {
			return fmt.Errorf("edge %q missing target node %q", edge.ID, edge.TargetNodeID)
		}
	}
	return nil
}

func validatePorts(nodeID, direction string, ports []Port) error {
	ids := map[string]bool{}
	for _, port := range ports {
		if err := validateIdentifier("port id", port.ID); err != nil {
			return fmt.Errorf("node %q %s %w", nodeID, direction, err)
		}
		if ids[port.ID] {
			return fmt.Errorf("node %q duplicate %s port id %q", nodeID, direction, port.ID)
		}
		ids[port.ID] = true
		if !validIOType(port.Type) {
			return fmt.Errorf("node %q %s port %q invalid type %q", nodeID, direction, port.ID, port.Type)
		}
	}
	return nil
}

func validateIdentifier(label, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("%s is required", label)
	}
	if trimmed != value {
		return fmt.Errorf("%s has leading or trailing whitespace", label)
	}
	return nil
}

func Normalize(w Workflow) Workflow {
	w.Nodes = copyNodes(w.Nodes)
	w.Edges = copyEdges(w.Edges)
	if w.Status == "" {
		w.Status = StatusDraft
	}
	if w.Source == "" {
		w.Source = SourceManual
	}
	for index := range w.Nodes {
		if w.Nodes[index].Config == nil {
			w.Nodes[index].Config = map[string]any{}
		}
		w.Nodes[index].Status = NormalizeNodeStatus(w.Nodes[index])
	}
	return w
}

func copyNodes(nodes []Node) []Node {
	if nodes == nil {
		return nil
	}
	copied := make([]Node, len(nodes))
	for index, node := range nodes {
		copied[index] = node
		if node.Config != nil {
			copied[index].Config = make(map[string]any, len(node.Config))
			for key, value := range node.Config {
				copied[index].Config[key] = value
			}
		}
		copied[index].InputPorts = copyPorts(node.InputPorts)
		copied[index].OutputPorts = copyPorts(node.OutputPorts)
	}
	return copied
}

func copyPorts(ports []Port) []Port {
	if ports == nil {
		return nil
	}
	copied := make([]Port, len(ports))
	copy(copied, ports)
	return copied
}

func copyEdges(edges []Edge) []Edge {
	if edges == nil {
		return nil
	}
	copied := make([]Edge, len(edges))
	copy(copied, edges)
	return copied
}

func NormalizeNodeStatus(node Node) NodeStatus {
	if node.Status == NodeStatusUnsupported {
		return NodeStatusUnsupported
	}
	if templateID := configString(node.Config, "template_id"); templateID != "" {
		tmpl, ok := TemplateByID(templateID)
		if !ok || tmpl.NodeType != node.Type {
			return NodeStatusUnsupported
		}
		if len(RequiredFieldsMissing(tmpl, node.Config)) > 0 {
			return NodeStatusNeedsConfig
		}
		return NodeStatusReady
	}
	if tmpl, ok := TemplateForNode(node); ok {
		if len(RequiredFieldsMissing(tmpl, node.Config)) > 0 {
			return NodeStatusNeedsConfig
		}
		return NodeStatusReady
	}
	switch node.Type {
	case NodeAutomationAction:
		capability := configString(node.Config, "capability")
		switch capability {
		case "macos.open_app":
			if configString(node.Config, "target") == "" {
				return NodeStatusNeedsConfig
			}
			return NodeStatusReady
		case "browser.open_url":
			if configString(node.Config, "url") == "" {
				return NodeStatusNeedsConfig
			}
			return NodeStatusReady
		case "shortcut.run":
			if configString(node.Config, "target") == "" && configString(node.Config, "shortcut") == "" {
				return NodeStatusNeedsConfig
			}
			return NodeStatusReady
		case "dev.run_cli_task":
			if configString(node.Config, "prompt") == "" {
				return NodeStatusNeedsConfig
			}
			return NodeStatusReady
		default:
			if capability == "" {
				return NodeStatusNeedsConfig
			}
			return NodeStatusUnsupported
		}
	case NodeAgentStep, NodeSearchStep, NodeConditionIf, NodeHumanConfirm, NodeTriggerManual, NodeOutputNotify, NodeHTTPRequest, NodeSwitch, NodeDataSet, NodeDelay, NodeLLM, NodeWorkflowCall, NodeForEach:
		if node.Type == NodeAgentStep && configString(node.Config, "goal") == "" {
			return NodeStatusNeedsConfig
		}
		if node.Type == NodeHTTPRequest && (configString(node.Config, "method") == "" || configString(node.Config, "url") == "") {
			return NodeStatusNeedsConfig
		}
		if node.Type == NodeDelay && configString(node.Config, "seconds") == "" {
			return NodeStatusNeedsConfig
		}
		if node.Type == NodeLLM && configString(node.Config, "prompt") == "" {
			return NodeStatusNeedsConfig
		}
		if node.Type == NodeWorkflowCall && configString(node.Config, "workflow_id") == "" {
			return NodeStatusNeedsConfig
		}
		if node.Type == NodeForEach && configString(node.Config, "items") == "" {
			return NodeStatusNeedsConfig
		}
		return NodeStatusReady
	default:
		return NodeStatusUnsupported
	}
}

func configString(config map[string]any, key string) string {
	if config == nil {
		return ""
	}
	value, ok := config[key]
	if !ok || value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func validWorkflowStatus(status Status) bool {
	switch status {
	case StatusDraft, StatusEnabled, StatusDisabled:
		return true
	default:
		return false
	}
}

func validWorkflowSource(source Source) bool {
	switch source {
	case SourceAgentDraft, SourceManual:
		return true
	default:
		return false
	}
}

func validNodeType(nodeType NodeType) bool {
	switch nodeType {
	case NodeTriggerManual, NodeConditionIf, NodeAutomationAction, NodeAgentStep, NodeSearchStep, NodeHumanConfirm, NodeOutputNotify, NodeHTTPRequest, NodeSwitch, NodeDataSet, NodeDelay, NodeLLM, NodeWorkflowCall, NodeForEach:
		return true
	default:
		return false
	}
}

func validNodeStatus(status NodeStatus) bool {
	switch status {
	case NodeStatusReady, NodeStatusNeedsConfig, NodeStatusUnsupported:
		return true
	default:
		return false
	}
}

func validIOType(ioType IOType) bool {
	switch ioType {
	case IOTypeText, IOTypeReport, IOTypeJSON, IOTypeImage, IOTypeFile, IOTypeFolder, IOTypeAsset, IOTypeAssetList, IOTypeURL:
		return true
	default:
		return false
	}
}
