package api

import (
	"context"
	"errors"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func (s *Server) SearchLocal(ctx context.Context, query string, params handlers.LocalSearchParams) ([]search.LocalFileSearchResult, error) {
	if params.HasScope() {
		return s.searchIndexedLocalForAgentTurn(ctx, query, params)
	}
	return s.searchCompositeLocalForAgentTurn(ctx, query)
}

func (s *Server) searchCompositeLocalForAgentTurn(ctx context.Context, query string) ([]search.LocalFileSearchResult, error) {
	providerResults := []search.LocalFileSearchResult{}
	indexedResults := []search.LocalFileSearchResult{}
	var firstErr error
	provider := s.localFileSearchProviderForAgentTurn()
	if provider != nil {
		results, err := provider.Search(ctx, query, handlers.LocalSearchLimit)
		switch {
		case err == nil:
			providerResults = append(providerResults, results...)
		case errors.Is(err, search.ErrSpotlightUnsupported):
		case firstErr == nil:
			firstErr = err
		}
	}
	if err := s.refreshDefaultAppSearchSourceForAgentTurn(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	results, err := s.searchIndexedLocalForAgentTurn(ctx, query, handlers.LocalSearchParams{})
	if err == nil {
		indexedResults = append(indexedResults, results...)
	} else if firstErr == nil {
		firstErr = err
	}
	results = mergeAgentTurnLocalSearchResults(providerResults, indexedResults)
	if len(results) > 0 || firstErr == nil {
		return results, nil
	}
	return nil, firstErr
}

func (s *Server) refreshDefaultAppSearchSourceForAgentTurn(ctx context.Context) error {
	if s == nil || s.searchService() == nil {
		return nil
	}
	store := s.searchService()
	source, err := s.ensureDefaultAppSearchSource(store)
	if err != nil {
		return err
	}
	_, err = s.indexAppSearchSource(ctx, store, source)
	return err
}

func (s *Server) searchIndexedLocalForAgentTurn(ctx context.Context, query string, params handlers.LocalSearchParams) ([]search.LocalFileSearchResult, error) {
	if s == nil || s.searchService() == nil {
		return []search.LocalFileSearchResult{}, nil
	}
	response, err := s.searchService().Query(ctx, search.QueryRequest{
		Query:      query,
		Limit:      handlers.LocalSearchLimit,
		SourceID:   params.SourceID,
		PathPrefix: params.PathPrefix,
		DocumentID: params.DocumentID,
	})
	if err != nil {
		return nil, err
	}
	results := make([]search.LocalFileSearchResult, 0, len(response.Hits))
	for _, hit := range response.Hits {
		results = append(results, search.LocalFileSearchResult{
			Title:     hit.Title,
			Path:      firstNonEmptyAgentTurnSearchValue(hit.RelativePath, hit.URI),
			URI:       hit.URI,
			Snippet:   hit.Snippet,
			UpdatedAt: hit.UpdatedAt,
			Source:    firstNonEmptyAgentTurnSearchValue(hit.SourceTitle, hit.SourceID, "indexed_local"),
		})
	}
	return results, nil
}

func (s *Server) localFileSearchProviderForAgentTurn() search.LocalFileSearchProvider {
	if s != nil && s.localFileSearchProvider != nil {
		return s.localFileSearchProvider
	}
	return search.NewSpotlightSearchProvider()
}

func mergeAgentTurnLocalSearchResults(providerResults, indexedResults []search.LocalFileSearchResult) []search.LocalFileSearchResult {
	if len(providerResults) == 0 {
		return append([]search.LocalFileSearchResult(nil), indexedResults...)
	}
	if len(indexedResults) == 0 {
		return append([]search.LocalFileSearchResult(nil), providerResults...)
	}
	merged := make([]search.LocalFileSearchResult, 0, len(providerResults)+len(indexedResults))
	for i := 0; i < len(providerResults) || i < len(indexedResults); i++ {
		if i < len(providerResults) {
			merged = append(merged, providerResults[i])
		}
		if i < len(indexedResults) {
			merged = append(merged, indexedResults[i])
		}
	}
	return merged
}

func firstNonEmptyAgentTurnSearchValue(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
