package tools

import (
	"fmt"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return devRunCLITaskDefinition(e.DevTask)
	})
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
