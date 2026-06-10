package workflow

import "time"

type Status string

const (
	StatusDraft    Status = "draft"
	StatusEnabled  Status = "enabled"
	StatusDisabled Status = "disabled"
)

type Source string

const (
	SourceAgentDraft Source = "agent_draft"
	SourceManual     Source = "manual"
)

type NodeType string

const (
	NodeTriggerManual    NodeType = "trigger.manual"
	NodeConditionIf      NodeType = "condition.if"
	NodeAutomationAction NodeType = "automation.action"
	NodeAgentStep        NodeType = "agent.step"
	NodeSearchStep       NodeType = "search.step"
	NodeHumanConfirm     NodeType = "human.confirm"
	NodeOutputNotify     NodeType = "output.notify"
	NodeHTTPRequest      NodeType = "http.request"
	NodeSwitch           NodeType = "switch.multi"
	NodeDataSet          NodeType = "data.set"
	NodeDelay            NodeType = "control.delay"
	NodeLLM              NodeType = "llm.chat"
	NodeWorkflowCall     NodeType = "workflow.call"
	NodeForEach          NodeType = "workflow.foreach"
)

type NodeStatus string

const (
	NodeStatusReady       NodeStatus = "ready"
	NodeStatusNeedsConfig NodeStatus = "needs_config"
	NodeStatusUnsupported NodeStatus = "unsupported"
)

type Position struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type Node struct {
	ID       string         `json:"id"`
	Type     NodeType       `json:"type"`
	Title    string         `json:"title"`
	Summary  string         `json:"summary,omitempty"`
	Position Position       `json:"position"`
	Status   NodeStatus     `json:"status"`
	Config   map[string]any `json:"config,omitempty"`
}

type Edge struct {
	ID           string `json:"id"`
	SourceNodeID string `json:"source_node_id"`
	TargetNodeID string `json:"target_node_id"`
	Label        string `json:"label,omitempty"`
}

type Workflow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Status      Status    `json:"status"`
	Source      Source    `json:"source"`
	Nodes       []Node    `json:"nodes"`
	Edges       []Edge    `json:"edges"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
