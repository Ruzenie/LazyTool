package tools

import "github.com/ruzenie/lazy-tool/internal/automation"

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return shortcutRunDefinition(e.Command)
	})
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
