package mediaproviders

import "time"

type Kind string

const (
	KindImage Kind = "image"
	KindVideo Kind = "video"
)

type ImageRequest struct {
	Prompt   string         `json:"prompt"`
	Model    string         `json:"model,omitempty"`
	Size     string         `json:"size,omitempty"`
	Format   string         `json:"format,omitempty"`
	Provider string         `json:"provider,omitempty"`
	Count    int            `json:"count,omitempty"`
	Options  map[string]any `json:"options,omitempty"`
}

type VideoRequest struct {
	Prompt         string         `json:"prompt"`
	Model          string         `json:"model,omitempty"`
	DurationSecond int            `json:"duration_seconds,omitempty"`
	AspectRatio    string         `json:"aspect_ratio,omitempty"`
	Provider       string         `json:"provider,omitempty"`
	Options        map[string]any `json:"options,omitempty"`
}

type StorageStatus string

const (
	StorageStatusRemoteOnly  StorageStatus = "remote_only"
	StorageStatusStored      StorageStatus = "stored"
	StorageStatusStoreFailed StorageStatus = "store_failed"
)

type MediaItem struct {
	ID            string        `json:"id"`
	Kind          Kind          `json:"kind"`
	Provider      string        `json:"provider"`
	Model         string        `json:"model,omitempty"`
	Prompt        string        `json:"prompt"`
	MIMEType      string        `json:"mime_type,omitempty"`
	OriginalURL   string        `json:"original_url,omitempty"`
	URLExpiresAt  time.Time     `json:"url_expires_at,omitempty"`
	LocalPath     string        `json:"local_path,omitempty"`
	LocalURL      string        `json:"local_url,omitempty"`
	StorageStatus StorageStatus `json:"storage_status,omitempty"`
	Base64Data    string        `json:"base64_data,omitempty"`
	SizeBytes     int64         `json:"size_bytes,omitempty"`
	CreatedAt     time.Time     `json:"created_at"`
}

type ImageResult struct {
	Items []MediaItem `json:"items"`
}

type TaskStatus string

const (
	TaskStatusQueued    TaskStatus = "queued"
	TaskStatusRunning   TaskStatus = "running"
	TaskStatusSucceeded TaskStatus = "succeeded"
	TaskStatusFailed    TaskStatus = "failed"
	TaskStatusCanceled  TaskStatus = "canceled"
)

type MediaTask struct {
	ID        string      `json:"id"`
	RemoteID  string      `json:"remote_id,omitempty"`
	Kind      Kind        `json:"kind"`
	Status    TaskStatus  `json:"status"`
	Provider  string      `json:"provider"`
	Model     string      `json:"model,omitempty"`
	Prompt    string      `json:"prompt"`
	Progress  int         `json:"progress,omitempty"`
	Result    []MediaItem `json:"result,omitempty"`
	Error     string      `json:"error,omitempty"`
	PollURL   string      `json:"poll_url,omitempty"`
	ResultURL string      `json:"result_url,omitempty"`
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}
