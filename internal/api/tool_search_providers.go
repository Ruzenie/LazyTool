package api

import (
	"context"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

// This file adapts the Server's existing search/research engines onto the
// capability interfaces declared in internal/tools, so the builtin search.local
// and search.web tools can drive them. internal/tools never imports
// internal/api; the wiring flows the other way (router.go injects these via
// tools.DefaultExecutors), which keeps the dependency arrow correct.

// serverLocalSearchProvider implements tools.LocalSearchProvider.
type serverLocalSearchProvider struct {
	s *Server
}

func (p serverLocalSearchProvider) SearchLocal(_ context.Context, req tools.LocalSearchRequest) (tools.LocalSearchResult, error) {
	query := strings.TrimSpace(req.Query)
	result := tools.LocalSearchResult{Query: query, Scope: req.Scope, Hits: []tools.SearchHit{}}
	if query == "" {
		return result, nil
	}
	route := AgentRoute{
		Intent: AgentIntentSearch,
		Query:  query,
		Scope:  string(req.Scope),
		Source: "tool",
	}
	response, ok := p.s.agentSearchResponseForRoute(route)
	if !ok {
		return result, nil
	}
	result.Hits = hitsFromResolvedTargets(response, req.Limit)
	return result, nil
}

// serverWebResearchProvider implements tools.WebResearchProvider.
type serverWebResearchProvider struct {
	s *Server
}

func (p serverWebResearchProvider) ResearchWeb(ctx context.Context, req tools.WebResearchRequest) (tools.WebResearchResult, error) {
	query := strings.TrimSpace(req.Query)
	result := tools.WebResearchResult{Query: query, Sources: []tools.SearchHit{}}
	if query == "" {
		return result, nil
	}
	response := p.s.startAgentResearchResponse(ctx, agentapi.ChatRequest{Message: query})
	result.Answer = strings.TrimSpace(response.Message)
	result.Sources = hitsFromResolvedTargets(response, req.MaxResults)
	// SearchPerformed reflects whether the research pipeline actually ran its
	// networked stage for this request.
	result.UsedNetwork = response.SearchPerformed
	if !result.UsedNetwork {
		result.NetworkMessage = "联网调研未执行或失败，返回的是本地 baseline 回答。"
	}
	return result, nil
}

// hitsFromResolvedTargets maps the engine's resolved targets (its structured
// per-source records) into provider-neutral hits, capped at limit (<=0 = all).
func hitsFromResolvedTargets(response agentapi.ChatResponse, limit int) []tools.SearchHit {
	targets := response.Memory.LastResolvedTargets
	hits := make([]tools.SearchHit, 0, len(targets))
	for _, t := range targets {
		hit := tools.SearchHit{
			Title:   strings.TrimSpace(firstNonEmpty(t.Title, t.SourceTitle)),
			Path:    strings.TrimSpace(t.Path),
			URL:     strings.TrimSpace(t.URI),
			Snippet: strings.TrimSpace(t.Summary),
			Source:  strings.TrimSpace(t.Type),
		}
		if hit.Title == "" && hit.Path == "" && hit.URL == "" && hit.Snippet == "" {
			continue
		}
		hits = append(hits, hit)
		if limit > 0 && len(hits) >= limit {
			break
		}
	}
	return hits
}
