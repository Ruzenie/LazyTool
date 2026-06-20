package automation

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

type TaskQueue interface {
	Queue(ctx context.Context, executor, prompt, workdir string) (string, error)
}

type ProcessKiller interface {
	SignalProcess(pid int, force bool) (string, error)
}

type ProcessKillAdapter struct {
	killer ProcessKiller
}

func NewProcessKillAdapter(killer ProcessKiller) *ProcessKillAdapter {
	return &ProcessKillAdapter{killer: killer}
}

func (a *ProcessKillAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	pid, err := processKillPID(preview.Target, preview.Parameters)
	force := processKillForce(preview.Parameters)
	if err == nil && ctx.Err() != nil {
		err = ctx.Err()
	}
	var signal string
	if err == nil {
		if a == nil || a.killer == nil {
			err = fmt.Errorf("process killer is not configured")
		} else {
			signal, err = a.killer.SignalProcess(pid, force)
		}
	}
	status := "success"
	errText := ""
	summary := processKillReceiptSummary(pid, force, signal, preview.Parameters)
	if err != nil {
		status = "failed"
		errText = err.Error()
		summary = err.Error()
	}
	return Receipt{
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
	}, err
}

func processKillPID(target string, params map[string]string) (int, error) {
	raw := strings.TrimSpace(params["pid"])
	if raw == "" {
		raw = strings.TrimSpace(target)
	}
	pid, err := strconv.Atoi(raw)
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("%w: pid must be a positive integer", ErrInvalidInput)
	}
	return pid, nil
}

func processKillForce(params map[string]string) bool {
	force, _ := strconv.ParseBool(strings.TrimSpace(params["force"]))
	return force
}

func processKillReceiptSummary(pid int, force bool, signal string, params map[string]string) string {
	if signal == "" {
		if force {
			signal = "KILL"
		} else {
			signal = "TERM"
		}
	}
	target := fmt.Sprintf("PID %d", pid)
	if name := strings.TrimSpace(params["name"]); name != "" {
		target = fmt.Sprintf("%s (%s)", target, name)
	}
	return fmt.Sprintf("已向 %s 发送 %s", target, signal)
}

type DevTaskAdapter struct {
	queue TaskQueue
}

func NewDevTaskAdapter(queue TaskQueue) *DevTaskAdapter {
	return &DevTaskAdapter{queue: queue}
}

func (a *DevTaskAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	executorName := strings.TrimSpace(preview.Target)
	if executorName == "" {
		executorName = "codex"
	}
	if a == nil || a.queue == nil {
		err := fmt.Errorf("dev task queue is not configured")
		return devTaskReceipt(preview, executorName, start, "failed", err.Error(), err.Error()), err
	}
	prompt := strings.TrimSpace(preview.Parameters["prompt"])
	if prompt == "" {
		err := fmt.Errorf("prompt is required")
		return devTaskReceipt(preview, executorName, start, "failed", err.Error(), err.Error()), err
	}
	taskID, err := a.queue.Queue(ctx, executorName, prompt, preview.Parameters["workdir"])
	status := "success"
	summary := fmt.Sprintf("已派发给 %s：%s", executorName, taskID)
	errText := ""
	if err != nil {
		status = "failed"
		summary = err.Error()
		errText = err.Error()
	}
	return devTaskReceipt(preview, executorName, start, status, summary, errText), err
}

func devTaskReceipt(preview Preview, executorName string, start time.Time, status, summary, errText string) Receipt {
	return Receipt{
		ID:         fmt.Sprintf("automation-%d", time.Now().UnixNano()),
		PreviewID:  preview.ID,
		Status:     status,
		Action:     preview.Action,
		Target:     executorName,
		DeviceID:   preview.DeviceID,
		Summary:    summary,
		DurationMS: time.Since(start).Milliseconds(),
		Risk:       preview.Risk,
		Error:      errText,
		CreatedAt:  time.Now(),
	}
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
		return a.openApp(ctx, target)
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
	case "macos.read_frontmost_context":
		script := `tell application "System Events"
	set frontApp to first application process whose frontmost is true
	set appName to name of frontApp
	set windowName to ""
	if exists window 1 of frontApp then set windowName to name of window 1 of frontApp
	return appName & "\n" & windowName
end tell`
		output, err := a.runner.Run(ctx, "osascript", "-e", script)
		if err := commandError(err, output); err != nil {
			return "读取前台应用失败", err
		}
		lines := strings.Split(strings.TrimSpace(output), "\n")
		appName := ""
		windowName := ""
		if len(lines) > 0 {
			appName = strings.TrimSpace(lines[0])
		}
		if len(lines) > 1 {
			windowName = strings.TrimSpace(lines[1])
		}
		if appName == "" {
			appName = "未知应用"
		}
		if windowName == "" {
			return "前台应用：" + appName, err
		}
		return fmt.Sprintf("前台应用：%s，窗口：%s", appName, windowName), err
	default:
		return "", fmt.Errorf("command adapter does not support %s", preview.Action)
	}
}

