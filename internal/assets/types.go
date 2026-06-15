package assets

import (
	"database/sql"
	"errors"
	"time"
)

var ErrAssetNotFound = sql.ErrNoRows

func IsAssetNotFound(err error) bool {
	return errors.Is(err, ErrAssetNotFound)
}

type SourceType string

const (
	SourceTypeGenerated     SourceType = "lazytool_generated"
	SourceTypeManualImport  SourceType = "manual_import"
	SourceTypeWatchedFolder SourceType = "watched_folder"
)

type SourceStatus string

const (
	SourceStatusIdle     SourceStatus = "idle"
	SourceStatusScanning SourceStatus = "scanning"
	SourceStatusError    SourceStatus = "error"
)

type Source struct {
	ID            string       `json:"id" db:"id"`
	Type          SourceType   `json:"type" db:"type"`
	Title         string       `json:"title" db:"title"`
	Path          string       `json:"path" db:"path"`
	Enabled       bool         `json:"enabled" db:"enabled"`
	LastScannedAt *time.Time   `json:"last_scanned_at,omitempty" db:"last_scanned_at"`
	Status        SourceStatus `json:"status" db:"status"`
	Error         string       `json:"error" db:"error"`
	CreatedAt     time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at" db:"updated_at"`
}

type ScanResult struct {
	IndexedAssets int `json:"indexed_assets"`
	SkippedAssets int `json:"skipped_assets"`
	MissingAssets int `json:"missing_assets"`
}

type GeneratedAssetRequest struct {
	Title        string            `json:"title"`
	Kind         AssetKind         `json:"kind"`
	MIMEType     string            `json:"mime_type,omitempty"`
	URI          string            `json:"uri,omitempty"`
	Base64Data   string            `json:"base64_data,omitempty"`
	OriginalPath string            `json:"original_path,omitempty"`
	OriginType   OriginType        `json:"origin_type,omitempty"`
	OriginRefID  string            `json:"origin_ref_id,omitempty"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	CreatedAt    time.Time         `json:"created_at,omitempty"`
}

type GeneratedAssetResult struct {
	Asset    Asset             `json:"asset"`
	Metadata map[string]string `json:"metadata,omitempty"`
}

type Options struct {
	DataDir string
}

type AssetKind string

const (
	AssetKindDocument AssetKind = "document"
	AssetKindImage    AssetKind = "image"
	AssetKindVideo    AssetKind = "video"
	AssetKindAudio    AssetKind = "audio"
	AssetKindArchive  AssetKind = "archive"
	AssetKindOther    AssetKind = "other"
)

type OriginType string

const (
	OriginTypeDiscussion OriginType = "discussion"
	OriginTypeWorkflow   OriginType = "workflow"
	OriginTypeAgent      OriginType = "agent"
	OriginTypeMedia      OriginType = "media"
	OriginTypeResearch   OriginType = "research"
	OriginTypeManual     OriginType = "manual"
	OriginTypeFolder     OriginType = "folder"
)

type AssetStatus string

const (
	AssetStatusAvailable        AssetStatus = "available"
	AssetStatusMissing          AssetStatus = "missing"
	AssetStatusIndexError       AssetStatus = "index_error"
	AssetStatusOperationPending AssetStatus = "operation_pending"
	AssetStatusTrashed          AssetStatus = "trashed"
)

type Asset struct {
	ID           string      `json:"id" db:"id"`
	SourceID     string      `json:"source_id" db:"source_id"`
	Kind         AssetKind   `json:"kind" db:"kind"`
	Title        string      `json:"title" db:"title"`
	OriginalPath string      `json:"original_path" db:"original_path"`
	ManagedPath  string      `json:"managed_path" db:"managed_path"`
	URI          string      `json:"uri" db:"uri"`
	MimeType     string      `json:"mime_type" db:"mime_type"`
	Extension    string      `json:"extension" db:"extension"`
	Size         int64       `json:"size" db:"size"`
	ContentHash  string      `json:"content_hash" db:"content_hash"`
	ModifiedAt   time.Time   `json:"modified_at" db:"modified_at"`
	CreatedAt    time.Time   `json:"created_at" db:"created_at"`
	OriginType   OriginType  `json:"origin_type" db:"origin_type"`
	OriginRefID  string      `json:"origin_ref_id" db:"origin_ref_id"`
	Status       AssetStatus `json:"status" db:"status"`
	UpdatedAt    time.Time   `json:"updated_at" db:"updated_at"`
}

type AssetFilters struct {
	Query        string      `json:"query,omitempty"`
	Kind         AssetKind   `json:"kind,omitempty"`
	SourceID     string      `json:"source_id,omitempty"`
	OriginType   OriginType  `json:"origin_type,omitempty"`
	TagID        string      `json:"tag_id,omitempty"`
	CollectionID string      `json:"collection_id,omitempty"`
	Status       AssetStatus `json:"status,omitempty"`
	Extension    string      `json:"extension,omitempty"`
	Limit        int         `json:"limit,omitempty"`
	Offset       int         `json:"offset,omitempty"`
}

type AssetListResponse struct {
	Assets []AssetSummary `json:"assets"`
	Total  int            `json:"total"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}

type AssetSummary struct {
	Asset
	SourceTitle string `json:"source_title" db:"source_title"`
	Tags        []Tag  `json:"tags"`
}

type AssetDetail struct {
	Asset       Asset             `json:"asset"`
	Source      Source            `json:"source"`
	Metadata    map[string]string `json:"metadata"`
	Tags        []Tag             `json:"tags"`
	Collections []Collection      `json:"collections"`
	Versions    []Version         `json:"versions"`
	Audit       []AuditEntry      `json:"audit"`
}

