package api

import (
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func (s *Server) ListTaskResults(limit int) ([]core.TaskResult, error) {
	if s == nil || s.store == nil {
		return nil, errString("task store is not configured")
	}
	return s.store.ListTaskResults(limit)
}

func (s *Server) DeleteTaskResult(id string) (bool, error) {
	if s == nil || s.store == nil {
		return false, errString("task store is not configured")
	}
	deleted, err := s.store.DeleteTaskResult(id)
	if err != nil {
		return false, err
	}
	if deleted {
		s.deleteSearchDocument(search.SourceApp, "lazytool://tasks/"+id)
	}
	return deleted, nil
}
