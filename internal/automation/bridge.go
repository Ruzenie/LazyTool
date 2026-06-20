package automation

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var (
	ErrUnsupportedCapability   = errors.New("unsupported_capability")
	ErrRemoteDeviceUnsupported = errors.New("remote_device_unsupported")
	ErrPermissionRequired      = errors.New("permission_required")
	ErrConfirmationRequired    = errors.New("confirmation_required")
	ErrPreviewNotFound         = errors.New("preview_not_found")
	ErrBridgeNotConfigured     = errors.New("bridge_not_configured")
	ErrInvalidInput            = errors.New("invalid_input")
)

type PermissionChecker interface {
	Status() []PermissionStatus
	Granted(permission Permission) bool
}

type ExecuteRequest struct {
	PreviewID          string `json:"preview_id"`
	Confirmed          bool   `json:"confirmed"`
	RememberForLowRisk bool   `json:"remember_for_low_risk"`
}

type Bridge struct {
	store       *Store
	permissions PermissionChecker
	adapters    map[string]Adapter
}

func NewBridge(store *Store, permissions PermissionChecker, adapters map[string]Adapter) *Bridge {
	return &Bridge{store: store, permissions: permissions, adapters: adapters}
}

func (b *Bridge) Preview(intent Intent) (Preview, error) {
	if !b.configured() {
		return Preview{}, ErrBridgeNotConfigured
	}
	intent.Capability = strings.TrimSpace(intent.Capability)
	if intent.DeviceID == "" {
		intent.DeviceID = "local-mac"
	}
	if intent.DeviceID != "local-mac" {
		return Preview{}, ErrRemoteDeviceUnsupported
	}
	policy, ok := PolicyFor(intent.Capability)
	if !ok {
		return Preview{}, ErrUnsupportedCapability
	}
	if err := validateIntent(intent); err != nil {
		return Preview{}, err
	}
	for _, permission := range policy.Permissions {
		if !b.permissions.Granted(permission) {
			return Preview{}, fmt.Errorf("%w: %s", ErrPermissionRequired, permission)
		}
	}
	fingerprint := intentFingerprint(intent)
	key := WhitelistKey{
		Action:           intent.Capability,
		Target:           intent.Target,
		DeviceID:         intent.DeviceID,
		ToolName:         intent.Capability,
		InputFingerprint: fingerprint,
	}
	whitelisted := policy.AllowsWhitelist() && b.store.IsWhitelisted(key)
	now := time.Now()
	preview := Preview{
		ID:                   fmt.Sprintf("preview-%d", now.UnixNano()),
		Action:               intent.Capability,
		ToolName:             intent.Capability,
		Target:               intent.Target,
		DeviceID:             intent.DeviceID,
		Risk:                 policy.Risk,
		Permissions:          policy.Permissions,
		Summary:              summaryFor(intent),
		Parameters:           intent.Parameters,
		Input:                intentInput(intent),
		InputFingerprint:     fingerprint,
		RequiresConfirmation: policy.RequiresConfirmation(whitelisted),
		AllowWhitelist:       policy.AllowsWhitelist(),
		Whitelisted:          whitelisted,
		CreatedAt:            now,
		ExpiresAt:            now.Add(10 * time.Minute),
	}
	b.store.SavePreview(preview)
	return preview, nil
}

func (b *Bridge) Execute(ctx context.Context, req ExecuteRequest) (Receipt, error) {
	if !b.configured() {
		return Receipt{}, ErrBridgeNotConfigured
	}
	preview, ok := b.store.GetPreview(req.PreviewID)
	if !ok {
		return Receipt{}, ErrPreviewNotFound
	}
	policy, ok := PolicyFor(preview.Action)
	if !ok {
		return Receipt{}, ErrUnsupportedCapability
	}
	for _, permission := range policy.Permissions {
		if !b.permissions.Granted(permission) {
			return Receipt{}, fmt.Errorf("%w: %s", ErrPermissionRequired, permission)
		}
	}
	toolName := preview.ToolName
	if toolName == "" {
		toolName = preview.Action
	}
	key := WhitelistKey{
		Action:           preview.Action,
		Target:           preview.Target,
		DeviceID:         preview.DeviceID,
		ToolName:         toolName,
		InputFingerprint: preview.InputFingerprint,
	}
	whitelisted := policy.AllowsWhitelist() && b.store.IsWhitelisted(key)
	if policy.RequiresConfirmation(whitelisted) && !req.Confirmed {
		return Receipt{}, ErrConfirmationRequired
	}
	adapter, ok := b.adapters[preview.Action]
	if !ok {
		return Receipt{}, ErrUnsupportedCapability
	}
	receipt, err := adapter.Execute(ctx, preview)
	receipt = fillReceiptDefaults(receipt, preview)
	if err != nil {
		if receipt.Status == "" {
			receipt.Status = "failed"
		}
		if receipt.Summary == "" {
			receipt.Summary = err.Error()
		}
		if receipt.Error == "" {
			receipt.Error = err.Error()
		}
	}
	auditErr := b.store.AppendAudit(AuditEntry{
		ID:               receipt.ID,
		PreviewID:        preview.ID,
		Action:           preview.Action,
		ToolName:         preview.ToolName,
		Target:           preview.Target,
		DeviceID:         preview.DeviceID,
		Risk:             preview.Risk,
		Status:           receipt.Status,
		Summary:          receipt.Summary,
		Error:            receipt.Error,
		Params:           preview.Parameters,
		InputFingerprint: preview.InputFingerprint,
		CallerType:       preview.CallerType,
		CallerID:         preview.CallerID,
		CallerScope:      preview.CallerScope,
		CreatedAt:        receipt.CreatedAt,
	})
	if auditErr != nil {
		return receipt, errors.Join(err, fmt.Errorf("append automation audit: %w", auditErr))
	}
	if err == nil && receipt.Status == "success" && req.RememberForLowRisk && policy.AllowsWhitelist() {
		if whitelistErr := b.store.SetWhitelist(key, true); whitelistErr != nil {
			return receipt, fmt.Errorf("set automation whitelist: %w", whitelistErr)
		}
	}
	return receipt, err
}

