package search

import "time"

type SourceType string

const (
	SourceApp     SourceType = "app"
	SourceFolder  SourceType = "folder"
	SourceNetwork SourceType = "network"
)

type SourceStatus string

const (
	SourceStatusIdle     SourceStatus = "idle"
	SourceStatusIndexing SourceStatus = "indexing"
	SourceStatusError    SourceStatus = "error"
)

type Source struct {
	ID            string       `json:"id" db:"id"`
	Type          SourceType   `json:"type" db:"type"`
	Title         string       `json:"title" db:"title"`
	Path          string       `json:"path,omitempty" db:"path"`
	Enabled       bool         `json:"enabled" db:"enabled"`
	LastIndexedAt *time.Time   `json:"last_indexed_at,omitempty" db:"last_indexed_at"`
	Status        SourceStatus `json:"status" db:"status"`
	Error         string       `json:"error,omitempty" db:"error"`
}

func NewSourceID(sourceType SourceType, title, path string) string {
	return stableID(string(sourceType), title, path)
}

type Document struct {
	ID          string    `json:"id" db:"id"`
	SourceID    string    `json:"source_id" db:"source_id"`
	URI         string    `json:"uri" db:"uri"`
	Title       string    `json:"title" db:"title"`
	ContentHash string    `json:"content_hash" db:"content_hash"`
	ModifiedAt  time.Time `json:"modified_at" db:"modified_at"`
	Metadata    string    `json:"metadata,omitempty" db:"metadata"`
}

type folderDocumentMetadata struct {
	Kind         string `json:"kind,omitempty"`
	IndexVersion int    `json:"index_version,omitempty"`
	RelativePath string `json:"relative_path"`
	ParentPath   string `json:"parent_path,omitempty"`
	FileName     string `json:"file_name"`
	Extension    string `json:"extension,omitempty"`
	Size         int64  `json:"size"`
}

type Chunk struct {
	ID         string `json:"id" db:"id"`
	DocumentID string `json:"document_id" db:"document_id"`
	Ordinal    int    `json:"ordinal" db:"ordinal"`
	Heading    string `json:"heading,omitempty" db:"heading"`
	Text       string `json:"text" db:"text"`
}

type QueryRequest struct {
	Query      string     `json:"query"`
	Limit      int        `json:"limit"`
	SourceID   string     `json:"source_id,omitempty"`
	SourceType SourceType `json:"source_type,omitempty"`
	PathPrefix string     `json:"path_prefix,omitempty"`
	DocumentID string     `json:"document_id,omitempty"`
	PathOnly   bool       `json:"path_only,omitempty"`
	// BodyContent enables matching against file body text (deep search). When
	// false (standard search), only path/file-name chunks (ordinal 0) match, so
	// standard search never reaches into file contents.
	BodyContent bool `json:"body_content,omitempty"`
}

type QueryResponse struct {
	Hits           []Hit          `json:"hits"`
	Choices        []SearchChoice `json:"choices,omitempty"`
	NeedsSelection bool           `json:"needs_selection"`
	Media          []MediaResult  `json:"media,omitempty"`
	LatencyMS      int64          `json:"latency_ms"`
}

type AnswerRequest struct {
	Query string `json:"query"`
	Hits  []Hit  `json:"hits"`
}

type AnswerResponse struct {
	Answer    string     `json:"answer"`
	Citations []Citation `json:"citations"`
}

type Citation struct {
	CitationID string `json:"citation_id"`
	Title      string `json:"title"`
	URI        string `json:"uri"`
	Snippet    string `json:"snippet"`
}

type Hit struct {
	CitationID   string  `json:"citation_id" db:"citation_id"`
	SourceID     string  `json:"source_id" db:"source_id"`
	SourceType   string  `json:"source_type,omitempty" db:"source_type"`
	SourceTitle  string  `json:"source_title,omitempty" db:"source_title"`
	DocumentID   string  `json:"document_id" db:"document_id"`
	ChunkID      string  `json:"chunk_id" db:"chunk_id"`
	Title        string  `json:"title" db:"title"`
	URI          string  `json:"uri" db:"uri"`
	Kind         string  `json:"kind,omitempty" db:"kind"`
	RelativePath string  `json:"relative_path,omitempty" db:"relative_path"`
	ParentPath   string  `json:"parent_path,omitempty" db:"parent_path"`
	FileName     string  `json:"file_name,omitempty" db:"file_name"`
	Extension    string  `json:"extension,omitempty" db:"extension"`
	Heading      string  `json:"heading,omitempty" db:"heading"`
	Snippet      string  `json:"snippet" db:"snippet"`
	Score        float64 `json:"score" db:"score"`
	// Ordinal is the chunk position within its document: 0 is the path/name
	// chunk, >0 are body-content chunks. Used by ranking to ensure path/name
	// matches outrank body-only matches. Not part of the public payload.
	Ordinal   int       `json:"-" db:"ordinal"`
	UpdatedAt time.Time `json:"updated_at" db:"updated_at"`
}

type SearchChoice struct {
	ID           string    `json:"id"`
	Kind         string    `json:"kind"`
	SourceID     string    `json:"source_id"`
	SourceTitle  string    `json:"source_title"`
	DocumentID   string    `json:"document_id,omitempty"`
	PathPrefix   string    `json:"path_prefix,omitempty"`
	Title        string    `json:"title"`
	RelativePath string    `json:"relative_path,omitempty"`
	ParentPath   string    `json:"parent_path,omitempty"`
	Snippet      string    `json:"snippet"`
	UpdatedAt    time.Time `json:"updated_at"`
	Score        float64   `json:"score"`
}

type IndexResult struct {
	IndexedDocuments int `json:"indexed_documents"`
	SkippedDocuments int `json:"skipped_documents"`
	IndexedChunks    int `json:"indexed_chunks"`
}

type MediaKind string

const (
	MediaImage MediaKind = "image"
	MediaVideo MediaKind = "video"
)

type MediaResult struct {
	ID            string    `json:"id"`
	Kind          MediaKind `json:"kind"`
	Title         string    `json:"title"`
	SourceURL     string    `json:"source_url,omitempty"`
	MediaURL      string    `json:"media_url,omitempty"`
	Base64Data    string    `json:"base64_data,omitempty"`
	MIMEType      string    `json:"mime_type,omitempty"`
	Thumbnail     string    `json:"thumbnail_url,omitempty"`
	Width         int       `json:"width,omitempty"`
	Height        int       `json:"height,omitempty"`
	Duration      float64   `json:"duration,omitempty"`
	CitationID    string    `json:"citation_id,omitempty"`
	AssetID       string    `json:"asset_id,omitempty"`
	CaptureStatus string    `json:"capture_status,omitempty"`
	CaptureError  string    `json:"capture_error,omitempty"`
}

type Feedback struct {
	ID         string    `json:"id" db:"id"`
	QueryLogID string    `json:"query_log_id" db:"query_log_id"`
	CitationID string    `json:"citation_id,omitempty" db:"citation_id"`
	Rating     string    `json:"rating" db:"rating"`
	Note       string    `json:"note,omitempty" db:"note"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}
