package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/search"
)

const LocalSearchLimit = 8

var searchLocalAbsolutePathPattern = regexp.MustCompile(`(^|[\s"'(:])/[^\s]+`)

type LocalSearchParams struct {
	SourceID   string
	PathPrefix string
	DocumentID string
}

func (p LocalSearchParams) HasScope() bool {
	return p.SourceID != "" || p.PathPrefix != "" || p.DocumentID != ""
}

type LocalSearcher interface {
	SearchLocal(context.Context, string, LocalSearchParams) ([]search.LocalFileSearchResult, error)
}

type SearchHandler struct {
	searcher LocalSearcher
}

func NewSearchHandler(searcher LocalSearcher) SearchHandler {
	return SearchHandler{searcher: searcher}
}

func (h SearchHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	route := localSearchRouteForTurn(turn)
	query := searchQueryForTurn(turn)
	emitSearchEvent(emit, contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindSearch), "handler": "local_search"})
	if evidence, ok := selectedTargetEvidenceForSearchTurn(turn); ok {
		emitSearchEvent(emit, contract.EventSearchStep, map[string]any{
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

	params := searchParamsFromTurn(turn)
	emitSearchEvent(emit, contract.EventSearchStep, map[string]any{
		"phase":           "started",
		"provider":        searchProviderName(params),
		"query":           query,
		"scoped":          params.HasScope(),
		"source_id":       params.SourceID,
		"has_path_prefix": params.PathPrefix != "",
		"document_id":     params.DocumentID,
	})

	if h.searcher == nil {
		return contract.AgentTurnResult{}, fmt.Errorf("local searcher is nil")
	}
	results, err := h.searcher.SearchLocal(ctx, query, params)
	if errors.Is(err, search.ErrSpotlightUnsupported) {
		err = nil
	}
	if err != nil {
		return contract.AgentTurnResult{
			Message: "Local search failed before enough evidence could be collected.",
			Trace: []contract.TraceItem{{
				Component: "search",
				Message:   "local search provider failed",
				Data:      map[string]any{"provider": searchProviderName(params), "query": query},
			}},
		}, err
	}

	evidence := searchEvidenceForTurn(results)
	emitSearchEvent(emit, contract.EventSearchStep, map[string]any{
		"phase":        "completed",
		"provider":     searchProviderName(params),
		"query":        query,
		"result_count": len(evidence),
		"scoped":       params.HasScope(),
	})

	trace := []contract.TraceItem{
		{Component: "router", Message: "search route selected", Data: map[string]any{"kind": string(route.Kind), "name": route.Name, "scope": route.Scope}},
		{Component: "search", Message: "local search completed", Data: map[string]any{"provider": searchProviderName(params), "query": query, "result_count": len(evidence)}},
	}
	if len(evidence) == 0 {
		proposals := localSearchMissProposals(turn, route, query)
		for _, proposal := range proposals {
			emitSearchEvent(emit, contract.EventProposalCreated, map[string]any{"proposal": proposal})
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
		emitSearchEvent(emit, contract.EventProposalCreated, map[string]any{"proposal": proposal})
		message = "I found multiple local matches. Select the target you want to continue with."
	}
	return contract.AgentTurnResult{
		Message:   message,
		Proposals: proposals,
		Evidence:  evidence,
		Trace:     trace,
	}, nil
}

func emitSearchEvent(emit pipeline.EventSink, eventType string, payload map[string]any) {
	if emit != nil {
		emit(eventType, payload)
	}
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

func searchQueryForTurn(turn pipeline.Turn) string {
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

func searchParamsFromTurn(turn pipeline.Turn) LocalSearchParams {
	params := LocalSearchParams{}
	applySearchParamMap(&params, turn.Route.Params)
	if turn.Request.Context != nil {
		applySearchParamMap(&params, turn.Request.Context.Params)
		if turn.Request.ControlAction == contract.ControlContinueLocalSearch && turn.Request.Context.PreviousRoute != nil && turn.Request.Context.PreviousRoute.Kind == contract.IntentKindSearch {
			applySearchParamMap(&params, turn.Request.Context.PreviousRoute.Params)
		}
	}
	return params
}

func applySearchParamMap(params *LocalSearchParams, raw map[string]any) {
	if params == nil || raw == nil {
		return
	}
	if params.SourceID == "" {
		params.SourceID = searchStringMapValue(raw, "source_id")
	}
	if params.PathPrefix == "" {
		params.PathPrefix = searchStringMapValue(raw, "path_prefix")
	}
	if params.DocumentID == "" {
		params.DocumentID = searchStringMapValue(raw, "document_id")
	}
}

func searchStringMapValue(raw map[string]any, key string) string {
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

func searchProviderName(params LocalSearchParams) string {
	if params.HasScope() {
		return "indexed_local"
	}
	return "local_composite"
}

func searchEvidenceForTurn(results []search.LocalFileSearchResult) []contract.AgentEvidence {
	evidence := make([]contract.AgentEvidence, 0, len(results))
	for i, result := range results {
		if i >= LocalSearchLimit {
			break
		}
		title := safeLocalSearchTitle(result.Title, result.Path, result.URI)
		source := strings.TrimSpace(result.Source)
		if source == "" {
			source = "local"
		}
		id := searchEvidenceID(i)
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

func selectedTargetEvidenceForSearchTurn(turn pipeline.Turn) (contract.AgentEvidence, bool) {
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
		ID:    searchProposalID(turn.Request.TurnID, "search-selection"),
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
		ID:    searchProposalID(turn.Request.TurnID, "search-refine-local"),
		Title: "继续本机搜索",
		Payload: map[string]any{
			"control_action": contract.ControlContinueLocalSearch,
			"query":          query,
			"previous_route": safeLocalSearchProposalRoute(route),
		},
	}}
	if turn.Request.AllowNetwork {
		proposals = append(proposals, contract.AgentProposal{
			Type:  "research.supplement",
			ID:    searchProposalID(turn.Request.TurnID, "research-supplement"),
			Title: "联网补充",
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
			if value := strings.TrimSpace(searchStringMapValue(route.Params, key)); value != "" {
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
		return "本机没有找到足够证据。当前可覆盖的本机结果受文件权限、全磁盘访问授权和 Spotlight 系统索引状态限制；可以换一个关键词继续本机搜索，或明确选择联网补充。"
	}
	return "本机没有找到足够证据。当前可覆盖的本机结果受文件权限、全磁盘访问授权和 Spotlight 系统索引状态限制；可以换一个关键词继续本机搜索。"
}

func searchEvidenceID(index int) string {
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
		searchLocalAbsolutePathPattern.MatchString(value)
}

func searchProposalID(turnID, suffix string) string {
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
