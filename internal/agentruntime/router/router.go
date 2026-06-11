package router

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

const lowConfidenceThreshold = 0.45

type Classifier interface {
	Classify(context.Context, contract.AgentTurnRequest, HeuristicHint) (contract.AgentRoute, bool)
}

type Router struct {
	classifier Classifier
}

func New(classifier Classifier) Router {
	return Router{classifier: classifier}
}

func (r Router) Route(ctx context.Context, req contract.AgentTurnRequest) contract.AgentRoute {
	req.Message = strings.TrimSpace(req.Message)
	if req.ControlAction != "" {
		if route, ok := routeForControl(req); ok {
			return route
		}
	}
	if req.ForceKind != "" {
		normalizedKind := normalizeRouteKind(req.ForceKind)
		if normalizedKind == "" {
			return contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: req.Message, Reason: "invalid forced kind", Confidence: 0.2}
		}
		req.ForceKind = normalizedKind
		return routeForForcedKind(req)
	}
	if route, ok := routeForControl(req); ok {
		return route
	}
	hint := PreClassify(req)
	if hint.Strong {
		return routeFromHint(req, hint)
	}
	if r.classifier != nil {
		if route, ok := r.classifier.Classify(ctx, req, hint); ok {
			return normalizeRoute(req, route, hint)
		}
	}
	if hint.Kind != "" {
		return routeFromHint(req, hint)
	}
	return contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: req.Message, Reason: "fallback to qa", Confidence: 0.5}
}

func routeForForcedKind(req contract.AgentTurnRequest) contract.AgentRoute {
	query := strings.TrimSpace(req.Message)
	switch req.ForceKind {
	case contract.IntentKindResearch:
		return contract.AgentRoute{Kind: contract.IntentKindResearch, Name: contract.IntentNameWebResearch, Query: query, Scope: contract.ScopeNetwork, AllowNetwork: true, Confidence: 1, Reason: "forced by user"}
	case contract.IntentKindSearch:
		return contract.AgentRoute{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Query: query, Scope: contract.ScopeLocal, Confidence: 1, Reason: "forced by user"}
	case contract.IntentKindAction:
		return contract.AgentRoute{Kind: contract.IntentKindAction, Name: contract.IntentNameOpenApp, Query: query, Confidence: 1, Reason: "forced by user"}
	case contract.IntentKindDiscussion:
		return contract.AgentRoute{Kind: contract.IntentKindDiscussion, Name: contract.IntentNameStartDiscussionProposal, Query: query, Confidence: 1, Reason: "forced by user"}
	case contract.IntentKindMedia:
		return contract.AgentRoute{Kind: contract.IntentKindMedia, Name: contract.IntentNameGenerateImage, Query: query, Confidence: 1, Reason: "forced by user"}
	case contract.IntentKindSkill:
		return routeForForcedSkill(req, query)
	case contract.IntentKindWorkflow:
		return contract.AgentRoute{Kind: contract.IntentKindWorkflow, Name: contract.IntentNameCreateWorkflowDraft, Query: query, Confidence: 1, Reason: "forced by user"}
	default:
		return contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: query, Confidence: 1, Reason: "forced by user"}
	}
}

// routeForForcedSkill builds a skill route from an explicit ForceKind="skill"
// request. The target skill id is taken from the request context params under
// "skill_id" and carried on the route params so the SkillHandler can resolve it.
// Skills honour their own scope/network declarations, supplied via ForceScope
// and AllowNetwork, rather than being clamped like search/research.
func routeForForcedSkill(req contract.AgentTurnRequest, query string) contract.AgentRoute {
	skillID := ""
	if req.Context != nil && req.Context.Params != nil {
		if raw, ok := req.Context.Params["skill_id"]; ok {
			if s, ok := raw.(string); ok {
				skillID = strings.TrimSpace(s)
			}
		}
	}
	route := contract.AgentRoute{
		Kind:         contract.IntentKindSkill,
		Name:         contract.IntentNameRunSkill,
		Query:        query,
		Scope:        normalizeScope(req.ForceScope),
		AllowNetwork: req.AllowNetwork,
		Confidence:   1,
		Reason:       "forced by user",
	}
	if skillID != "" {
		route.Params = map[string]any{"skill_id": skillID}
	}
	return route
}

