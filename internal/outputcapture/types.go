package outputcapture

import (
	"context"
	"time"

	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/results"
)

type OutputType string

const (
	OutputTypeText      OutputType = "text"
	OutputTypeReport    OutputType = "report"
	OutputTypeJSON      OutputType = "json"
	OutputTypeImage     OutputType = "image"
	OutputTypeFile      OutputType = "file"
	OutputTypeFolder    OutputType = "folder"
	OutputTypeAsset     OutputType = "asset"
	OutputTypeAssetList OutputType = "asset_list"
	OutputTypeURL       OutputType = "url"
)

type Source struct {
	Type   SourceType `json:"type"`
	ID     string     `json:"id,omitempty"`
	RunID  string     `json:"run_id,omitempty"`
	NodeID string     `json:"node_id,omitempty"`
}

type SourceType string

const (
	SourceTypeConversation SourceType = "conversation"
	SourceTypeWorkflow     SourceType = "workflow"
	SourceTypeDiscussion   SourceType = "discussion"
	SourceTypeAgent        SourceType = "agent"
	SourceTypeMedia        SourceType = "media"
	SourceTypeManual       SourceType = "manual"
)

type Request struct {
	Type         OutputType        `json:"type"`
	Title        string            `json:"title,omitempty"`
	Content      string            `json:"content,omitempty"`
	Summary      string            `json:"summary,omitempty"`
	URI          string            `json:"uri,omitempty"`
	Base64Data   string            `json:"base64_data,omitempty"`
	OriginalPath string            `json:"original_path,omitempty"`
	MIMEType     string            `json:"mime_type,omitempty"`
	AssetKind    assets.AssetKind  `json:"asset_kind,omitempty"`
	Source       Source            `json:"source"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	CreatedAt    time.Time         `json:"created_at,omitempty"`
}

type Status string

const (
	StatusStored  Status = "stored"
	StatusSkipped Status = "skipped"
	StatusFailed  Status = "failed"
)

type Result struct {
	Status   Status     `json:"status"`
	Type     OutputType `json:"type"`
	AssetID  string     `json:"asset_id,omitempty"`
	ResultID string     `json:"result_id,omitempty"`
	URI      string     `json:"uri,omitempty"`
	Error    string     `json:"error,omitempty"`
}

type AssetRegistrar interface {
	RegisterGeneratedAsset(ctx context.Context, req assets.GeneratedAssetRequest) (assets.GeneratedAssetResult, error)
}

type ResultStore interface {
	Create(ctx context.Context, req results.CreateRequest) (results.Record, error)
}
