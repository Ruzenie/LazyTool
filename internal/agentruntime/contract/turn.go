package contract

import (
	"fmt"
	"time"
)

const ProtocolVersionV2 = "v2"

const (
	ControlContinueLocalSearch    = "continue_local_search"
	ControlSupplementWithResearch = "supplement_with_research"
	ControlStartDiscussion        = "start_discussion"
	ControlRetryPipeline          = "retry_pipeline"
	ControlSelectSearchTarget     = "select_search_target"
	ControlCreateWorkflowDraft    = "create_workflow_draft"
)

const (
	EventRouteStarted       = "route.started"
	EventRouteDecided       = "route.decided"
	EventPipelineStarted    = "pipeline.started"
	EventSearchStep         = "search.step"
	EventResearchEvent      = "research.event"
	EventActionPreview      = "action.preview"
	EventDiscussionProposal = "discussion.proposal.created"
	EventArtifactCreated    = "artifact.created"
	EventProposalCreated    = "proposal.created"
	EventPipelineCompleted  = "pipeline.completed"
	EventTurnCompleted      = "turn.completed"
	EventTurnError          = "turn.error"
	EventTurnCancelled      = "turn.cancelled"
)

type AgentMessage struct {
	Role    string   `json:"role"`
	Content string   `json:"content"`
	Images  []string `json:"images,omitempty"`
}

type AgentTurnRequest struct {
	ProtocolVersion string            `json:"protocol_version,omitempty"`
	TurnID          string            `json:"turn_id,omitempty"`
	SessionID       string            `json:"session_id,omitempty"`
	Message         string            `json:"message"`
	Images          []string          `json:"images,omitempty"`
	History         []AgentMessage    `json:"history,omitempty"`
	Context         *AgentTurnContext `json:"context,omitempty"`
	ForceKind       IntentKind        `json:"force_kind,omitempty"`
	ForceScope      string            `json:"force_scope,omitempty"`
	AllowNetwork    bool              `json:"allow_network,omitempty"`
	ControlAction   string            `json:"control_action,omitempty"`
}

type AgentTurnContext struct {
	SelectedTarget *AgentTarget   `json:"selected_target,omitempty"`
	PreviousRoute  *AgentRoute    `json:"previous_route,omitempty"`
	Params         map[string]any `json:"params,omitempty"`
}

type AgentTarget struct {
	Type        string `json:"type,omitempty"`
	Title       string `json:"title,omitempty"`
	URI         string `json:"uri,omitempty"`
	Path        string `json:"path,omitempty"`
	SourceTitle string `json:"source_title,omitempty"`
	Summary     string `json:"summary,omitempty"`
}

type AgentRoute struct {
	Kind         IntentKind     `json:"kind"`
	Name         string         `json:"name"`
	Query        string         `json:"query"`
	Reason       string         `json:"reason,omitempty"`
	Scope        string         `json:"scope,omitempty"`
	Tags         []string       `json:"tags,omitempty"`
	AllowNetwork bool           `json:"allow_network,omitempty"`
	Confidence   float64        `json:"confidence,omitempty"`
	Params       map[string]any `json:"params,omitempty"`
}

type TraceItem struct {
	Component string         `json:"component"`
	Message   string         `json:"message"`
	Data      map[string]any `json:"data,omitempty"`
}

type AgentArtifact struct {
	Type    string         `json:"type"`
	ID      string         `json:"id,omitempty"`
	Title   string         `json:"title,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

type AgentProposal struct {
	Type    string         `json:"type"`
	ID      string         `json:"id,omitempty"`
	Title   string         `json:"title,omitempty"`
	Payload map[string]any `json:"payload,omitempty"`
}

type AgentEvidence struct {
	ID      string `json:"id,omitempty"`
	Title   string `json:"title"`
	URI     string `json:"uri,omitempty"`
	Snippet string `json:"snippet,omitempty"`
	Source  string `json:"source,omitempty"`
}

type AgentError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type AgentTurnResult struct {
	ProtocolVersion string          `json:"protocol_version"`
	TurnID          string          `json:"turn_id"`
	Message         string          `json:"message"`
	Route           AgentRoute      `json:"route"`
	Artifacts       []AgentArtifact `json:"artifacts,omitempty"`
	Proposals       []AgentProposal `json:"proposals,omitempty"`
	Evidence        []AgentEvidence `json:"evidence,omitempty"`
	Trace           []TraceItem     `json:"trace,omitempty"`
	Error           *AgentError     `json:"error,omitempty"`
}

type AgentTurnEvent struct {
	ProtocolVersion string         `json:"protocol_version"`
	EventID         string         `json:"event_id"`
	TurnID          string         `json:"turn_id"`
	Sequence        uint64         `json:"sequence"`
	CreatedAt       time.Time      `json:"created_at"`
	Type            string         `json:"type"`
	Payload         map[string]any `json:"payload,omitempty"`
}

func NewEvent(turnID string, sequence uint64, eventType string, payload map[string]any, createdAt time.Time) AgentTurnEvent {
	return AgentTurnEvent{
		ProtocolVersion: ProtocolVersionV2,
		EventID:         fmt.Sprintf("%s-%06d", turnID, sequence),
		TurnID:          turnID,
		Sequence:        sequence,
		CreatedAt:       createdAt,
		Type:            eventType,
		Payload:         payload,
	}
}