func (b *Bridge) Permissions() []PermissionStatus {
	if !b.configured() {
		return []PermissionStatus{}
	}
	return b.permissions.Status()
}

func (b *Bridge) Audit(limit int) ([]AuditEntry, error) {
	if b == nil || b.store == nil {
		return nil, ErrBridgeNotConfigured
	}
	return b.store.ListAudit(limit)
}

func (b *Bridge) configured() bool {
	return b != nil && b.store != nil && b.permissions != nil
}

func fillReceiptDefaults(receipt Receipt, preview Preview) Receipt {
	if receipt.ID == "" {
		receipt.ID = fmt.Sprintf("automation-%d", time.Now().UnixNano())
	}
	if receipt.PreviewID == "" {
		receipt.PreviewID = preview.ID
	}
	if receipt.Action == "" {
		receipt.Action = preview.Action
	}
	if receipt.Target == "" {
		receipt.Target = preview.Target
	}
	if receipt.DeviceID == "" {
		receipt.DeviceID = preview.DeviceID
	}
	if receipt.Risk == "" {
		receipt.Risk = preview.Risk
	}
	if receipt.CreatedAt.IsZero() {
		receipt.CreatedAt = time.Now()
	}
	return receipt
}

func summaryFor(intent Intent) string {
	switch intent.Capability {
	case "macos.open_app":
		return "将打开或切换到 " + intent.Target
	case "macos.read_frontmost_context":
		return "将读取当前前台应用的窗口标题和控件树摘要"
	case "browser.open_url":
		return "将打开 " + intent.Parameters["url"]
	case "dev.run_cli_task":
		return "将派发任务给 " + intent.Target
	case "lark.open_search":
		return "将在飞书打开搜索：" + intent.Parameters["query"]
	case "shortcut.run":
		return "将运行快捷指令 " + intent.Target
	case "process.kill":
		pidText := strings.TrimSpace(intent.Parameters["pid"])
		if pidText == "" {
			pidText = strings.TrimSpace(intent.Target)
		}
		target := "PID " + pidText
		if name := strings.TrimSpace(intent.Parameters["name"]); name != "" {
			target += " (" + name + ")"
		}
		if processKillForce(intent.Parameters) {
			return "将强制终止 " + target
		}
		return "将终止 " + target
	default:
		return "将执行外部应用动作"
	}
}

func intentFingerprint(intent Intent) string {
	switch intent.Capability {
	case "macos.open_app", "shortcut.run":
		return strings.ToLower(strings.TrimSpace(intent.Target))
	case "browser.open_url":
		raw := strings.TrimSpace(intent.Parameters["url"])
		parsed, err := url.Parse(raw)
		if err == nil && parsed.Scheme != "" && parsed.Host != "" {
			parsed.Scheme = strings.ToLower(parsed.Scheme)
			parsed.Host = strings.ToLower(parsed.Host)
			return parsed.String()
		}
		return strings.ToLower(raw)
	case "dev.run_cli_task":
		return strings.TrimSpace(intent.Target) + ":" + strings.TrimSpace(intent.Parameters["workdir"]) + ":" + strings.TrimSpace(intent.Parameters["prompt"])
	case "macos.read_frontmost_context":
		return "frontmost"
	case "process.kill":
		pid := strings.TrimSpace(intent.Parameters["pid"])
		if pid == "" {
			pid = strings.TrimSpace(intent.Target)
		}
		return pid + ":" + strings.ToLower(strings.TrimSpace(intent.Parameters["force"]))
	default:
		return strings.ToLower(strings.TrimSpace(intent.Target))
	}
}

func intentInput(intent Intent) map[string]any {
	input := map[string]any{}
	if strings.TrimSpace(intent.Target) != "" {
		input["target"] = strings.TrimSpace(intent.Target)
	}
	for key, value := range intent.Parameters {
		input[key] = value
	}
	if len(input) == 0 {
		return nil
	}
	return input
}

func validateIntent(intent Intent) error {
	switch intent.Capability {
	case "browser.open_url":
		raw := strings.TrimSpace(intent.Parameters["url"])
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return fmt.Errorf("%w: url must be an absolute HTTP or HTTPS URL", ErrInvalidInput)
		}
		scheme := strings.ToLower(parsed.Scheme)
		if scheme != "http" && scheme != "https" {
			return fmt.Errorf("%w: url scheme must be http or https", ErrInvalidInput)
		}
	case "process.kill":
		if _, err := processKillPID(intent.Target, intent.Parameters); err != nil {
			return err
		}
	}
	return nil
}
