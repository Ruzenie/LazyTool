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
		return assetPlanDefinition(e.AssetPlans)
	})
}

func assetPlanDefinition(provider AssetPlanProvider) ToolDefinition {
	return ToolDefinition{
		Name:        "assets.plan_operation",
		Title:       "创建资产操作预案",
		Description: "为资产创建重命名、移动或删除预案。该工具只创建预案，不会执行文件操作；必须由用户在界面确认后才会执行。",
		Category:    CategoryAssets,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"asset_ids":  {Type: "array", Description: "资产 ID 列表"},
			"operation":  {Type: "string", Description: "操作类型", Enum: []string{"rename", "move", "delete"}},
			"target_dir": {Type: "string", Description: "移动目标目录"},
			"new_name":   {Type: "string", Description: "重命名后的文件名"},
		}, Required: []string{"asset_ids", "operation"}},
		Risk:            RiskMedium,
		Permissions:     []Permission{},
		SupportsPreview: false,
		AllowWhitelist:  false,
		Fingerprint: func(input map[string]any) string {
			return strings.Join(assetIDsInput(input, "asset_ids"), ",") + ":" + stringInput(input, "operation") + ":" + stringInput(input, "target_dir") + ":" + stringInput(input, "new_name")
		},
		Summary: func(input map[string]any) string {
			return "创建资产操作预案：" + stringInput(input, "operation")
		},
		Executor: assetPlanExecutor{provider: provider},
	}
}

type assetPlanExecutor struct {
	provider AssetPlanProvider
}

func (e assetPlanExecutor) Execute(ctx context.Context, _ Context, preview automation.Preview) (automation.Receipt, error) {
	if e.provider == nil {
		return automation.Receipt{}, fmt.Errorf("asset plan capability is not configured")
	}
	operation := strings.TrimSpace(stringInput(preview.Input, "operation"))
	if operation == "" {
		return automation.Receipt{}, fmt.Errorf("operation is required")
	}
	assetIDs := assetIDsInput(preview.Input, "asset_ids")
	if len(assetIDs) == 0 {
		return automation.Receipt{}, fmt.Errorf("asset_ids are required")
	}
	result, err := e.provider.CreateAssetPlan(ctx, AssetPlanRequest{
		AssetIDs:  assetIDs,
		Operation: operation,
		TargetDir: stringInput(preview.Input, "target_dir"),
		NewName:   stringInput(preview.Input, "new_name"),
	})
	if err != nil {
		return automation.Receipt{}, err
	}
	payload, _ := json.Marshal(result)
	return automation.Receipt{
		Status:  "success",
		Action:  "assets.plan_operation",
		Summary: string(payload),
		Risk:    RiskMedium,
	}, nil
}

func assetIDsInput(input map[string]any, field string) []string {
	values, _ := input[field].([]any)
	ids := make([]string, 0, len(values))
	for _, value := range values {
		id, _ := value.(string)
		id = strings.TrimSpace(id)
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}
