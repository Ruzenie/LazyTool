package api

import "strings"

type AgentPipelineIntent string

const (
	AgentIntentQA       AgentPipelineIntent = "qa"
	AgentIntentSearch   AgentPipelineIntent = "search"
	AgentIntentResearch AgentPipelineIntent = "research"
	AgentIntentAction   AgentPipelineIntent = "action"
)

// AgentRoute is the routed intent for an incoming agent message. Routing is
// performed by the LLM (see classifyAgentIntent); the keyword-based router that
// used to live here was removed in favour of meaning-based classification.
type AgentRoute struct {
	Intent AgentPipelineIntent `json:"intent"`
	Query  string              `json:"query,omitempty"`
}

func (r AgentRoute) SearchQuery() string {
	return strings.TrimSpace(r.Query)
}