type Tag struct {
	ID        string    `json:"id" db:"id"`
	Name      string    `json:"name" db:"name"`
	Color     string    `json:"color" db:"color"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type Collection struct {
	ID          string    `json:"id" db:"id"`
	Name        string    `json:"name" db:"name"`
	Description string    `json:"description" db:"description"`
	CreatedAt   time.Time `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time `json:"updated_at" db:"updated_at"`
}

type Version struct {
	ID        string    `json:"id" db:"id"`
	AssetID   string    `json:"asset_id" db:"asset_id"`
	Path      string    `json:"path" db:"path"`
	Hash      string    `json:"hash" db:"hash"`
	Size      int64     `json:"size" db:"size"`
	Note      string    `json:"note" db:"note"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type SavedView struct {
	ID        string       `json:"id" db:"id"`
	Name      string       `json:"name" db:"name"`
	Filters   AssetFilters `json:"filters"`
	CreatedAt time.Time    `json:"created_at" db:"created_at"`
	UpdatedAt time.Time    `json:"updated_at" db:"updated_at"`
}

type savedViewRow struct {
	ID        string    `db:"id"`
	Name      string    `db:"name"`
	Filters   string    `db:"filters"`
	CreatedAt time.Time `db:"created_at"`
	UpdatedAt time.Time `db:"updated_at"`
}

type OperationType string

const (
	OperationTypeMove   OperationType = "move"
	OperationTypeCopy   OperationType = "copy"
	OperationTypeRename OperationType = "rename"
	OperationTypeDelete OperationType = "delete"
	OperationTypeTag    OperationType = "tag"
	OperationTypeMixed  OperationType = "mixed"
)

type PlanStatus string

const (
	PlanStatusDraft     PlanStatus = "draft"
	PlanStatusReady     PlanStatus = "ready"
	PlanStatusConfirmed PlanStatus = "confirmed"
	PlanStatusExecuting PlanStatus = "executing"
	PlanStatusRunning   PlanStatus = "running"
	PlanStatusCompleted PlanStatus = "completed"
	PlanStatusFailed    PlanStatus = "failed"
	PlanStatusCancelled PlanStatus = "cancelled"
)

type OperationRisk string

const (
	OperationRiskLow    OperationRisk = "low"
	OperationRiskMedium OperationRisk = "medium"
	OperationRiskHigh   OperationRisk = "high"
)

type OperationPlan struct {
	ID          string        `json:"id" db:"id"`
	Type        OperationType `json:"type" db:"type"`
	Status      PlanStatus    `json:"status" db:"status"`
	Risk        OperationRisk `json:"risk" db:"risk"`
	Summary     string        `json:"summary" db:"summary"`
	Items       []PlanItem    `json:"items"`
	CreatedBy   string        `json:"created_by,omitempty"`
	ConfirmedAt *time.Time    `json:"confirmed_at,omitempty"`
	CreatedAt   time.Time     `json:"created_at" db:"created_at"`
	UpdatedAt   time.Time     `json:"updated_at" db:"updated_at"`
}

type operationPlanRow struct {
	ID          string        `db:"id"`
	Type        OperationType `db:"type"`
	Status      PlanStatus    `db:"status"`
	Risk        OperationRisk `db:"risk"`
	Summary     string        `db:"summary"`
	Items       string        `db:"items"`
	CreatedAt   time.Time     `db:"created_at"`
	UpdatedAt   time.Time     `db:"updated_at"`
	CreatedBy   string        `db:"created_by"`
	ConfirmedAt *time.Time    `db:"confirmed_at"`
}

type PlanItem struct {
	AssetID       string `json:"asset_id" db:"asset_id"`
	OperationType string `json:"operation_type,omitempty" db:"operation_type"`
	From          string `json:"from" db:"from"`
	To            string `json:"to" db:"to"`
	Action        string `json:"action" db:"action"`
	ExpectedHash  string `json:"expected_hash,omitempty"`
	ExpectedMTime string `json:"expected_mtime,omitempty"`
	Reversible    bool   `json:"reversible"`
}

type AuditEntry struct {
	ID          string        `json:"id" db:"id"`
	AssetID     string        `json:"asset_id" db:"asset_id"`
	PlanID      string        `json:"plan_id" db:"plan_id"`
	Type        OperationType `json:"type" db:"type"`
	Message     string        `json:"message" db:"message"`
	BeforePath  string        `json:"before_path,omitempty" db:"before_path"`
	AfterPath   string        `json:"after_path,omitempty" db:"after_path"`
	BeforeHash  string        `json:"before_hash,omitempty" db:"before_hash"`
	Actor       string        `json:"actor,omitempty" db:"actor"`
	ConfirmedAt *time.Time    `json:"confirmed_at,omitempty" db:"confirmed_at"`
	ExecutedAt  *time.Time    `json:"executed_at,omitempty" db:"executed_at"`
	Status      string        `json:"status,omitempty" db:"status"`
	Error       string        `json:"error,omitempty" db:"error"`
	Undo        string        `json:"undo,omitempty" db:"undo"`
	CreatedAt   time.Time     `json:"created_at" db:"created_at"`
}

type OperationPlanRequest struct {
	CreatedBy string                     `json:"created_by"`
	Items     []OperationPlanRequestItem `json:"items"`
}

type OperationPlanRequestItem struct {
	AssetID       string        `json:"asset_id"`
	OperationType OperationType `json:"operation_type"`
	TargetPath    string        `json:"target_path,omitempty"`
}
