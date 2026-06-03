package config_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestSaveConfigPersistsProgrammaticSmartResearchEscalationFalse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	cfg := &config.Config{
		Server:    config.ServerConfig{Port: 8080, DataDir: "./data"},
		Providers: map[string]config.Provider{},
		Notify:    map[string]config.NotifyConfig{},
	}
	cfg.Agent.SetSmartResearchEscalation(false)

	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("programmatic smart research escalation false should persist")
	}
}

func TestSaveConfigPersistsJSONDecodedSmartResearchEscalationFalse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	var agent config.AgentConfig
	if err := json.Unmarshal([]byte(`{"smart_research_escalation":false}`), &agent); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{
		Server:    config.ServerConfig{Port: 8080, DataDir: "./data"},
		Providers: map[string]config.Provider{},
		Agent:     agent,
		Notify:    map[string]config.NotifyConfig{},
	}

	if err := config.Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("JSON-decoded smart research escalation false should persist")
	}
}

func TestAgentConfigJSONUsesSnakeCaseKeys(t *testing.T) {
	agent := config.AgentConfig{
		Provider:                 "deepseek",
		Model:                    "deepseek-chat",
		RuntimeVersion:           "v2",
		RuntimeV2Enabled:         true,
		TurnTimeoutSeconds:       60,
		QATimeoutSeconds:         20,
		SearchTimeoutSeconds:     15,
		ResearchTimeoutSeconds:   30,
		ActionTimeoutSeconds:     10,
		DiscussionTimeoutSeconds: 10,
	}
	agent.SetSmartResearchEscalation(false)

	data, err := json.Marshal(agent)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"provider",
		"model",
		"runtime_version",
		"runtime_v2_enabled",
		"smart_research_escalation",
		"turn_timeout_seconds",
		"qa_timeout_seconds",
		"search_timeout_seconds",
		"research_timeout_seconds",
		"action_timeout_seconds",
		"discussion_timeout_seconds",
	} {
		if _, ok := got[key]; !ok {
			t.Fatalf("missing JSON key %q in %s", key, data)
		}
	}
	if _, ok := got["Provider"]; ok {
		t.Fatalf("JSON should not use Provider key: %s", data)
	}
	if _, ok := got["Model"]; ok {
		t.Fatalf("JSON should not use Model key: %s", data)
	}
}
