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
		return searchLocalDefinition(e.LocalSearch)
	})
}

// search.local exposes LazyTool's local search engine (task history, discussion
// records, device/app data, configured local files) as a reusable read-only
// tool. Any agent — in-app or an external MCP client via /api/tools — can call
// it, getting the same permission/receipt/audit treatment as every other tool.
func searchLocalDefinition(provider LocalSearchProvider) ToolDefinition {
	return ToolDefinition{
		Name:        "search.local",
		Title:       "本地检索",
		Description: "检索 LazyTool 自有数据与本机内容（历史任务、讨论记录、设备/应用信息、已配置的本地文件）。只读，不联网。",
		Category:    CategorySearch,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"query": {Type: "string", Description: "检索关键词或自然语言查询"},
			"scope": {Type: "string", Description: "检索范围", Enum: []string{"local", "project", "global"}},
			"limit": {Type: "integer", Description: "返回结果上限（默认 20）"},
		}, Required: []string{"query"}},
		Risk:            RiskLow,
		Permissions:     []Permission{},
		SupportsPreview: false,
		AllowWhitelist:  true,
		Fingerprint:     stringFingerprint("query"),
		Summary: func(input map[string]any) string {
			return "本地检索：" + stringInput(input, "query")
		},
		Executor: searchLocalExecutor{provider: provider},
	}
}

type searchLocalExecutor struct {
	provider LocalSearchProvider
}

func (e searchLocalExecutor) Execute(ctx context.Context, _ Context, preview automation.Preview) (automation.Receipt, error) {
	if e.provider == nil {
		return automation.Receipt{}, fmt.Errorf("local search capability is not configured")
	}
	query := strings.TrimSpace(stringInput(preview.Input, "query"))
	if query == "" {
		return automation.Receipt{}, fmt.Errorf("query is required")
	}
	req := LocalSearchRequest{
		Query: query,
		Scope: SearchScope(strings.TrimSpace(stringInput(preview.Input, "scope"))),
		Limit: intInput(preview.Input, "limit"),
	}
	result, err := e.provider.SearchLocal(ctx, req)
	if err != nil {
		return automation.Receipt{}, err
	}
	payload, _ := json.Marshal(result)
	return automation.Receipt{
		Status:  "success",
		Action:  "search.local",
		Summary: string(payload),
		Risk:    RiskLow,
	}, nil
}
