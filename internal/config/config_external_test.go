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
