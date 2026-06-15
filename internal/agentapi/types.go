package agentapi

import (
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type ChatMessage = contract.AgentMessage

type ChatRequest struct {
	SessionID string        `json:"session_id,omitempty"`
	Message   string        `json:"message"`
	Images    []string      `json:"images,omitempty"`
	History   []ChatMessage `json:"history"`
	Memory    SessionMemory `json:"memory,omitempty"`
}

type Action struct {
	Type    string            `json:"type"`
	Target  string            `json:"target,omitempty"`
	Payload map[string]string `json:"payload,omitempty"`
}

type KnowledgeItem struct {
	Title        string `json:"title"`
	Content      string `json:"content"`
	URI          string `json:"uri,omitempty"`
	SourceTitle  string `json:"source_title,omitempty"`
	SourceType   string `json:"source_type,omitempty"`
	RelativePath string `json:"relative_path,omitempty"`
	ParentPath   string `json:"parent_path,omitempty"`
}

type SearchStep struct {
	Kind    string `json:"kind"`
	Tool    string `json:"tool,omitempty"`
	Input   string `json:"input,omitempty"`
	Summary string `json:"summary"`
	OK      bool   `json:"ok"`
}

type ChatResponse struct {
	Message         string                `json:"message"`
	Actions         []Action              `json:"actions"`
	Knowledge       []KnowledgeItem       `json:"knowledge"`
	Provider        string                `json:"provider,omitempty"`
	SearchPerformed bool                  `json:"search_performed"`
	ResearchRunID   string                `json:"research_run_id,omitempty"`
	NeedsSelection  bool                  `json:"needs_selection"`
	SearchChoices   []search.SearchChoice `json:"search_choices,omitempty"`
	Media           []search.MediaResult  `json:"media,omitempty"`
	Pipeline        string                `json:"pipeline,omitempty"`
	SearchSteps     []SearchStep          `json:"search_steps,omitempty"`
	Memory          SessionMemory         `json:"memory,omitempty"`
}

type SessionMemory struct {
	LastIntent          string                `json:"last_intent,omitempty"`
	LastPipeline        string                `json:"last_pipeline,omitempty"`
	LastSearchQuery     string                `json:"last_search_query,omitempty"`
	LastResolvedTargets []MemoryTarget        `json:"last_resolved_targets,omitempty"`
	LastSearchChoices   []search.SearchChoice `json:"last_search_choices,omitempty"`
	LastSelectedTarget  *MemoryTarget         `json:"last_selected_target,omitempty"`
	ActiveTask          *MemoryTask           `json:"active_task,omitempty"`
	UpdatedAt           string                `json:"updated_at,omitempty"`
}

type MemoryTarget struct {
	Type        string `json:"type,omitempty"`
	Title       string `json:"title,omitempty"`
	URI         string `json:"uri,omitempty"`
	Path        string `json:"path,omitempty"`
	SourceTitle string `json:"source_title,omitempty"`
	Summary     string `json:"summary,omitempty"`
}

type MemoryTask struct {
	Topic  string `json:"topic,omitempty"`
	Status string `json:"status,omitempty"`
}