func (a *CommandAdapter) openApp(ctx context.Context, target string) (string, error) {
	if looksLikeBundleID(target) {
		output, err := a.runner.Run(ctx, "open", "-b", target)
		return fmt.Sprintf("已打开或切换到 %s", target), commandError(err, output)
	}
	if bundleID, ok := a.resolveAppBundleID(ctx, target); ok {
		output, err := a.runner.Run(ctx, "open", "-b", bundleID)
		return fmt.Sprintf("已打开或切换到 %s", target), commandError(err, output)
	}
	output, err := a.runner.Run(ctx, "open", "-a", target)
	if err == nil {
		return fmt.Sprintf("已打开或切换到 %s", target), nil
	}
	candidates := a.installedAppMatches(ctx, target)
	switch len(candidates) {
	case 0:
		return fmt.Sprintf("已打开或切换到 %s", target), commandError(err, output)
	case 1:
		candidate := candidates[0]
		if bundleID := a.appBundleID(ctx, candidate.Path); bundleID != "" {
			_, err2 := a.runner.Run(ctx, "open", "-b", bundleID)
			if err2 == nil {
				return fmt.Sprintf("已打开或切换到 %s", candidate.Name), nil
			}
		}
		output2, err2 := a.runner.Run(ctx, "open", candidate.Path)
		if err2 == nil {
			return fmt.Sprintf("已打开或切换到 %s", candidate.Name), nil
		}
		return fmt.Sprintf("已打开或切换到 %s", candidate.Name), commandError(err2, output2)
	default:
		return "", fmt.Errorf("匹配到多个应用，请明确要打开哪一个：%s", summarizeAppCandidates(candidates))
	}
}

type appCandidate struct {
	Name string
	Path string
}

func (a *CommandAdapter) installedAppMatches(ctx context.Context, target string) []appCandidate {
	searchRoots := existingDirs("/Applications")
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		searchRoots = append(searchRoots, existingDirs(filepath.Join(home, "Applications"))...)
	}
	if len(searchRoots) == 0 {
		return nil
	}
	args := append(searchRoots, "-maxdepth", "3", "-name", "*.app")
	output, err := a.runner.Run(ctx, "find", args...)
	if err != nil {
		return nil
	}
	query := normalizeAppName(target)
	seen := map[string]bool{}
	candidates := []appCandidate{}
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		path := strings.TrimSpace(line)
		if path == "" || !strings.HasSuffix(path, ".app") || seen[path] {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(path), ".app")
		if appNameMatches(query, name) {
			seen[path] = true
			candidates = append(candidates, appCandidate{Name: name, Path: path})
		}
	}
	return candidates
}

func existingDirs(paths ...string) []string {
	dirs := []string{}
	for _, path := range paths {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			dirs = append(dirs, path)
		}
	}
	return dirs
}

func appNameMatches(query, name string) bool {
	normalized := normalizeAppName(name)
	return normalized == query ||
		strings.HasPrefix(normalized, query) ||
		strings.Contains(normalized, query)
}

func normalizeAppName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer(" ", "", "-", "", "_", "", ".", "")
	return replacer.Replace(value)
}

func summarizeAppCandidates(candidates []appCandidate) string {
	parts := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		parts = append(parts, fmt.Sprintf("%s（%s）", candidate.Name, candidate.Path))
	}
	return strings.Join(parts, "、")
}

func (a *CommandAdapter) appBundleID(ctx context.Context, appPath string) string {
	infoPath := filepath.Join(appPath, "Contents", "Info.plist")
	output, err := a.runner.Run(ctx, "plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", infoPath)
	if err != nil {
		return ""
	}
	bundleID := strings.TrimSpace(output)
	if !looksLikeBundleID(bundleID) {
		return ""
	}
	return bundleID
}

func (a *CommandAdapter) resolveAppBundleID(ctx context.Context, target string) (string, bool) {
	script := fmt.Sprintf("id of application %q", target)
	output, err := a.runner.Run(ctx, "osascript", "-e", script)
	if err != nil {
		return "", false
	}
	bundleID := strings.TrimSpace(output)
	if !looksLikeBundleID(bundleID) {
		return "", false
	}
	return bundleID, true
}

func looksLikeBundleID(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || !strings.Contains(value, ".") || strings.ContainsAny(value, " \t\n/") {
		return false
	}
	parts := strings.Split(value, ".")
	for _, part := range parts {
		if part == "" {
			return false
		}
	}
	return true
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
