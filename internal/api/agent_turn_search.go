package api

import (
	"context"
	"errors"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/search"
)

const agentTurnSearchLimit = 8

type agentTurnSearchHandler struct {
	s *Server
}

type agentTurnSearchParams struct {
	SourceID   string
	PathPrefix string
	DocumentID string
}

func (h agentTurnSearchHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	route := localSearchRouteForTurn(turn)
	query := agentTurnSearchQuery(turn)
	params := agentTurnSearchParamsFromTurn(turn)
	emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindSearch), "handler": "local_search"})
	emit(contract.EventSearchStep, map[string]any{
		"phase":       "started",
		"provider":    agentTurnSearchProviderName(params),
		"query":       query,
		"scoped":      params.hasScope(),
		"source_id":   params.SourceID,
		"path_prefix": params.PathPrefix,
		"document_id": params.DocumentID,
	})

	results, err := h.searchLocal(ctx, query, params)
	if errors.Is(err, search.ErrSpotlightUnsupported) {
		err = nil
	}
	if err != nil {
		return contract.AgentTurnResult{
			Message: "Local search failed before enough evidence could be collected.",
			Trace: []contract.TraceItem{{
				Component: "search",
				Message:   "local search provider failed",
				Data:      map[string]any{"provider": agentTurnSearchProviderName(params), "query": query},
			}},
		}, err
	}

	evidence := searchEvidenceForAgentTurn(results)
	emit(contract.EventSearchStep, map[string]any{
		"phase":        "completed",
		"provider":     agentTurnSearchProviderName(params),
		"query":        query,
		"result_count": len(evidence),
		"scoped":       params.hasScope(),
	})

	trace := []contract.TraceItem{
		{Component: "router", Message: "search route selected", Data: map[string]any{"kind": string(route.Kind), "name": route.Name, "scope": route.Scope}},
		{Component: "search", Message: "local search completed", Data: map[string]any{"provider": agentTurnSearchProviderName(params), "query": query, "result_count": len(evidence)}},
	}
	if len(evidence) == 0 {
		proposals := localSearchMissProposals(turn, route, query)
		for _, proposal := range proposals {
			emit(contract.EventProposalCreated, map[string]any{"proposal": proposal})
		}
		return contract.AgentTurnResult{
			Message:   localSearchMissMessage(turn.Request.AllowNetwork),
			Proposals: proposals,
			Trace:     trace,
		}, nil
	}

	proposals := []contract.AgentProposal{}
	message := "I found local evidence that may answer this search."
	if len(evidence) > 1 {
		proposal := localSearchSelectionProposal(turn, route, query, evidence)
		proposals = append(proposals, proposal)
		emit(contract.EventProposalCreated, map[string]any{"proposal": proposal})
		message = "I found multiple local matches. Select the target you want to continue with."
	}
	return contract.AgentTurnResult{
		Message:   message,
		Proposals: proposals,
		Evidence:  evidence,
		Trace:     trace,
	}, nil
}

func (h agentTurnSearchHandler) searchLocal(ctx context.Context, query string, params agentTurnSearchParams) ([]search.LocalFileSearchResult, error) {
	if params.hasScope() {
		return h.searchIndexedLocal(ctx, query, params)
	}
	provider := h.localFileSearchProvider()
	if provider == nil {
		return []search.LocalFileSearchResult{}, nil
	}
	return provider.Search(ctx, query, agentTurnSearchLimit)
}

func (h agentTurnSearchHandler) searchIndexedLocal(ctx context.Context, query string, params agentTurnSearchParams) ([]search.LocalFileSearchResult, error) {
	if h.s == nil || h.s.searchService() == nil {
		return []search.LocalFileSearchResult{}, nil
	}
	response, err := h.s.querySearchPlanned(ctx, h.s.searchService(), search.QueryRequest{
		Query:      query,
		Limit:      agentTurnSearchLimit,
		SourceID:   params.SourceID,
		PathPrefix: params.PathPrefix,
		DocumentID: params.DocumentID,
		PathOnly:   true,
	})
	if err != nil {
		return nil, err
	}
	results := make([]search.LocalFileSearchResult, 0, len(response.Hits))
	for _, hit := range response.Hits {
		results = append(results, search.LocalFileSearchResult{
			Title:     hit.Title,
			Path:      firstNonEmptySearchValue(hit.RelativePath, hit.URI),
			URI:       hit.URI,
			Snippet:   hit.Snippet,
			UpdatedAt: hit.UpdatedAt,
			Source:    firstNonEmptySearchValue(hit.SourceTitle, hit.SourceID, "indexed_local"),
		})
	}
	return results, nil
}

func (h agentTurnSearchHandler) localFileSearchProvider() search.LocalFileSearchProvider {
	if h.s != nil && h.s.localFileSearchProvider != nil {
		return h.s.localFileSearchProvider
	}
	return search.NewSpotlightSearchProvider()
}

func localSearchRouteForTurn(turn pipeline.Turn) contract.AgentRoute {
	route := turn.Route
	if turn.Request.ControlAction == contract.ControlContinueLocalSearch && turn.Request.Context != nil && turn.Request.Context.PreviousRoute != nil && turn.Request.Context.PreviousRoute.Kind == contract.IntentKindSearch {
		route = *turn.Request.Context.PreviousRoute
	}
	route.Kind = contract.IntentKindSearch
	if route.Name == "" {
		route.Name = contract.IntentNameLocalMachineSearch
	}
	route.Scope = contract.ScopeLocal
	route.AllowNetwork = false
	return route
}

