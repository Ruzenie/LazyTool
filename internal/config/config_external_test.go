package config_test

import (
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
	if loaded.Agent.SmartResearchEscalation {
		t.Fatal("programmatic smart research escalation false should persist")
	}
}
