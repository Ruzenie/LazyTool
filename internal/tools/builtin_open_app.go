package tools

import "github.com/ruzenie/lazy-tool/internal/automation"

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return macOSOpenAppDefinition(e.Command)
	})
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
