package tools

import (
	"net/url"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return browserOpenURLDefinition(e.Command)
	})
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
