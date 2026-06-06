package handlers

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type fakeLocalSearcher struct {
	query   string
	params  LocalSearchParams
	results []search.LocalFileSearchResult
	err     error
	calls   int
}

func (s *fakeLocalSearcher) SearchLocal(_ context.Context, query string, params LocalSearchParams) ([]search.LocalFileSearchResult, error) {
	s.calls++
	s.query = query
	s.params = params
	return append([]search.LocalFileSearchResult(nil), s.results...), s.err
}

func TestSearchHandlerReturnsSanitizedEvidence(t *testing.T) {
	searcher := &fakeLocalSearcher{results: []search.LocalFileSearchResult{{
		Title:   "",
		Path:    "/Users/me/Private/Plan.md",
		URI:     "file:///Users/me/Private/Plan.md",
		Snippet: "/Users/me/Private/Plan.md",
		Source:  "fake",
	}}}
	handler := NewSearchHandler(searcher)

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-1", Message: "plan", ForceKind: contract.IntentKindSearch},
		Route:   contract.AgentRoute{Kind: contract.IntentKindSearch, Query: "plan"},
	}, nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if searcher.calls != 1 || searcher.query != "plan" {
		t.Fatalf("search calls=%d query=%q", searcher.calls, searcher.query)
	}
	if len(result.Evidence) != 1 || result.Evidence[0].Title != "Plan.md" {
		t.Fatalf("evidence = %#v", result.Evidence)
	}
	encoded := result.Evidence[0].URI + result.Evidence[0].Snippet
	if strings.Contains(encoded, "file://") || strings.Contains(encoded, "/Users/me") {
		t.Fatalf("evidence leaked local path data: %#v", result.Evidence[0])
	}
}

func TestSearchHandlerMissOffersLocalRefinement(t *testing.T) {
	searcher := &fakeLocalSearcher{}
	handler := NewSearchHandler(searcher)

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-1", Message: "missing"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindSearch, Query: "missing"},
	}, nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Type != "search.refine_local" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
}
