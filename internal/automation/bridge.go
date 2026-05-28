package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUnsupportedCapability   = errors.New("unsupported_capability")
	ErrRemoteDeviceUnsupported = errors.New("remote_device_unsupported")
	ErrPermissionRequired      = errors.New("permission_required")
	ErrConfirmationRequired    = errors.New("confirmation_required")
	ErrPreviewNotFound         = errors.New("preview_not_found")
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
	for _, permission := range policy.Permissions {
		if !b.permissions.Granted(permission) {
			return Preview{}, fmt.Errorf("%w: %s", ErrPermissionRequired, permission)
		}
	}
	key := WhitelistKey{Action: intent.Capability, Target: intent.Target, DeviceID: intent.DeviceID}
	whitelisted := policy.AllowsWhitelist() && b.store.IsWhitelisted(key)
	now := time.Now()
	preview := Preview{
		ID:                   fmt.Sprintf("preview-%d", now.UnixNano()),
		Action:               intent.Capability,
		Target:               intent.Target,
		DeviceID:             intent.DeviceID,
		Risk:                 policy.Risk,
		Permissions:          policy.Permissions,
		Summary:              summaryFor(intent),
		Parameters:           intent.Parameters,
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
	preview, ok := b.store.GetPreview(req.PreviewID)
	if !ok {
		return Receipt{}, ErrPreviewNotFound
	}
	policy, _ := PolicyFor(preview.Action)
	if policy.RequiresConfirmation(preview.Whitelisted) && !req.Confirmed {
		return Receipt{}, ErrConfirmationRequired
	}
	adapter, ok := b.adapters[preview.Action]
	if !ok {
		return Receipt{}, ErrUnsupportedCapability
	}
	receipt, err := adapter.Execute(ctx, preview)
	if err != nil && receipt.ID == "" {
		receipt = Receipt{
			ID:        fmt.Sprintf("automation-%d", time.Now().UnixNano()),
			PreviewID: preview.ID,
			Status:    "failed",
			Action:    preview.Action,
			Target:    preview.Target,
			DeviceID:  preview.DeviceID,
			Summary:   err.Error(),
			Risk:      preview.Risk,
			Error:     err.Error(),
			CreatedAt: time.Now(),
		}
	}
	if req.RememberForLowRisk && policy.AllowsWhitelist() {
		_ = b.store.SetWhitelist(WhitelistKey{Action: preview.Action, Target: preview.Target, DeviceID: preview.DeviceID}, true)
	}
	_ = b.store.AppendAudit(AuditEntry{
		ID:        receipt.ID,
		PreviewID: preview.ID,
		Action:    preview.Action,
		Target:    preview.Target,
		DeviceID:  preview.DeviceID,
		Risk:      preview.Risk,
		Status:    receipt.Status,
		Summary:   receipt.Summary,
		Error:     receipt.Error,
		Params:    preview.Parameters,
		CreatedAt: receipt.CreatedAt,
	})
	return receipt, err
}

func (b *Bridge) Permissions() []PermissionStatus {
	return b.permissions.Status()
}

func (b *Bridge) Audit(limit int) ([]AuditEntry, error) {
	return b.store.ListAudit(limit)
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
	default:
		return "将执行外部应用动作"
	}
}
