package tools

import (
	"context"
	"fmt"
	"time"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type RiskLevel = automation.RiskLevel
type Permission = automation.Permission

const (
	RiskLow    = automation.RiskLow
	RiskMedium = automation.RiskMedium
	RiskHigh   = automation.RiskHigh
)

type ToolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e ToolError) Error() string {
	if e.Message == "" {
		return e.Code
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

var (
	ErrUnsupportedTool      = ToolError{Code: "unsupported_tool", Message: "tool is not supported"}
	ErrInvalidInput         = ToolError{Code: "invalid_input", Message: "tool input is invalid"}
	ErrPermissionRequired   = ToolError{Code: "permission_required", Message: "required permission is missing"}
	ErrConfirmationRequired = ToolError{Code: "confirmation_required", Message: "confirmation is required"}
	ErrPreviewNotFound      = ToolError{Code: "preview_not_found", Message: "preview was not found"}
	ErrPreviewExpired       = ToolError{Code: "preview_expired", Message: "preview has expired"}
	ErrBackendUnavailable   = ToolError{Code: "backend_unavailable", Message: "LazyTool backend is unavailable"}
	ErrExecutionFailed      = ToolError{Code: "execution_failed", Message: "tool execution failed"}
)

type Category string

const (
	CategoryMacOS    Category = "macos"
	CategoryBrowser  Category = "browser"
	CategoryDev      Category = "dev"
	CategoryLark     Category = "lark"
	CategoryShortcut Category = "shortcut"
	CategorySystem   Category = "system"
	CategorySearch   Category = "search"
	CategoryAssets   Category = "assets"
)

type Caller struct {
	Type   string   `json:"type"`
	ID     string   `json:"id,omitempty"`
	Scope  string   `json:"scope,omitempty"`
	Scopes []string `json:"scopes,omitempty"`
}

type Context struct {
	DeviceID string `json:"device_id"`
	Caller   Caller `json:"caller"`
}

type FingerprintFunc func(input map[string]any) string
type SummaryFunc func(input map[string]any) string

type Executor interface {
	Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error)
}

type ExecutorFunc func(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error)

func (f ExecutorFunc) Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
	return f(ctx, toolCtx, preview)
}

type ToolDefinition struct {
	Name            string
	Title           string
	Description     string
	Category        Category
	InputSchema     Schema
	OutputSchema    *Schema
	Risk            RiskLevel
	Permissions     []Permission
	Scopes          []string
	SupportsPreview bool
	AllowWhitelist  bool
	Fingerprint     FingerprintFunc
	Summary         SummaryFunc
	Executor        Executor
}

type PublicDefinition struct {
	Name            string       `json:"name"`
	Title           string       `json:"title"`
	Description     string       `json:"description"`
	Category        Category     `json:"category"`
	InputSchema     Schema       `json:"input_schema"`
	OutputSchema    *Schema      `json:"output_schema,omitempty"`
	Risk            RiskLevel    `json:"risk"`
	Permissions     []Permission `json:"permissions"`
	Scopes          []string     `json:"scopes,omitempty"`
	SupportsPreview bool         `json:"supports_preview"`
	AllowWhitelist  bool         `json:"allow_whitelist"`
}

type PreviewRequest struct {
	ToolName string         `json:"tool_name"`
	Input    map[string]any `json:"input"`
	DeviceID string         `json:"device_id,omitempty"`
	Caller   Caller         `json:"caller"`
}

type ExecuteRequest struct {
	PreviewID          string `json:"preview_id"`
	Confirmed          bool   `json:"confirmed"`
	RememberForLowRisk bool   `json:"remember_for_low_risk"`
}

type PreviewResponse struct {
	Preview automation.Preview `json:"preview"`
}

type ExecuteResponse struct {
	Receipt automation.Receipt `json:"receipt"`
}

type AuditEntry = automation.AuditEntry

type Clock interface {
	Now() time.Time
}
