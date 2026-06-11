package assets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Service struct {
	store      *Store
	options    Options
	indexer    *Indexer
	operations *OperationManager
}

func NewService(store *Store, options Options) *Service {
	options.DataDir = normalizeDataDir(options.DataDir)
	return &Service{
		store:      store,
		options:    options,
		indexer:    NewIndexer(store),
		operations: NewOperationManager(store, InternalTrashAdapter{DataDir: options.DataDir}),
	}
}

func normalizeDataDir(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
			path = filepath.Join(cacheDir, "LazyTool", "assets")
		} else {
			path = filepath.Join(os.TempDir(), "LazyTool", "assets")
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(abs)
}

func (s *Service) Store() *Store {
	return s.store
}

func (s *Service) UpsertSource(ctx context.Context, source Source) (Source, error) {
	source.Title = strings.TrimSpace(source.Title)
	source.Path = strings.TrimSpace(source.Path)
	if source.Type == "" {
		return Source{}, errors.New("source type is required")
	}
	if source.Title == "" {
		return Source{}, errors.New("source title is required")
	}
	if source.Type == SourceTypeWatchedFolder && source.Path == "" {
		return Source{}, errors.New("watched folder path is required")
	}
	if source.Type == SourceTypeWatchedFolder {
		path, err := validateWatchedFolderPath(source.Path)
		if err != nil {
			return Source{}, err
		}
		source.Path = path
	}
	isNewSource := source.ID == ""
	if isNewSource && !source.Enabled {
		source.Enabled = true
	}
	if source.ID == "" {
		source.ID = NewSourceID(source.Type, source.Title, source.Path)
	}
	if source.Status == "" {
		source.Status = SourceStatusIdle
	}
	if err := ctx.Err(); err != nil {
		return Source{}, err
	}
	if err := s.store.UpsertSource(source); err != nil {
		return Source{}, err
	}
	return s.store.GetSource(source.ID)
}

func (s *Service) ListSources(ctx context.Context) ([]Source, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.store.ListSources()
}

func (s *Service) DeleteSource(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.store.DeleteSource(id)
}

func (s *Service) ListAssets(ctx context.Context, filters AssetFilters) (AssetListResponse, error) {
	if err := ctx.Err(); err != nil {
		return AssetListResponse{}, err
	}
	return s.store.ListAssets(filters)
}

func (s *Service) GetAsset(ctx context.Context, id string) (AssetDetail, error) {
	if err := ctx.Err(); err != nil {
		return AssetDetail{}, err
	}
	return s.store.GetAsset(id)
}

func (s *Service) ScanSource(ctx context.Context, sourceID string) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	source, err := s.store.GetSource(sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return ScanResult{}, errors.New("source not found")
	}
	if err != nil {
		return ScanResult{}, err
	}
	if !source.Enabled {
		return ScanResult{}, nil
	}
	if source.Type != SourceTypeWatchedFolder {
		return ScanResult{}, nil
	}
	return s.indexer.ScanWatchedFolder(ctx, source)
}

func (s *Service) CreateOperationPlan(ctx context.Context, req OperationPlanRequest) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	return s.operations.CreatePlan(ctx, req)
}

func (s *Service) ConfirmOperationPlan(ctx context.Context, id string) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	return s.operations.ConfirmPlan(ctx, id)
}

func (s *Service) ExecuteOperationPlan(ctx context.Context, id string) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	return s.operations.ExecutePlan(ctx, id)
}

func validateWatchedFolderPath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("watched folder path must be absolute")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve watched folder path: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("watched folder path does not exist: %s", abs)
		}
		return "", fmt.Errorf("resolve watched folder symlinks: %w", err)
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return "", fmt.Errorf("stat watched folder path: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("watched folder path is not a directory: %s", canonical)
	}
	return filepath.Clean(canonical), nil
}