func routeForControl(req contract.AgentTurnRequest) (contract.AgentRoute, bool) {
	query := strings.TrimSpace(req.Message)
	scope := normalizeScope(req.ForceScope)
	switch {
	case req.ControlAction == contract.ControlRetryPipeline:
		return routeForRetryPipeline(req), true
	case req.ControlAction == contract.ControlSelectSearchTarget:
		return routeForSelectSearchTarget(req), true
	case req.ControlAction == contract.ControlSupplementWithResearch || scope == contract.ScopeNetwork:
		return contract.AgentRoute{Kind: contract.IntentKindResearch, Name: contract.IntentNameWebResearch, Query: query, Scope: contract.ScopeNetwork, AllowNetwork: true, Confidence: 1, Reason: "controlled research route"}, true
	case req.ControlAction == contract.ControlContinueLocalSearch || scope == contract.ScopeLocal:
		return routeForContinueLocalSearch(req), true
	case req.ControlAction == contract.ControlStartDiscussion:
		return contract.AgentRoute{Kind: contract.IntentKindDiscussion, Name: contract.IntentNameStartDiscussionProposal, Query: query, Confidence: 1, Reason: "controlled discussion route"}, true
	case req.ControlAction == contract.ControlCreateWorkflowDraft:
		return contract.AgentRoute{Kind: contract.IntentKindWorkflow, Name: contract.IntentNameCreateWorkflowDraft, Query: query, Confidence: 1, Reason: "controlled workflow route"}, true
	default:
		return contract.AgentRoute{}, false
	}
}

func routeForRetryPipeline(req contract.AgentTurnRequest) contract.AgentRoute {
	if req.Context == nil || req.Context.PreviousRoute == nil {
		return contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: strings.TrimSpace(req.Message), Reason: "missing previous route", Confidence: 0.2}
	}
	return normalizeControlledRoute(req, *req.Context.PreviousRoute, "retry pipeline")
}

func routeForSelectSearchTarget(req contract.AgentTurnRequest) contract.AgentRoute {
	route := contract.AgentRoute{
		Kind:       contract.IntentKindSearch,
		Name:       contract.IntentNameLocalMachineSearch,
		Query:      strings.TrimSpace(req.Message),
		Scope:      contract.ScopeLocal,
		Confidence: 1,
	}
	if req.Context != nil && req.Context.PreviousRoute != nil && normalizeRouteKind(req.Context.PreviousRoute.Kind) == contract.IntentKindSearch {
		route = *req.Context.PreviousRoute
	}
	return normalizeControlledRoute(req, route, "select search target")
}

func routeForContinueLocalSearch(req contract.AgentTurnRequest) contract.AgentRoute {
	route := contract.AgentRoute{
		Kind:       contract.IntentKindSearch,
		Name:       contract.IntentNameLocalMachineSearch,
		Query:      strings.TrimSpace(req.Message),
		Scope:      contract.ScopeLocal,
		Confidence: 1,
		Reason:     "controlled local search route",
	}
	if req.Context != nil && req.Context.PreviousRoute != nil && normalizeRouteKind(req.Context.PreviousRoute.Kind) == contract.IntentKindSearch {
		return normalizeControlledRoute(req, *req.Context.PreviousRoute, "continue local search")
	}
	return route
}

func normalizeControlledRoute(req contract.AgentTurnRequest, route contract.AgentRoute, reason string) contract.AgentRoute {
	route.Query = strings.TrimSpace(route.Query)
	if route.Query == "" {
		route.Query = strings.TrimSpace(req.Message)
	}
	if normalizedKind := normalizeRouteKind(route.Kind); normalizedKind == "" {
		route.Kind = contract.IntentKindQA
		route.Name = contract.IntentNameGeneralQA
	} else {
		route.Kind = normalizedKind
		route.Name = normalizeRouteName(route.Name)
		if route.Name == "" || !contract.KnownIntentName(route.Name) || !nameCompatibleWithKind(route.Kind, route.Name) {
			route.Name = defaultName(route.Kind)
		}
	}
	route.Reason = reason
	route.Scope = normalizeScope(route.Scope)
	sanitizeNetworkFields(&route)
	return route
}

func routeFromHint(req contract.AgentTurnRequest, hint HeuristicHint) contract.AgentRoute {
	query := strings.TrimSpace(req.Message)
	return contract.AgentRoute{Kind: hint.Kind, Name: hint.Name, Query: query, Reason: hint.Reason, Scope: hint.Scope, Tags: hint.Tags, AllowNetwork: hint.AllowNetwork, Confidence: 0.9}
}

