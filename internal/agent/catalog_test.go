package agent

import "testing"

func TestSystemAgentsCatalogIsValid(t *testing.T) {
	agents := SystemAgents()
	if len(agents) != 16 {
		t.Fatalf("expected 16 system agents, got %d", len(agents))
	}

	seen := map[string]bool{}
	for _, a := range agents {
		if a.ID == "" {
			t.Fatal("agent id is empty")
		}
		if seen[a.ID] {
			t.Fatalf("duplicate agent id %q", a.ID)
		}
		seen[a.ID] = true
		if a.Name == "" {
			t.Fatalf("agent %q has empty name", a.ID)
		}
		if a.Category == "" {
			t.Fatalf("agent %q has empty category", a.ID)
		}
		if a.Role == "" {
			t.Fatalf("agent %q has empty role", a.ID)
		}
		if a.SystemPrompt == "" {
			t.Fatalf("agent %q has empty system prompt", a.ID)
		}
		if len(a.StyleRules) == 0 {
			t.Fatalf("agent %q has no style rules", a.ID)
		}
		if a.OutputContract == "" {
			t.Fatalf("agent %q has empty output contract", a.ID)
		}
		if !containsString(a.AvailableIn, "discussion") {
			t.Fatalf("agent %q is not available in discussion", a.ID)
		}
	}
}

func TestSystemAgentsReturnsDeepCopy(t *testing.T) {
	agents := SystemAgents()
	agents[0].Capabilities[0] = "mutated"
	agents[0].StyleRules[0] = "mutated"
	agents[0].AvailableIn[0] = "mutated"

	fresh := SystemAgents()
	if fresh[0].Capabilities[0] == "mutated" {
		t.Fatal("capabilities slice was not deep copied")
	}
	if fresh[0].StyleRules[0] == "mutated" {
		t.Fatal("style rules slice was not deep copied")
	}
	if fresh[0].AvailableIn[0] == "mutated" {
		t.Fatal("available_in slice was not deep copied")
	}
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
