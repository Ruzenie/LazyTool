package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/results"
)

func (s *Server) resultStore() (*results.Store, error) {
	if s.resultsStore == nil {
		return nil, errString("result store is not configured")
	}
	return s.resultsStore, nil
}

func (s *Server) CreateResultRecord(ctx context.Context, req results.CreateRequest) (results.Record, error) {
	store, err := s.resultStore()
	if err != nil {
		return results.Record{}, err
	}
	return store.Create(ctx, req)
}

func (s *Server) GetResultRecord(ctx context.Context, id string) (results.Record, error) {
	store, err := s.resultStore()
	if err != nil {
		return results.Record{}, err
	}
	return store.Get(ctx, id)
}

func (s *Server) ListResultRecords(ctx context.Context, filters results.Filters) (results.ListResponse, error) {
	store, err := s.resultStore()
	if err != nil {
		return results.ListResponse{}, err
	}
	return store.List(ctx, filters)
}
