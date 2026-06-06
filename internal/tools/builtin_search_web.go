package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

func init() {
	registerBuiltin(func(e DefaultExecutors) ToolDefinition {
		return searchWebDefinition(e.WebResearch)
	})
}

// search.web exposes LazyTool's networked research pipeline (QA baseline plus
// online provider search, source merging, and grounded synthesis) as a reusable
// tool. It carries the network permission so the existing permission/whitelist
// machinery gates it like any other networked capability.
func searchWebDefinition(provider WebResearchProvider) ToolDefinition {
	return ToolDefinition{
		Name:        "search.web",
		Title:       "联网调研",
		Description: "联网调研：先给出本地 QA baseline，再尝试联网检索多个来源并合并，返回带来源的综合回答。需要网络权限。",
		Category:    CategorySearch,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"query":       {Type: "string", Description: "调研问题或主题"},
			"max_results": {Type: "integer", Description: "联网来源数量上限（默认由后端决定）"},
		}, Required: []string{"query"}},
		Risk:            RiskLow,
		Permissions:     []Permission{automation.PermissionNetwork},
		SupportsPreview: false,
		AllowWhitelist:  true,
		Fingerprint:     stringFingerprint("query"),
		Summary: func(input map[string]any) string {
			return "联网调研：" + stringInput(input, "query")
		},
		Executor: searchWebExecutor{provider: provider},
	}
}

type searchWebExecutor struct {
	provider WebResearchProvider
}

func (e searchWebExecutor) Execute(ctx context.Context, _ Context, preview automation.Preview) (automation.Receipt, error) {
	if e.provider == nil {
		return automation.Receipt{}, fmt.Errorf("web research capability is not configured")
	}
	query := strings.TrimSpace(stringInput(preview.Input, "query"))
	if query == "" {
		return automation.Receipt{}, fmt.Errorf("query is required")
	}
	req := WebResearchRequest{
		Query:        query,
		AllowNetwork: true,
		MaxResults:   intInput(preview.Input, "max_results"),
	}
	result, err := e.provider.ResearchWeb(ctx, req)
	if err != nil {
		return automation.Receipt{}, err
	}
	payload, _ := json.Marshal(result)
	return automation.Receipt{
		Status:  "success",
		Action:  "search.web",
		Summary: string(payload),
		Risk:    RiskLow,
	}, nil
}
