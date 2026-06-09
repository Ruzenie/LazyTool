package api

import (
	"context"
	"sort"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

type AgentPipelineIntent string

const (
	AgentIntentQA         AgentPipelineIntent = "qa"
	AgentIntentSearch     AgentPipelineIntent = "search"
	AgentIntentResearch   AgentPipelineIntent = "research"
	AgentIntentAction     AgentPipelineIntent = "action"
	AgentIntentDiscussion AgentPipelineIntent = "discussion"
	AgentIntentWorkflow   AgentPipelineIntent = "workflow"
	AgentIntentMedia      AgentPipelineIntent = "media"
)

// AgentRoute is the routed intent for an incoming agent message. Routing is
// performed by the shared router and dispatched through the pipeline registry
// below. Only structural control signals bypass the LLM classifier.
//
// The decision is intentionally thicker than just intent+query: Scope and
// AllowNetwork let the downstream search/research pipelines stop re-guessing the
// same constraints, and Confidence lets callers decide how much to trust a route.
type AgentRoute struct {
	Intent       AgentPipelineIntent `json:"intent"`
	Query        string              `json:"query,omitempty"`
	Scope        string              `json:"scope,omitempty"`         // local | project | global (search/research)
	AllowNetwork bool                `json:"allow_network,omitempty"` // explicit network permission for research
	Confidence   float64             `json:"confidence,omitempty"`    // 0..1, router self-reported
	Source       string              `json:"source,omitempty"`        // router | llm | fallback
}

func (r AgentRoute) SearchQuery() string {
	return strings.TrimSpace(r.Query)
}

// AgentScope constants for the thickened decision. local = LazyTool's own data /
// this machine; project = the current project working directory; global = no
// scope restriction. Empty means "let the pipeline decide".
const (
	AgentScopeLocal   = "local"
	AgentScopeProject = "project"
	AgentScopeGlobal  = "global"
)

func normalizeAgentScope(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case AgentScopeLocal:
		return AgentScopeLocal
	case AgentScopeProject:
		return AgentScopeProject
	case AgentScopeGlobal:
		return AgentScopeGlobal
	default:
		return ""
	}
}

// agentPipeline describes one routable pipeline. New pipelines register
// themselves in an init() via registerAgentPipeline, so adding a pipeline means
// adding one file — no edits to the dispatch switch and no edits to the router
// prompt (which is generated from these descriptions). This mirrors the
// self-registration pattern used by the tools framework (registerBuiltin).
type agentPipeline struct {
	// Intent is the routed intent constant this pipeline handles.
	Intent AgentPipelineIntent
	// RouterHint is the one-line description shown to the routing LLM so a newly
	// registered pipeline becomes routable automatically.
	RouterHint string
	// Examples are optional few-shot anchors (input -> reason) for the prompt.
	Examples []agentRouteExample
	// Order controls prompt/listing ordering (lower first). Ties break by intent.
	Order int
	// Handle runs the pipeline. It is given the already-classified route, the
	// original request, and the optional search-step streaming callback (only
	// meaningful for the search pipeline; nil otherwise).
	Handle func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, onSearchStep func(step agentapi.SearchStep)) agentapi.ChatResponse
}

type agentRouteExample struct {
	Input  string
	Intent AgentPipelineIntent
	Query  string
	Reason string
}

var agentPipelineRegistry = map[AgentPipelineIntent]agentPipeline{}

// registerAgentPipeline is called from each pipeline_<name>.go init().
func registerAgentPipeline(p agentPipeline) {
	if strings.TrimSpace(string(p.Intent)) == "" || p.Handle == nil {
		return
	}
	agentPipelineRegistry[p.Intent] = p
}

// lookupAgentPipeline returns the registered pipeline for an intent.
func lookupAgentPipeline(intent AgentPipelineIntent) (agentPipeline, bool) {
	p, ok := agentPipelineRegistry[intent]
	return p, ok
}

// orderedAgentPipelines returns the registered pipelines in prompt/listing order.
func orderedAgentPipelines() []agentPipeline {
	items := make([]agentPipeline, 0, len(agentPipelineRegistry))
	for _, p := range agentPipelineRegistry {
		items = append(items, p)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Order != items[j].Order {
			return items[i].Order < items[j].Order
		}
		return items[i].Intent < items[j].Intent
	})
	return items
}

// knownAgentIntents reports the set of registered intents (used by the router to
// reject hallucinated intents the LLM might invent).
func knownAgentIntents() map[AgentPipelineIntent]bool {
	out := make(map[AgentPipelineIntent]bool, len(agentPipelineRegistry))
	for intent := range agentPipelineRegistry {
		out[intent] = true
	}
	return out
}
