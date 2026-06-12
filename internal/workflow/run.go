package workflow

import "time"

type RunStatus string

const (
	RunStatusQueued    RunStatus = "queued"
	RunStatusRunning   RunStatus = "running"
	RunStatusWaiting   RunStatus = "waiting"
	RunStatusSucceeded RunStatus = "succeeded"
	RunStatusFailed    RunStatus = "failed"
	RunStatusBlocked   RunStatus = "blocked"
	RunStatusCancelled RunStatus = "cancelled"
)

type RunNodeStatus string

const (
	RunNodeStatusPending   RunNodeStatus = "pending"
	RunNodeStatusRunning   RunNodeStatus = "running"
	RunNodeStatusWaiting   RunNodeStatus = "waiting"
	RunNodeStatusSucceeded RunNodeStatus = "succeeded"
	RunNodeStatusFailed    RunNodeStatus = "failed"
	RunNodeStatusBlocked   RunNodeStatus = "blocked"
	RunNodeStatusSkipped   RunNodeStatus = "skipped"
	RunNodeStatusCancelled RunNodeStatus = "cancelled"
)

type RunTrigger string

const (
	RunTriggerManual      RunTrigger = "manual"
	RunTriggerSubWorkflow RunTrigger = "sub_workflow"
	RunTriggerWebhook     RunTrigger = "webhook"
	RunTriggerCron        RunTrigger = "cron"
)

const (
	RunEventRunQueued     = "run.queued"
	RunEventRunStarted    = "run.started"
	RunEventRunWaiting    = "run.waiting"
	RunEventRunCompleted  = "run.completed"
	RunEventRunFailed     = "run.failed"
	RunEventRunCancelled  = "run.cancelled"
	RunEventNodePending   = "node.pending"
	RunEventNodeStarted   = "node.started"
	RunEventNodeInput     = "node.input"
	RunEventNodeLog       = "node.log"
	RunEventNodeOutput    = "node.output"
	RunEventNodeSucceeded = "node.succeeded"
	RunEventNodeFailed    = "node.failed"
	RunEventNodeBlocked   = "node.blocked"
	RunEventNodeWaiting   = "node.waiting"
	RunEventNodeSkipped   = "node.skipped"
)

type Run struct {
	ID               string         `json:"id"`
	WorkflowID       string         `json:"workflow_id"`
	WorkflowSnapshot Workflow       `json:"workflow_snapshot"`
	Status           RunStatus      `json:"status"`
	Trigger          RunTrigger     `json:"trigger"`
	Input            map[string]any `json:"input,omitempty"`
	Summary          string         `json:"summary,omitempty"`
	Error            string         `json:"error,omitempty"`
	Nodes            []RunNode      `json:"nodes"`
	Events           []RunEvent     `json:"events,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
	StartedAt        *time.Time     `json:"started_at,omitempty"`
	CompletedAt      *time.Time     `json:"completed_at,omitempty"`
}

type RunNode struct {
	RunID       string            `json:"run_id"`
	NodeID      string            `json:"node_id"`
	Title       string            `json:"title"`
	Type        NodeType          `json:"type"`
	Status      RunNodeStatus     `json:"status"`
	Input       map[string]any    `json:"input,omitempty"`
	Output      map[string]any    `json:"output,omitempty"`
	Logs        []string          `json:"logs,omitempty"`
	Error       string            `json:"error,omitempty"`
	ExternalRef map[string]string `json:"external_ref,omitempty"`
	OutputRefs  []OutputRef       `json:"output_refs,omitempty"`
	StartedAt   *time.Time        `json:"started_at,omitempty"`
	CompletedAt *time.Time        `json:"completed_at,omitempty"`
	DurationMS  int64             `json:"duration_ms,omitempty"`
}

type OutputCaptureStatus string

const (
	OutputCaptureStored  OutputCaptureStatus = "stored"
	OutputCaptureSkipped OutputCaptureStatus = "skipped"
	OutputCaptureFailed  OutputCaptureStatus = "failed"
)

type OutputRef struct {
	PortID   string              `json:"port_id,omitempty"`
	Type     IOType              `json:"type"`
	Status   OutputCaptureStatus `json:"status"`
	AssetID  string              `json:"asset_id,omitempty"`
	ResultID string              `json:"result_id,omitempty"`
	URI      string              `json:"uri,omitempty"`
	Error    string              `json:"error,omitempty"`
}

type RunEvent struct {
	RunID     string         `json:"run_id"`
	Sequence  uint64         `json:"sequence"`
	Type      string         `json:"type"`
	NodeID    string         `json:"node_id,omitempty"`
	Payload   map[string]any `json:"payload,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

type CreateRunRequest struct {
	Workflow  Workflow
	Trigger   RunTrigger
	Input     map[string]any
	CreatedAt time.Time
}

type ResumeNodeRequest struct {
	Approved bool   `json:"approved"`
	Comment  string `json:"comment,omitempty"`
}
