package tools

import "github.com/ruzenie/lazy-tool/internal/automation"

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return macOSFrontmostDefinition(e.Command)
	})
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