func normalizeRoute(req contract.AgentTurnRequest, route contract.AgentRoute, hint HeuristicHint) contract.AgentRoute {
	route.Query = strings.TrimSpace(route.Query)
	if route.Query == "" {
		route.Query = strings.TrimSpace(req.Message)
	}
	if route.Kind == "" {
		route.Kind = contract.IntentKindQA
	} else if normalizedKind := normalizeRouteKind(route.Kind); normalizedKind == "" {
		return contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: route.Query, Reason: "invalid classifier kind", Confidence: route.Confidence}
	} else {
		route.Kind = normalizedKind
	}
	route.Name = normalizeRouteName(route.Name)
	if isLocalSearchHint(hint) && (route.Kind != contract.IntentKindSearch || normalizeScope(route.Scope) == contract.ScopeNetwork || route.AllowNetwork) {
		return routeFromHint(req, hint)
	}
	if route.Name == "" || !contract.KnownIntentName(route.Name) {
		route.Name = defaultName(route.Kind)
	}
	if !nameCompatibleWithKind(route.Kind, route.Name) {
		route.Name = defaultName(route.Kind)
	}
	if route.Kind != contract.IntentKindQA && route.Confidence < lowConfidenceThreshold {
		return contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: route.Query, Reason: "low confidence non-qa route", Confidence: route.Confidence}
	}
	if hint.Scope != "" && route.Scope == "" {
		route.Scope = hint.Scope
	}
	if hint.AllowNetwork {
		route.AllowNetwork = true
	}
	route.Scope = normalizeScope(route.Scope)
	sanitizeNetworkFields(&route)
	return route
}

func isLocalSearchHint(hint HeuristicHint) bool {
	return hint.Kind == contract.IntentKindSearch && hint.Scope == contract.ScopeLocal && hint.Name != ""
}

func normalizeRouteKind(kind contract.IntentKind) contract.IntentKind {
	return contract.NormalizeKind(strings.ToLower(strings.TrimSpace(string(kind))))
}

func normalizeRouteName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func normalizeScope(scope string) string {
	switch normalized := strings.ToLower(strings.TrimSpace(scope)); normalized {
	case contract.ScopeLocal, contract.ScopeNetwork, contract.ScopeAuto:
		return normalized
	default:
		return ""
	}
}

func sanitizeNetworkFields(route *contract.AgentRoute) {
	switch route.Kind {
	case contract.IntentKindSearch:
		route.Scope = contract.ScopeLocal
		route.AllowNetwork = false
		route.Params = sanitizeSearchRouteParams(route.Params)
	case contract.IntentKindResearch:
		route.Scope = contract.ScopeNetwork
		route.AllowNetwork = true
	case contract.IntentKindSkill:
		// Skills carry their own scope/network declaration; do not clamp.
		route.Scope = normalizeScope(route.Scope)
	case contract.IntentKindWorkflow:
		route.Scope = ""
		route.AllowNetwork = false
	default:
		if route.Scope == contract.ScopeNetwork {
			route.Scope = ""
		}
		route.AllowNetwork = false
	}
}

func sanitizeSearchRouteParams(params map[string]any) map[string]any {
	if params == nil {
		return nil
	}
	out := make(map[string]any, len(params))
	for key, value := range params {
		if key == "path_prefix" {
			text, ok := value.(string)
			if ok {
				trimmed := strings.TrimSpace(text)
				if strings.HasPrefix(strings.ToLower(trimmed), "file://") || filepath.IsAbs(trimmed) {
					continue
				}
			}
		}
		out[key] = value
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func defaultName(kind contract.IntentKind) string {
	switch kind {
	case contract.IntentKindSearch:
		return contract.IntentNameLocalMachineSearch
	case contract.IntentKindResearch:
		return contract.IntentNameWebResearch
	case contract.IntentKindAction:
		return contract.IntentNameOpenApp
	case contract.IntentKindDiscussion:
		return contract.IntentNameStartDiscussionProposal
	case contract.IntentKindMedia:
		return contract.IntentNameGenerateImage
	case contract.IntentKindSkill:
		return contract.IntentNameRunSkill
	case contract.IntentKindWorkflow:
		return contract.IntentNameCreateWorkflowDraft
	default:
		return contract.IntentNameGeneralQA
	}
}

func nameCompatibleWithKind(kind contract.IntentKind, name string) bool {
	switch name {
	case contract.IntentNameGeneralQA:
		return kind == contract.IntentKindQA
	case contract.IntentNameLocalMachineSearch, contract.IntentNameTaskHistorySearch, contract.IntentNameDiscussionHistorySearch:
		return kind == contract.IntentKindSearch
	case contract.IntentNameWebResearch:
		return kind == contract.IntentKindResearch
	case contract.IntentNameOpenApp, contract.IntentNameOpenURL, contract.IntentNameKillProcess, contract.IntentNameRunWorkflow:
		return kind == contract.IntentKindAction
	case contract.IntentNameStartDiscussionProposal:
		return kind == contract.IntentKindDiscussion
	case contract.IntentNameGenerateImage:
		return kind == contract.IntentKindMedia
	case contract.IntentNameRunSkill:
		return kind == contract.IntentKindSkill
	case contract.IntentNameCreateWorkflowDraft:
		return kind == contract.IntentKindWorkflow
	default:
		return false
	}
}
