package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/assets"
)

func (s *Server) assetSvc() (*assets.Service, error) {
	if s.assetService == nil {
		return nil, errString("asset service is not configured")
	}
	return s.assetService, nil
}

func (s *Server) ListSources(ctx context.Context) ([]assets.Source, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return nil, err
	}
	return svc.ListSources(ctx)
}

func (s *Server) UpsertSource(ctx context.Context, source assets.Source) (assets.Source, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.Source{}, err
	}
	return svc.UpsertSource(ctx, source)
}

func (s *Server) DeleteSource(ctx context.Context, id string) error {
	svc, err := s.assetSvc()
	if err != nil {
		return err
	}
	return svc.DeleteSource(ctx, id)
}

func (s *Server) ScanSource(ctx context.Context, id string) (assets.ScanResult, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.ScanResult{}, err
	}
	return svc.ScanSource(ctx, id)
}

func (s *Server) ListAssets(ctx context.Context, filters assets.AssetFilters) (assets.AssetListResponse, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.AssetListResponse{}, err
	}
	return svc.ListAssets(ctx, filters)
}

func (s *Server) GetAsset(ctx context.Context, id string) (assets.AssetDetail, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.AssetDetail{}, err
	}
	return svc.GetAsset(ctx, id)
}

func (s *Server) DeleteAsset(ctx context.Context, id string) (assets.OperationPlan, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.OperationPlan{}, err
	}
	return svc.DeleteAsset(ctx, id)
}

func (s *Server) CreateOperationPlan(ctx context.Context, req assets.OperationPlanRequest) (assets.OperationPlan, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.OperationPlan{}, err
	}
	return svc.CreateOperationPlan(ctx, req)
}

func (s *Server) ConfirmOperationPlan(ctx context.Context, id string) (assets.OperationPlan, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.OperationPlan{}, err
	}
	return svc.ConfirmOperationPlan(ctx, id)
}

func (s *Server) ExecuteOperationPlan(ctx context.Context, id string) (assets.OperationPlan, error) {
	svc, err := s.assetSvc()
	if err != nil {
		return assets.OperationPlan{}, err
	}
	return svc.ExecuteOperationPlan(ctx, id)
}
