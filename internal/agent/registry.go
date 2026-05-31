package agent

import "sort"

// SystemAgent describes a discussion participant role exposed in the catalog.
type SystemAgent struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Category        string   `json:"category"`
	Role            string   `json:"role"`
	Capabilities    []string `json:"capabilities"`
	DefaultProvider string   `json:"default_provider,omitempty"`
	DefaultModel    string   `json:"default_model,omitempty"`
	SystemPrompt    string   `json:"system_prompt"`
	StyleRules      []string `json:"style_rules"`
	OutputContract  string   `json:"output_contract"`
	AvailableIn     []string `json:"available_in"`
}

// registeredAgent wraps a SystemAgent with a display order. order is kept out of
// the SystemAgent struct so the JSON shape served to clients stays unchanged.
type registeredAgent struct {
	order int
	agent SystemAgent
}

// agentRegistry is populated by each agent file's init() via registerSystemAgent.
// Adding an agent means adding a new agent_<id>.go file — no existing file changes.
var agentRegistry []registeredAgent

// registerSystemAgent adds an agent to the catalog. order controls display
// position; ties break by ID so SystemAgents() output is fully deterministic
// regardless of init() ordering across files.
func registerSystemAgent(order int, agent SystemAgent) {
	agentRegistry = append(agentRegistry, registeredAgent{order: order, agent: agent})
}

func sortedRegisteredAgents() []SystemAgent {
	sorted := make([]registeredAgent, len(agentRegistry))
	copy(sorted, agentRegistry)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].order != sorted[j].order {
			return sorted[i].order < sorted[j].order
		}
		return sorted[i].agent.ID < sorted[j].agent.ID
	})
	out := make([]SystemAgent, len(sorted))
	for i, entry := range sorted {
		out[i] = entry.agent
	}
	return out
}

// SystemAgents returns all registered agents in deterministic display order,
// each a deep copy so callers cannot mutate the catalog.
func SystemAgents() []SystemAgent {
	agents := sortedRegisteredAgents()
	for i := range agents {
		agents[i] = cloneSystemAgent(agents[i])
	}
	return agents
}

// FindSystemAgent looks up a registered agent by ID.
func FindSystemAgent(id string) (SystemAgent, bool) {
	for _, entry := range agentRegistry {
		if entry.agent.ID == id {
			return entry.agent, true
		}
	}
	return SystemAgent{}, false
}
