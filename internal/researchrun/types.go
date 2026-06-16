package researchrun

import (
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
	StatusError     Status = "error"
)

type Run struct {
	ID          string     `json:"id"`
	SessionID   string     `json:"session_id,omitempty"`
	MessageID   string     `json:"message_id,omitempty"`
	Query       string     `json:"query"`
	Provider    string     `json:"provider,omitempty"`
	Model       string     `json:"model,omitempty"`
	Status      Status     `json:"status"`
	Mode        string     `json:"mode"`
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	Summary     string     `json:"summary,omitempty"`
	Stats       Stats      `json:"stats"`
}

type Stats struct {
	QueryCount            int `json:"query_count"`
	SearchResultCount     int `json:"search_result_count"`
	FetchCount            int `json:"fetch_count"`
	AcceptedEvidenceCount int `json:"accepted_evidence_count"`
	RejectedEvidenceCount int `json:"rejected_evidence_count"`
}

type Budget struct {
	MaxQueries       int           `json:"max_queries"`
	MaxSearchResults int           `json:"max_search_results"`
	MaxFetches       int           `json:"max_fetches"`
	MaxConcurrency   int           `json:"max_concurrency"`
	MaxRunSeconds    int           `json:"max_run_seconds"`
	MaxTokens        int           `json:"max_tokens"`
	ProviderQuota    int           `json:"provider_quota"`
	Timeout          time.Duration `json:"-"`
}

type Event struct {
	ID        string         `json:"id"`
	RunID     string         `json:"run_id"`
	Type      string         `json:"type"`
	CreatedAt time.Time      `json:"created_at"`
	Sequence  uint64         `json:"sequence"`
	Payload   map[string]any `json:"payload,omitempty"`
}

type CreateRequest struct {
	SessionID  string                  `json:"session_id,omitempty"`
	MessageID  string                  `json:"message_id,omitempty"`
	Query      string                  `json:"query"`
	Provider   string                  `json:"provider,omitempty"`
	Model      string                  `json:"model,omitempty"`
	History    []contract.AgentMessage `json:"history,omitempty"`
	BudgetHint *Budget                 `json:"budget_hint,omitempty"`
}

type CreateResponse struct {
	RunID  string `json:"run_id"`
	Status Status `json:"status"`
}

type SynthesisRetryResponse struct {
	RunID  string  `json:"run_id"`
	Status Status  `json:"status"`
	Events []Event `json:"events"`
}
