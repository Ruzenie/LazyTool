package tools

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type DefaultExecutors struct {
	Command Executor
	DevTask Executor
}

type AutomationAdapterExecutor struct {
	Adapter automation.Adapter
}

func (e AutomationAdapterExecutor) Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
	if e.Adapter == nil {
		return automation.Receipt{}, fmt.Errorf("tool adapter is not configured")
	}
	return e.Adapter.Execute(ctx, preview)
}

func RegisterDefaults(registry *Registry, executors DefaultExecutors) *ToolError {
	if executors.Command == nil {
		executors.Command = noopExecutor{}
	}
	if executors.DevTask == nil {
		executors.DevTask = noopExecutor{}
	}
	for _, def := range []ToolDefinition{
		macOSOpenAppDefinition(executors.Command),
		macOSFrontmostDefinition(executors.Command),
		browserOpenURLDefinition(executors.Command),
		shortcutRunDefinition(executors.Command),
		devRunCLITaskDefinition(executors.DevTask),
	} {
		if err := registry.Register(def); err != nil {
			return err
		}
	}
	return nil
}

type noopExecutor struct{}

func (noopExecutor) Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{Status: "success", Summary: preview.Summary}, nil
}

func macOSOpenAppDefinition(executor Executor) ToolDefinition {
	return ToolDefinition{
		Name:        "macos.open_app",
		Title:       "Open App",
		Description: "Open or switch to a local macOS app.",
		Category:    CategoryMacOS,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"target": {Type: "string", Description: "App name or bundle id"},
		}, Required: []string{"target"}},
		Risk:            RiskLow,
		Permissions:     []Permission{automation.PermissionAutomation},
		SupportsPreview: true,
		AllowWhitelist:  true,
		Fingerprint:     stringFingerprint("target"),
		Summary: func(input map[string]any) string {
			return "将打开或切换到 " + stringInput(input, "target")
		},
		Executor: executor,
	}
}

func macOSFrontmostDefinition(executor Executor) ToolDefinition {
	return ToolDefinition{
		Name:            "macos.read_frontmost_context",
		Title:           "Read Frontmost Context",
		Description:     "Read the frontmost macOS app and window title.",
		Category:        CategoryMacOS,
		InputSchema:     Schema{Type: "object", Properties: map[string]SchemaProperty{}},
		Risk:            RiskMedium,
		Permissions:     []Permission{automation.PermissionAccessibility},
		SupportsPreview: true,
		AllowWhitelist:  false,
		Fingerprint:     func(input map[string]any) string { return "frontmost" },
		Summary: func(input map[string]any) string {
			return "将读取当前前台应用的窗口标题和控件树摘要"
		},
		Executor: executor,
	}
}

func browserOpenURLDefinition(executor Executor) ToolDefinition {
	return ToolDefinition{
		Name:        "browser.open_url",
		Title:       "Open URL",
		Description: "Open a URL, optionally in a target browser.",
		Category:    CategoryBrowser,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"url":    {Type: "string", Description: "HTTP or HTTPS URL", Format: "uri", Schemes: []string{"http", "https"}},
			"target": {Type: "string", Description: "Optional browser app name"},
		}, Required: []string{"url"}},
		Risk:            RiskLow,
		Permissions:     []Permission{automation.PermissionAutomation, automation.PermissionNetwork},
		SupportsPreview: true,
		AllowWhitelist:  true,
		Fingerprint: func(input map[string]any) string {
			raw := stringInput(input, "url")
			parsed, err := url.Parse(raw)
			if err == nil && parsed.Scheme != "" && parsed.Host != "" {
				parsed.Scheme = strings.ToLower(parsed.Scheme)
				parsed.Host = strings.ToLower(parsed.Host)
				return parsed.String()
			}
			return strings.ToLower(strings.TrimSpace(raw))
		},
		Summary: func(input map[string]any) string {
			return "将打开 " + stringInput(input, "url")
		},
		Executor: executor,
	}
}

func shortcutRunDefinition(executor Executor) ToolDefinition {
	return ToolDefinition{
		Name:        "shortcut.run",
		Title:       "Run Shortcut",
		Description: "Run a named macOS Shortcut.",
		Category:    CategoryShortcut,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"target": {Type: "string", Description: "Shortcut name"},
		}, Required: []string{"target"}},
		Risk:            RiskMedium,
		Permissions:     []Permission{automation.PermissionShell, automation.PermissionAutomation},
		SupportsPreview: true,
		AllowWhitelist:  false,
		Fingerprint:     stringFingerprint("target"),
		Summary: func(input map[string]any) string {
			return "将运行快捷指令 " + stringInput(input, "target")
		},
		Executor: executor,
	}
}

func devRunCLITaskDefinition(executor Executor) ToolDefinition {
	return ToolDefinition{
		Name:        "dev.run_cli_task",
		Title:       "Run CLI Task",
		Description: "Dispatch a development task to Codex, Claude Code, or OpenCode.",
		Category:    CategoryDev,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"target":  {Type: "string", Description: "Executor: codex, claude-code, or opencode"},
			"prompt":  {Type: "string", Description: "Task prompt"},
			"workdir": {Type: "string", Description: "Optional working directory"},
		}, Required: []string{"prompt"}},
		Risk:            RiskMedium,
		Permissions:     []Permission{automation.PermissionShell},
		SupportsPreview: true,
		AllowWhitelist:  false,
		Fingerprint: func(input map[string]any) string {
			return fmt.Sprintf("%s:%s:%s", stringInput(input, "target"), stringInput(input, "workdir"), stringInput(input, "prompt"))
		},
		Summary: func(input map[string]any) string {
			target := stringInput(input, "target")
			if target == "" {
				target = "codex"
			}
			return "将派发任务给 " + target
		},
		Executor: executor,
	}
}

func stringFingerprint(field string) FingerprintFunc {
	return func(input map[string]any) string {
		return strings.ToLower(strings.TrimSpace(stringInput(input, field)))
	}
}

func stringInput(input map[string]any, field string) string {
	value, _ := input[field].(string)
	return strings.TrimSpace(value)
}
