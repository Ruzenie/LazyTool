package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/assets"
)

type fakeAssetBackend struct {
	sources     []assets.Source
	source      assets.Source
	assetList   assets.AssetListResponse
	detail      assets.AssetDetail
	plan        assets.OperationPlan
	scanResult  assets.ScanResult
	receivedReq assets.OperationPlanRequest
	deletedID   string
}

func (b *fakeAssetBackend) ListSources(context.Context) ([]assets.Source, error) {
	return b.sources, nil
}

func (b *fakeAssetBackend) UpsertSource(_ context.Context, source assets.Source) (assets.Source, error) {
	b.source = source
	if b.source.ID == "" {
		b.source.ID = "source-1"
	}
	return b.source, nil
}

func (b *fakeAssetBackend) DeleteSource(context.Context, string) error {
	return nil
}

func (b *fakeAssetBackend) ScanSource(context.Context, string) (assets.ScanResult, error) {
	return b.scanResult, nil
}

func (b *fakeAssetBackend) ListAssets(context.Context, assets.AssetFilters) (assets.AssetListResponse, error) {
	return b.assetList, nil
}

func (b *fakeAssetBackend) GetAsset(context.Context, string) (assets.AssetDetail, error) {
	return b.detail, nil
}

func (b *fakeAssetBackend) DeleteAsset(_ context.Context, id string) (assets.OperationPlan, error) {
	b.deletedID = id
	return b.plan, nil
}

func (b *fakeAssetBackend) CreateOperationPlan(_ context.Context, req assets.OperationPlanRequest) (assets.OperationPlan, error) {
	b.receivedReq = req
	return b.plan, nil
}

func (b *fakeAssetBackend) ConfirmOperationPlan(context.Context, string) (assets.OperationPlan, error) {
	return b.plan, nil
}

func (b *fakeAssetBackend) ExecuteOperationPlan(context.Context, string) (assets.OperationPlan, error) {
	return b.plan, nil
}

func TestListAssetsHandlerParsesFilters(t *testing.T) {
	backend := &fakeAssetBackend{assetList: assets.AssetListResponse{Assets: []assets.AssetSummary{{Asset: assets.Asset{ID: "asset-1", Title: "Hero"}}}, Total: 1}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/assets?kind=image&status=available&limit=25", nil)

	ListAssetsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response assets.AssetListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Total != 1 || response.Assets[0].ID != "asset-1" {
		t.Fatalf("response = %#v", response)
	}
}

func TestListAssetsHandlerReturnsEmptyArray(t *testing.T) {
	backend := &fakeAssetBackend{assetList: assets.AssetListResponse{Assets: []assets.AssetSummary{}, Total: 0, Limit: 50}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/assets", nil)

	ListAssetsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["assets"]) != "[]" {
		t.Fatalf("assets should encode as [], got body=%s", rec.Body.String())
	}
}

func TestCreateAssetSourceHandlerTrimsRequest(t *testing.T) {
	backend := &fakeAssetBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/asset-sources", strings.NewReader(`{"type":"watched_folder","title":" Assets ","path":" /tmp/assets ","enabled":true}`))

	CreateAssetSourceHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.source.Title != "Assets" || backend.source.Path != "/tmp/assets" || !backend.source.Enabled {
		t.Fatalf("source = %#v", backend.source)
	}
}

func TestCreateOperationPlanHandlerDecodesItems(t *testing.T) {
	backend := &fakeAssetBackend{plan: assets.OperationPlan{ID: "plan-1", Status: assets.PlanStatusDraft}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/assets/operation-plans", strings.NewReader(`{"created_by":"agent","items":[{"asset_id":"asset-1","operation_type":"delete"}]}`))

	CreateAssetOperationPlanHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.receivedReq.CreatedBy != "agent" || len(backend.receivedReq.Items) != 1 {
		t.Fatalf("request = %#v", backend.receivedReq)
	}
}

func TestDeleteAssetHandlerDeletesAsset(t *testing.T) {
	backend := &fakeAssetBackend{plan: assets.OperationPlan{ID: "plan-1", Status: assets.PlanStatusCompleted}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/assets/asset-1", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", "asset-1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	DeleteAssetHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.deletedID != "asset-1" {
		t.Fatalf("deleted ID = %q", backend.deletedID)
	}
	var response map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response["status"] != "deleted" || response["plan_id"] != "plan-1" {
		t.Fatalf("response = %#v", response)
	}
}

func TestGetAssetHandlerReturnsNotFound(t *testing.T) {
	backend := &assetBackendNotFound{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/assets/missing", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", "missing")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	GetAssetHandler(backend)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

type assetBackendNotFound struct{ fakeAssetBackend }

func (b *assetBackendNotFound) GetAsset(context.Context, string) (assets.AssetDetail, error) {
	return assets.AssetDetail{}, assets.ErrAssetNotFound
}
