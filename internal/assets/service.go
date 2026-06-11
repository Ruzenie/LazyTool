package assets

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

type Service struct {
	store   *Store
	options Options
	indexer *Indexer
}

func NewService(store *Store, options Options) *Service {
	return &Service{
		store:   store,
		options: options,
		indexer: NewIndexer(store),
	}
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
	source, err := s.store.GetSource(sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return ScanResult{}, errors.New("source not found")
	}
	if err != nil {
		return ScanResult{}, err
	}
	if err := ctx.Err(); err != nil {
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
