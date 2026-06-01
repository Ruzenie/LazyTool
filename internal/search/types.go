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

type Chunk struct {
	ID         string `json:"id" db:"id"`
	DocumentID string `json:"document_id" db:"document_id"`
	Ordinal    int    `json:"ordinal" db:"ordinal"`
	Heading    string `json:"heading,omitempty" db:"heading"`
	Text       string `json:"text" db:"text"`
}

type QueryRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

type QueryResponse struct {
	Hits      []Hit         `json:"hits"`
	Media     []MediaResult `json:"media,omitempty"`
	LatencyMS int64         `json:"latency_ms"`
}

type Hit struct {
	CitationID string    `json:"citation_id" db:"citation_id"`
	SourceID   string    `json:"source_id" db:"source_id"`
	DocumentID string    `json:"document_id" db:"document_id"`
	ChunkID    string    `json:"chunk_id" db:"chunk_id"`
	Title      string    `json:"title" db:"title"`
	URI        string    `json:"uri" db:"uri"`
	Heading    string    `json:"heading,omitempty" db:"heading"`
	Snippet    string    `json:"snippet" db:"snippet"`
	Score      float64   `json:"score" db:"score"`
	UpdatedAt  time.Time `json:"updated_at" db:"updated_at"`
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
	ID         string    `json:"id"`
	Kind       MediaKind `json:"kind"`
	Title      string    `json:"title"`
	SourceURL  string    `json:"source_url,omitempty"`
	MediaURL   string    `json:"media_url,omitempty"`
	Base64Data string    `json:"base64_data,omitempty"`
	MIMEType   string    `json:"mime_type,omitempty"`
	Thumbnail  string    `json:"thumbnail_url,omitempty"`
	Width      int       `json:"width,omitempty"`
	Height     int       `json:"height,omitempty"`
	Duration   float64   `json:"duration,omitempty"`
	CitationID string    `json:"citation_id,omitempty"`
}

type Feedback struct {
	ID         string    `json:"id" db:"id"`
	QueryLogID string    `json:"query_log_id" db:"query_log_id"`
	CitationID string    `json:"citation_id,omitempty" db:"citation_id"`
	Rating     string    `json:"rating" db:"rating"`
	Note       string    `json:"note,omitempty" db:"note"`
	CreatedAt  time.Time `json:"created_at" db:"created_at"`
}
