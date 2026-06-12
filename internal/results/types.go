package results

import (
	"database/sql"
	"errors"
	"time"
)

var ErrResultNotFound = sql.ErrNoRows

func IsResultNotFound(err error) bool {
	return errors.Is(err, ErrResultNotFound)
}

type OutputType string

const (
	OutputTypeText   OutputType = "text"
	OutputTypeReport OutputType = "report"
	OutputTypeJSON   OutputType = "json"
)

type SourceType string

const (
	SourceTypeConversation SourceType = "conversation"
	SourceTypeWorkflow     SourceType = "workflow"
	SourceTypeDiscussion   SourceType = "discussion"
	SourceTypeAgent        SourceType = "agent"
	SourceTypeManual       SourceType = "manual"
)

type Record struct {
	ID         string            `json:"id" db:"id"`
	Type       OutputType        `json:"type" db:"type"`
	Title      string            `json:"title" db:"title"`
	Content    string            `json:"content" db:"content"`
	Summary    string            `json:"summary,omitempty" db:"summary"`
	SourceType SourceType        `json:"source_type" db:"source_type"`
	SourceID   string            `json:"source_id" db:"source_id"`
	NodeID     string            `json:"node_id,omitempty" db:"node_id"`
	RunID      string            `json:"run_id,omitempty" db:"run_id"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	CreatedAt  time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt  time.Time         `json:"updated_at" db:"updated_at"`
}

type CreateRequest struct {
	Type       OutputType        `json:"type"`
	Title      string            `json:"title"`
	Content    string            `json:"content"`
	Summary    string            `json:"summary,omitempty"`
	SourceType SourceType        `json:"source_type"`
	SourceID   string            `json:"source_id"`
	NodeID     string            `json:"node_id,omitempty"`
	RunID      string            `json:"run_id,omitempty"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	CreatedAt  time.Time         `json:"created_at,omitempty"`
}

type Filters struct {
	Type       OutputType `json:"type,omitempty"`
	SourceType SourceType `json:"source_type,omitempty"`
	SourceID   string     `json:"source_id,omitempty"`
	Query      string     `json:"query,omitempty"`
	Limit      int        `json:"limit,omitempty"`
	Offset     int        `json:"offset,omitempty"`
}

type ListResponse struct {
	Records []Record `json:"records"`
	Total   int      `json:"total"`
	Limit   int      `json:"limit"`
	Offset  int      `json:"offset"`
}

type recordRow struct {
	ID         string     `db:"id"`
	Type       OutputType `db:"type"`
	Title      string     `db:"title"`
	Content    string     `db:"content"`
	Summary    string     `db:"summary"`
	SourceType SourceType `db:"source_type"`
	SourceID   string     `db:"source_id"`
	NodeID     string     `db:"node_id"`
	RunID      string     `db:"run_id"`
	Metadata   string     `db:"metadata"`
	CreatedAt  time.Time  `db:"created_at"`
	UpdatedAt  time.Time  `db:"updated_at"`
}
