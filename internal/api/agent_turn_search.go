package api

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/search"
)

const agentTurnSearchLimit = 8

var localAbsolutePathPattern = regexp.MustCompile(`(^|[\s"'(:])/[^\s]+`)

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
	emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindSearch), "handler": "local_search"})
	if evidence, ok := selectedTargetEvidenceForAgentTurn(turn); ok {
		emit(contract.EventSearchStep, map[string]any{
			"phase":     "selected",
			"provider":  "selected_target",
			"query":     query,
			"selection": true,
		})
		return contract.AgentTurnResult{
			Message:  "Selected local result.",
			Evidence: []contract.AgentEvidence{evidence},
			Trace: []contract.TraceItem{
				{Component: "router", Message: "search target selected", Data: map[string]any{"kind": string(route.Kind), "name": route.Name, "scope": route.Scope}},
				{Component: "search", Message: "used selected target without rerunning search", Data: map[string]any{"query": query}},
			},
		}, nil
	}

	params := agentTurnSearchParamsFromTurn(turn)
	emit(contract.EventSearchStep, map[string]any{
		"phase":           "started",
		"provider":        agentTurnSearchProviderName(params),
		"query":           query,
		"scoped":          params.hasScope(),
		"source_id":       params.SourceID,
		"has_path_prefix": params.PathPrefix != "",
		"document_id":     params.DocumentID,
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
	return h.searchCompositeLocal(ctx, query)
}

func (h agentTurnSearchHandler) searchCompositeLocal(ctx context.Context, query string) ([]search.LocalFileSearchResult, error) {
	providerResults := []search.LocalFileSearchResult{}
	indexedResults := []search.LocalFileSearchResult{}
	var firstErr error
	provider := h.localFileSearchProvider()
	if provider != nil {
		results, err := provider.Search(ctx, query, agentTurnSearchLimit)
		switch {
		case err == nil:
			providerResults = append(providerResults, results...)
		case errors.Is(err, search.ErrSpotlightUnsupported):
		case firstErr == nil:
			firstErr = err
		}
	}
	if err := h.refreshDefaultAppSearchSource(ctx); err != nil && firstErr == nil {
		firstErr = err
	}
	results, err := h.searchIndexedLocal(ctx, query, agentTurnSearchParams{})
	if err == nil {
		indexedResults = append(indexedResults, results...)
	} else if firstErr == nil {
		firstErr = err
	}
	results = mergeAgentTurnLocalResults(providerResults, indexedResults)
	if len(results) > 0 || firstErr == nil {
		return results, nil
	}
	return nil, firstErr
}

func (h agentTurnSearchHandler) refreshDefaultAppSearchSource(ctx context.Context) error {
	if h.s == nil || h.s.searchService() == nil {
		return nil
	}
	store := h.s.searchService()
	source, err := h.s.ensureDefaultAppSearchSource(store)
	if err != nil {
		return err
	}
	_, err = h.s.indexAppSearchSource(ctx, store, source)
	return err
}

func (h agentTurnSearchHandler) searchIndexedLocal(ctx context.Context, query string, params agentTurnSearchParams) ([]search.LocalFileSearchResult, error) {
	if h.s == nil || h.s.searchService() == nil {
		return []search.LocalFileSearchResult{}, nil
	}
	response, err := h.s.searchService().Query(ctx, search.QueryRequest{
		Query:      query,
		Limit:      agentTurnSearchLimit,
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
	return "local_composite"
}

func searchEvidenceForAgentTurn(results []search.LocalFileSearchResult) []contract.AgentEvidence {
	evidence := make([]contract.AgentEvidence, 0, len(results))
	for i, result := range results {
		if i >= agentTurnSearchLimit {
			break
		}
		title := safeLocalSearchTitle(result.Title, result.Path, result.URI)
		source := strings.TrimSpace(result.Source)
		if source == "" {
			source = "local"
		}
		id := agentTurnEvidenceID(i)
		evidence = append(evidence, contract.AgentEvidence{
			ID:      id,
			Title:   title,
			URI:     opaqueLocalSearchURI(id),
			Snippet: safeLocalSearchSnippet(result.Snippet, source),
			Source:  source,
		})
	}
	return evidence
}

func selectedTargetEvidenceForAgentTurn(turn pipeline.Turn) (contract.AgentEvidence, bool) {
	if turn.Request.ControlAction != contract.ControlSelectSearchTarget || turn.Request.Context == nil || turn.Request.Context.SelectedTarget == nil {
		return contract.AgentEvidence{}, false
	}
	target := turn.Request.Context.SelectedTarget
	id := "selected-target"
	title := safeLocalSearchTitle(target.Title, target.Path, target.URI)
	source := firstNonEmptySearchValue(target.SourceTitle, target.Type, "local")
	return contract.AgentEvidence{
		ID:      id,
		Title:   title,
		URI:     opaqueLocalSearchURI(id),
		Snippet: safeLocalSearchSnippet(target.Summary, source),
		Source:  source,
	}, true
}

func mergeAgentTurnLocalResults(providerResults, indexedResults []search.LocalFileSearchResult) []search.LocalFileSearchResult {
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
			"previous_route": safeLocalSearchProposalRoute(route),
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
			"previous_route": safeLocalSearchProposalRoute(route),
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

func safeLocalSearchProposalRoute(route contract.AgentRoute) contract.AgentRoute {
	route.AllowNetwork = false
	if route.Params != nil {
		params := map[string]any{}
		for _, key := range []string{"source_id", "document_id"} {
			if value := strings.TrimSpace(stringMapValue(route.Params, key)); value != "" {
				params[key] = value
			}
		}
		if len(params) > 0 {
			route.Params = params
		} else {
			route.Params = nil
		}
	}
	return route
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

func opaqueLocalSearchURI(id string) string {
	return "local://agent-turn/" + strings.TrimSpace(id)
}

func safeLocalSearchTitle(title, pathValue, uriValue string) string {
	title = strings.TrimSpace(title)
	if title != "" && !containsUnsafeLocalReference(title) {
		return title
	}
	for _, value := range []string{title, pathValue, uriValue} {
		if base := localReferenceBaseName(value); base != "" {
			return base
		}
	}
	return "Local result"
}

func localReferenceBaseName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(value), "file://") {
		parsed, err := url.Parse(value)
		if err == nil {
			value = parsed.Path
			if unescaped, err := url.PathUnescape(value); err == nil {
				value = unescaped
			}
		}
	}
	base := filepath.Base(value)
	if base == "." || base == string(filepath.Separator) || base == "" || strings.HasPrefix(strings.ToLower(base), "file:") {
		return ""
	}
	return base
}

func safeLocalSearchSnippet(snippet, source string) string {
	snippet = strings.TrimSpace(snippet)
	if snippet != "" && !containsUnsafeLocalReference(snippet) {
		return snippet
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = "local"
	}
	return "Local match from " + source + "."
}

func containsUnsafeLocalReference(value string) bool {
	lower := strings.ToLower(value)
	return strings.Contains(lower, "file://") ||
		strings.Contains(lower, `:\`) ||
		localAbsolutePathPattern.MatchString(value)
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
