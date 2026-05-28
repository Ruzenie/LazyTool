package automation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(output), err
}

type Adapter interface {
	Execute(ctx context.Context, preview Preview) (Receipt, error)
}

type CommandAdapter struct {
	runner CommandRunner
}

func NewCommandAdapter(runner CommandRunner) *CommandAdapter {
	return &CommandAdapter{runner: runner}
}

func (a *CommandAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	summary, err := a.execute(ctx, preview)
	status := "success"
	errText := ""
	if err != nil {
		status = "failed"
		errText = err.Error()
	}
	receipt := Receipt{
		ID:         fmt.Sprintf("automation-%d", time.Now().UnixNano()),
		PreviewID:  preview.ID,
		Status:     status,
		Action:     preview.Action,
		Target:     preview.Target,
		DeviceID:   preview.DeviceID,
		Summary:    summary,
		DurationMS: time.Since(start).Milliseconds(),
		Risk:       preview.Risk,
		Error:      errText,
		CreatedAt:  time.Now(),
	}
	return receipt, err
}

func (a *CommandAdapter) execute(ctx context.Context, preview Preview) (string, error) {
	switch preview.Action {
	case "macos.open_app":
		target := strings.TrimSpace(preview.Target)
		if target == "" {
			return "", fmt.Errorf("target app is required")
		}
		output, err := a.runner.Run(ctx, "open", "-a", target)
		return fmt.Sprintf("已打开或切换到 %s", target), commandError(err, output)
	case "browser.open_url":
		url := strings.TrimSpace(preview.Parameters["url"])
		if url == "" {
			return "", fmt.Errorf("url is required")
		}
		target := strings.TrimSpace(preview.Target)
		var output string
		var err error
		if target == "" {
			output, err = a.runner.Run(ctx, "open", url)
		} else {
			output, err = a.runner.Run(ctx, "open", "-a", target, url)
		}
		return fmt.Sprintf("已打开 %s", url), commandError(err, output)
	case "shortcut.run":
		target := strings.TrimSpace(preview.Target)
		if target == "" {
			return "", fmt.Errorf("shortcut name is required")
		}
		output, err := a.runner.Run(ctx, "shortcuts", "run", target)
		return fmt.Sprintf("已运行快捷指令 %s", target), commandError(err, output)
	case "lark.open_search":
		query := strings.TrimSpace(preview.Parameters["query"])
		if query == "" {
			return "", fmt.Errorf("query is required")
		}
		script := fmt.Sprintf(`tell application "System Events"
	tell application "飞书" to activate
	delay 0.3
	keystroke "k" using {command down}
	delay 0.2
	keystroke %q
end tell`, query)
		output, err := a.runner.Run(ctx, "osascript", "-e", script)
		return fmt.Sprintf("已打开飞书搜索：%s", query), commandError(err, output)
	default:
		return "", fmt.Errorf("command adapter does not support %s", preview.Action)
	}
}

func commandError(err error, output string) error {
	if err == nil {
		return nil
	}
	output = strings.TrimSpace(output)
	if output == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, output)
}
