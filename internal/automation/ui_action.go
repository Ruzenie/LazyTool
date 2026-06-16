package automation

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// UIActionResult describes the outcome of a UI action that should be executed
// by the macOS app. The Go backend cannot manipulate SwiftUI directly, so it
// broadcasts this result over WebSocket for the frontend to perform.
type UIActionResult struct {
	Action string            `json:"action"`
	Target string            `json:"target"`
	Params map[string]string `json:"params,omitempty"`
}

// UIActionAdapter executes in-app UI actions by delegating to the macOS
// frontend via WebSocket broadcast. The actual side effect happens in Swift.
type UIActionAdapter struct {
	broadcaster UIActionBroadcaster
}

// UIActionBroadcaster is implemented by the server to push UI actions to the
// connected macOS app over WebSocket.
type UIActionBroadcaster interface {
	BroadcastUIAction(result UIActionResult)
}

func NewUIActionAdapter(broadcaster UIActionBroadcaster) *UIActionAdapter {
	return &UIActionAdapter{broadcaster: broadcaster}
}

func (a *UIActionAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	receipt := Receipt{
		ID:        fmt.Sprintf("automation-%d", start.UnixNano()),
		PreviewID: preview.ID,
		Action:    preview.Action,
		Target:    preview.Target,
		DeviceID:  preview.DeviceID,
		Risk:      preview.Risk,
		CreatedAt: time.Now(),
	}

	if a == nil || a.broadcaster == nil {
		receipt.Status = "failed"
		receipt.Summary = "UI action broadcaster is not configured"
		receipt.Error = receipt.Summary
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, fmt.Errorf("%s", receipt.Summary)
	}

	action := strings.TrimSpace(preview.Action)
	target := strings.TrimSpace(preview.Target)
	params := normalizeParams(preview.Parameters)

	switch action {
	case "ui.navigate_to":
		if target == "" {
			target = strings.TrimSpace(params["page"])
		}
		if target == "" {
			return failReceipt(receipt, "page target is required")
		}
	case "ui.workflow.create":
		if target == "" {
			target = strings.TrimSpace(params["description"])
		}
		if target == "" {
			return failReceipt(receipt, "workflow description is required")
		}
		params["description"] = target
		target = ""
	case "ui.workflow.run":
		if target == "" {
			target = strings.TrimSpace(params["workflow_id"])
		}
		if target == "" {
			return failReceipt(receipt, "workflow_id is required")
		}
	case "ui.rule.create":
		if target == "" {
			target = strings.TrimSpace(params["description"])
		}
		if target == "" {
			return failReceipt(receipt, "rule description is required")
		}
		params["description"] = target
		target = ""
	case "ui.rule.toggle":
		if target == "" {
			target = strings.TrimSpace(params["rule_id"])
		}
		if target == "" {
			return failReceipt(receipt, "rule_id is required")
		}
	case "ui.settings.add_provider":
		if target == "" {
			target = strings.TrimSpace(params["name"])
		}
		if target == "" {
			return failReceipt(receipt, "provider name is required")
		}
	case "ui.settings.navigate":
		if target == "" {
			target = strings.TrimSpace(params["category"])
		}
		if target == "" {
			return failReceipt(receipt, "settings category is required")
		}
	case "ui.asset.delete":
		if target == "" {
			target = strings.TrimSpace(params["asset_id"])
		}
		if target == "" {
			return failReceipt(receipt, "asset_id is required")
		}
	case "ui.asset.reindex":
		// source_id is optional; empty means reindex all sources.
		if target == "" {
			target = strings.TrimSpace(params["source_id"])
		}
	default:
		return failReceipt(receipt, fmt.Sprintf("unsupported UI action: %s", action))
	}

	a.broadcaster.BroadcastUIAction(UIActionResult{
		Action: action,
		Target: target,
		Params: params,
	})
	receipt.Status = "success"
	receipt.Summary = summaryForUIAction(action, target)
	receipt.DurationMS = time.Since(start).Milliseconds()
	return receipt, nil
}

func normalizeParams(params map[string]string) map[string]string {
	result := make(map[string]string, len(params))
	for key, value := range params {
		result[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return result
}

func failReceipt(receipt Receipt, message string) (Receipt, error) {
	receipt.Status = "failed"
	receipt.Summary = message
	receipt.Error = message
	receipt.DurationMS = 0
	return receipt, fmt.Errorf("%s", message)
}

func summaryForUIAction(action, target string) string {
	switch action {
	case "ui.navigate_to":
		return fmt.Sprintf("已切换到 %s 页面", target)
	case "ui.workflow.create":
		return "正在创建工作流…"
	case "ui.workflow.run":
		return fmt.Sprintf("正在运行工作流 %s", target)
	case "ui.rule.create":
		return "正在创建规则…"
	case "ui.rule.toggle":
		return fmt.Sprintf("已切换规则 %s", target)
	case "ui.settings.add_provider":
		return fmt.Sprintf("正在添加 Provider %s", target)
	case "ui.settings.navigate":
		return fmt.Sprintf("已切换到设置 %s", target)
	case "ui.asset.delete":
		return fmt.Sprintf("已删除资产 %s", target)
	case "ui.asset.reindex":
		if target == "" {
			return "正在重新索引全部资产源…"
		}
		return fmt.Sprintf("正在重新索引资产源 %s", target)
	default:
		return action
	}
}
