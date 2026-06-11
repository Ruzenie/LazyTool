package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type fakeAssetPlanProvider struct {
	req AssetPlanRequest
}

func (p *fakeAssetPlanProvider) CreateAssetPlan(_ context.Context, req AssetPlanRequest) (AssetPlanResult, error) {
	p.req = req
	return AssetPlanResult{PlanID: "plan-1", Status: "draft", Summary: "delete 1 asset"}, nil
}

func TestAssetPlanToolCreatesDraftOnly(t *testing.T) {
	provider := &fakeAssetPlanProvider{}
	def := assetPlanDefinition(provider)

	receipt, err := def.Executor.Execute(context.Background(), Context{}, automation.Preview{
		Input: map[string]any{
			"asset_ids": []any{"asset-1"},
			"operation": "delete",
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	if provider.req.Operation != "delete" || len(provider.req.AssetIDs) != 1 || provider.req.AssetIDs[0] != "asset-1" {
		t.Fatalf("req = %#v", provider.req)
	}
	var payload AssetPlanResult
	if err := json.Unmarshal([]byte(receipt.Summary), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.PlanID != "plan-1" || !strings.Contains(def.Description, "确认") {
		t.Fatalf("result=%#v definition=%#v", payload, def)
	}
	if def.AllowWhitelist || def.SupportsPreview {
		t.Fatalf("asset plan tool must not support whitelist or preview execution: %#v", def)
	}
}