func agentTurnSearchQuery(turn pipeline.Turn) string {
	if turn.Request.ControlAction == contract.ControlContinueLocalSearch && turn.Request.Context != nil && turn.Request.Context.PreviousRoute != nil && turn.Request.Context.PreviousRoute.Kind == contract.IntentKindSearch {
		if query := strings.TrimSpace(turn.Request.Context.PreviousRoute.Query); query != "" {
			return query
		}
	}
	if query := strings.TrimSpace(turn.Route.Query); query != "" {
		return query
	}
	return strings.TrimSpace(turn.Request.Message)
}

func agentTurnSearchParamsFromTurn(turn pipeline.Turn) agentTurnSearchParams {
	params := agentTurnSearchParams{}
	applyAgentTurnSearchParamMap(&params, turn.Route.Params)
	if turn.Request.Context != nil {
		applyAgentTurnSearchParamMap(&params, turn.Request.Context.Params)
		if turn.Request.ControlAction == contract.ControlContinueLocalSearch && turn.Request.Context.PreviousRoute != nil && turn.Request.Context.PreviousRoute.Kind == contract.IntentKindSearch {
			applyAgentTurnSearchParamMap(&params, turn.Request.Context.PreviousRoute.Params)
		}
	}
	return params
}

func applyAgentTurnSearchParamMap(params *agentTurnSearchParams, raw map[string]any) {
	if params == nil || raw == nil {
		return
	}
	if params.SourceID == "" {
		params.SourceID = stringMapValue(raw, "source_id")
	}
	if params.PathPrefix == "" {
		params.PathPrefix = stringMapValue(raw, "path_prefix")
	}
	if params.DocumentID == "" {
		params.DocumentID = stringMapValue(raw, "document_id")
	}
}

func stringMapValue(raw map[string]any, key string) string {
	value, ok := raw[key]
	if !ok || value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func (p agentTurnSearchParams) hasScope() bool {
	return p.SourceID != "" || p.PathPrefix != "" || p.DocumentID != ""
}

func agentTurnSearchProviderName(params agentTurnSearchParams) string {
	if params.hasScope() {
		return "indexed_local"
	}
	return "local_file"
}

func searchEvidenceForAgentTurn(results []search.LocalFileSearchResult) []contract.AgentEvidence {
	evidence := make([]contract.AgentEvidence, 0, len(results))
	for i, result := range results {
		if i >= agentTurnSearchLimit {
			break
		}
		title := strings.TrimSpace(result.Title)
		uri := strings.TrimSpace(result.URI)
		path := strings.TrimSpace(result.Path)
		if title == "" {
			title = firstNonEmptySearchValue(path, uri, "Local result")
		}
		source := strings.TrimSpace(result.Source)
		if source == "" {
			source = "local"
		}
		evidence = append(evidence, contract.AgentEvidence{
			ID:      agentTurnEvidenceID(i),
			Title:   title,
			URI:     firstNonEmptySearchValue(uri, path),
			Snippet: strings.TrimSpace(result.Snippet),
			Source:  source,
		})
	}
	return evidence
}

func localSearchSelectionProposal(turn pipeline.Turn, route contract.AgentRoute, query string, evidence []contract.AgentEvidence) contract.AgentProposal {
	targets := make([]map[string]any, 0, len(evidence))
	for _, item := range evidence {
		targets = append(targets, map[string]any{
			"id":      item.ID,
			"title":   item.Title,
			"uri":     item.URI,
			"snippet": item.Snippet,
			"source":  item.Source,
		})
	}
	return contract.AgentProposal{
		Type:  "search.select_target",
		ID:    agentTurnProposalID(turn.Request.TurnID, "search-selection"),
		Title: "Select local result",
		Payload: map[string]any{
			"control_action": contract.ControlSelectSearchTarget,
			"query":          query,
			"previous_route": route,
			"targets":        targets,
		},
	}
}

func localSearchMissProposals(turn pipeline.Turn, route contract.AgentRoute, query string) []contract.AgentProposal {
	proposals := []contract.AgentProposal{{
		Type:  "search.refine_local",
		ID:    agentTurnProposalID(turn.Request.TurnID, "search-refine-local"),
		Title: "Refine local search",
		Payload: map[string]any{
			"control_action": contract.ControlContinueLocalSearch,
			"query":          query,
			"previous_route": route,
		},
	}}
	if turn.Request.AllowNetwork {
		proposals = append(proposals, contract.AgentProposal{
			Type:  "research.supplement",
			ID:    agentTurnProposalID(turn.Request.TurnID, "research-supplement"),
			Title: "Supplement with research",
			Payload: map[string]any{
				"control_action": contract.ControlSupplementWithResearch,
				"query":          query,
			},
		})
	}
	return proposals
}

func localSearchMissMessage(allowNetwork bool) string {
	if allowNetwork {
		return "Local search did not find enough evidence. You can refine the local query or explicitly supplement with research."
	}
	return "Local search did not find enough evidence. Refine the local query and I can search locally again."
}

func agentTurnEvidenceID(index int) string {
	if index < 0 {
		index = 0
	}
	return "local-" + string(rune('a'+index))
}

func agentTurnProposalID(turnID, suffix string) string {
	turnID = strings.TrimSpace(turnID)
	if turnID == "" {
		return suffix
	}
	return turnID + "-" + suffix
}

func firstNonEmptySearchValue(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
