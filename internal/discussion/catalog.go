package discussion

import (
	"fmt"

	"github.com/ruzenie/lazy-tool/internal/agent"
)

type DiscussionPreset struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Purpose           string   `json:"purpose"`
	Stages            []string `json:"stages"`
	AgentIDs          []string `json:"agent_ids"`
	RecommendedRounds int      `json:"recommended_rounds"`
	ArtifactTypes     []string `json:"artifact_types"`
}

type ParticipantDefaults struct {
	Provider string
	Model    string
}

// ParticipantsFromAgents builds discussion participants from system agent IDs,
// pulling role/prompt data from the agent catalog and applying provider/model
// defaults. The agent package is a zero-dependency leaf; this bridge lives here.
func ParticipantsFromAgents(agentIDs []string, defaults ParticipantDefaults) ([]Participant, error) {
	participants := make([]Participant, 0, len(agentIDs))
	for _, id := range agentIDs {
		systemAgent, ok := agent.FindSystemAgent(id)
		if !ok {
			return nil, fmt.Errorf("unknown system agent: %s", id)
		}
		provider := agent.FirstNonEmpty(systemAgent.DefaultProvider, defaults.Provider)
		model := agent.FirstNonEmpty(systemAgent.DefaultModel, defaults.Model)
		participants = append(participants, Participant{
			ID:       systemAgent.ID,
			Name:     systemAgent.Name,
			Role:     systemAgent.Role,
			Provider: provider,
			Model:    model,
			System:   agent.SystemPrompt(systemAgent),
		})
	}
	return participants, nil
}

func cloneDiscussionPreset(preset DiscussionPreset) DiscussionPreset {
	preset.Stages = append([]string(nil), preset.Stages...)
	preset.AgentIDs = append([]string(nil), preset.AgentIDs...)
	preset.ArtifactTypes = append([]string(nil), preset.ArtifactTypes...)
	return preset
}
