package discussion

import (
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agent"
)

func TestDiscussionPresetsReferenceExistingAgents(t *testing.T) {
	agents := agent.SystemAgents()
	agentIDs := map[string]bool{}
	for _, a := range agents {
		agentIDs[a.ID] = true
	}

	presets := DiscussionPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 discussion presets, got %d", len(presets))
	}

	seen := map[string]bool{}
	for _, preset := range presets {
		if preset.ID == "" {
			t.Fatal("preset id is empty")
		}
		if seen[preset.ID] {
			t.Fatalf("duplicate preset id %q", preset.ID)
		}
		seen[preset.ID] = true
		if preset.Name == "" {
			t.Fatalf("preset %q has empty name", preset.ID)
		}
		if preset.Purpose == "" {
			t.Fatalf("preset %q has empty purpose", preset.ID)
		}
		if len(preset.AgentIDs) == 0 {
			t.Fatalf("preset %q has no agent ids", preset.ID)
		}
		if preset.RecommendedRounds < 2 {
			t.Fatalf("preset %q recommended rounds below 2: %d", preset.ID, preset.RecommendedRounds)
		}
		for _, agentID := range preset.AgentIDs {
			if !agentIDs[agentID] {
				t.Fatalf("preset %q references unknown agent %q", preset.ID, agentID)
			}
		}
	}
}

func TestDiscussionPresetsReturnsDeepCopy(t *testing.T) {
	presets := DiscussionPresets()
	presets[0].Stages[0] = "mutated"
	presets[0].AgentIDs[0] = "mutated"
	presets[0].ArtifactTypes[0] = "mutated"

	fresh := DiscussionPresets()
	if fresh[0].Stages[0] == "mutated" {
		t.Fatal("stages slice was not deep copied")
	}
	if fresh[0].AgentIDs[0] == "mutated" {
		t.Fatal("agent_ids slice was not deep copied")
	}
	if fresh[0].ArtifactTypes[0] == "mutated" {
		t.Fatal("artifact_types slice was not deep copied")
	}
}

func TestParticipantsFromAgentsUsesDefaultsAndPromptContracts(t *testing.T) {
	participants, err := ParticipantsFromAgents([]string{"requirements_analyst", "architecture_engineer"}, ParticipantDefaults{
		Provider: "openai",
		Model:    "gpt-4o",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(participants) != 2 {
		t.Fatalf("expected 2 participants, got %d", len(participants))
	}
	first := participants[0]
	if first.Name != "需求分析师" {
		t.Fatalf("unexpected participant name: %q", first.Name)
	}
	if first.Role == "" {
		t.Fatal("participant role is empty")
	}
	if first.Provider != "openai" {
		t.Fatalf("expected provider openai, got %q", first.Provider)
	}
	if first.Model != "gpt-4o" {
		t.Fatalf("expected model gpt-4o, got %q", first.Model)
	}
	if !containsSubstring(first.System, "输出契约") {
		t.Fatalf("system prompt missing output contract: %q", first.System)
	}
	if !containsSubstring(first.System, "发言规则") {
		t.Fatalf("system prompt missing style rules: %q", first.System)
	}
}

func TestParticipantsFromAgentsRejectsUnknownAgent(t *testing.T) {
	_, err := ParticipantsFromAgents([]string{"missing_agent"}, ParticipantDefaults{Provider: "openai", Model: "gpt-4o"})
	if err == nil {
		t.Fatal("expected unknown agent error")
	}
	if !containsSubstring(err.Error(), "unknown system agent") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFindDiscussionPreset(t *testing.T) {
	preset, ok := FindDiscussionPreset("technical_architecture")
	if !ok {
		t.Fatal("expected technical_architecture preset")
	}
	if preset.Name != "技术架构方案" {
		t.Fatalf("unexpected preset name: %q", preset.Name)
	}
	_, ok = FindDiscussionPreset("missing")
	if ok {
		t.Fatal("expected missing preset to return false")
	}
}

func containsSubstring(value, target string) bool {
	return strings.Contains(value, target)
}
