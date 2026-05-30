package automation

import "time"

type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

type Permission string

const (
	PermissionAccessibility   Permission = "accessibility"
	PermissionAutomation      Permission = "automation"
	PermissionScreenRecording Permission = "screen_recording"
	PermissionShell           Permission = "shell"
	PermissionNetwork         Permission = "network"
)

type Intent struct {
	Capability string            `json:"capability"`
	Target     string            `json:"target,omitempty"`
	DeviceID   string            `json:"device_id,omitempty"`
	Parameters map[string]string `json:"parameters,omitempty"`
}

type Preview struct {
	ID                   string            `json:"id"`
	Action               string            `json:"action"`
	ToolName             string            `json:"tool_name,omitempty"`
	Target               string            `json:"target,omitempty"`
	DeviceID             string            `json:"device_id"`
	Risk                 RiskLevel         `json:"risk"`
	Permissions          []Permission      `json:"permissions"`
	Summary              string            `json:"summary"`
	Parameters           map[string]string `json:"parameters,omitempty"`
	Input                map[string]any    `json:"input,omitempty"`
	InputFingerprint     string            `json:"input_fingerprint,omitempty"`
	CallerType           string            `json:"caller_type,omitempty"`
	CallerID             string            `json:"caller_id,omitempty"`
	CallerScope          string            `json:"caller_scope,omitempty"`
	RequiresConfirmation bool              `json:"requires_confirmation"`
	AllowWhitelist       bool              `json:"allow_whitelist"`
	Whitelisted          bool              `json:"whitelisted"`
	CreatedAt            time.Time         `json:"created_at"`
	ExpiresAt            time.Time         `json:"expires_at"`
}

type Receipt struct {
	ID         string    `json:"id"`
	PreviewID  string    `json:"preview_id"`
	Status     string    `json:"status"`
	Action     string    `json:"action"`
	Target     string    `json:"target,omitempty"`
	DeviceID   string    `json:"device_id"`
	Summary    string    `json:"summary"`
	DurationMS int64     `json:"duration_ms"`
	Risk       RiskLevel `json:"risk"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type AuditEntry struct {
	ID               string            `json:"id"`
	PreviewID        string            `json:"preview_id"`
	Action           string            `json:"action"`
	ToolName         string            `json:"tool_name,omitempty"`
	Target           string            `json:"target,omitempty"`
	DeviceID         string            `json:"device_id"`
	Risk             RiskLevel         `json:"risk"`
	Status           string            `json:"status"`
	Summary          string            `json:"summary"`
	Error            string            `json:"error,omitempty"`
	Params           map[string]string `json:"params,omitempty"`
	InputFingerprint string            `json:"input_fingerprint,omitempty"`
	CallerType       string            `json:"caller_type,omitempty"`
	CallerID         string            `json:"caller_id,omitempty"`
	CallerScope      string            `json:"caller_scope,omitempty"`
	CreatedAt        time.Time         `json:"created_at"`
}

type PermissionStatus struct {
	Name    Permission `json:"name"`
	Granted bool       `json:"granted"`
	Reason  string     `json:"reason,omitempty"`
}
