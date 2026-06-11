package api

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type serverAssetPlanProvider struct {
	s *Server
}

func (p serverAssetPlanProvider) CreateAssetPlan(ctx context.Context, req tools.AssetPlanRequest) (tools.AssetPlanResult, error) {
	if p.s == nil {
		return tools.AssetPlanResult{}, errString("asset service is not configured")
	}
	operation := assets.OperationType(strings.TrimSpace(req.Operation))
	if operation != assets.OperationTypeRename && operation != assets.OperationTypeMove && operation != assets.OperationTypeDelete {
		return tools.AssetPlanResult{}, fmt.Errorf("unsupported asset operation: %s", req.Operation)
	}
	if len(req.AssetIDs) == 0 {
		return tools.AssetPlanResult{}, errString("asset_ids are required")
	}
	items := make([]assets.OperationPlanRequestItem, 0, len(req.AssetIDs))
	for _, id := range req.AssetIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		item := assets.OperationPlanRequestItem{
			AssetID:       id,
			OperationType: operation,
		}
		switch operation {
		case assets.OperationTypeRename:
			if strings.TrimSpace(req.NewName) == "" {
				return tools.AssetPlanResult{}, errString("new_name is required for rename")
			}
			if filepath.Base(strings.TrimSpace(req.NewName)) != strings.TrimSpace(req.NewName) {
				return tools.AssetPlanResult{}, errString("new_name must be a file name, not a path")
			}
			detail, err := p.s.GetAsset(ctx, id)
			if err != nil {
				return tools.AssetPlanResult{}, err
			}
			item.TargetPath = filepath.Join(filepath.Dir(assetPathForTool(detail.Asset)), filepath.Base(strings.TrimSpace(req.NewName)))
		case assets.OperationTypeMove:
			if strings.TrimSpace(req.TargetDir) == "" {
				return tools.AssetPlanResult{}, errString("target_dir is required for move")
			}
			detail, err := p.s.GetAsset(ctx, id)
			if err != nil {
				return tools.AssetPlanResult{}, err
			}
			item.TargetPath = filepath.Join(strings.TrimSpace(req.TargetDir), filepath.Base(assetPathForTool(detail.Asset)))
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return tools.AssetPlanResult{}, errString("asset_ids are required")
	}
	plan, err := p.s.CreateOperationPlan(ctx, assets.OperationPlanRequest{
		CreatedBy: "agent",
		Items:     items,
	})
	if err != nil {
		return tools.AssetPlanResult{}, err
	}
	return tools.AssetPlanResult{
		PlanID:  plan.ID,
		Status:  string(plan.Status),
		Summary: plan.Summary,
	}, nil
}

func assetPathForTool(asset assets.Asset) string {
	if strings.TrimSpace(asset.ManagedPath) != "" {
		return asset.ManagedPath
	}
	return asset.OriginalPath
}
