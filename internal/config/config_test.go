// internal/config/config_test.go
package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 9090
  data_dir: "./testdata"
providers:
  claude:
    api_key: "sk-test"
    default_model: "claude-sonnet-4-6"
discussion:
  max_rounds: 3
  max_tokens_per_turn: 300
  consensus_threshold: 0.9
  judge_model: "claude-haiku-4-5-20251001"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.Port != 9090 {
		t.Fatalf("expected port 9090, got %d", cfg.Server.Port)
	}
	if cfg.Providers["claude"].APIKey != "sk-test" {
		t.Fatalf("expected sk-test, got %s", cfg.Providers["claude"].APIKey)
	}
	if cfg.Discussion.MaxRounds != 3 {
		t.Fatalf("expected 3 rounds, got %d", cfg.Discussion.MaxRounds)
	}
	if cfg.Server.DataDir != filepath.Join(dir, "testdata") {
		t.Fatalf("expected data dir relative to config dir, got %q", cfg.Server.DataDir)
	}
}

func TestLoadConfig_EnvExpansion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.Setenv("TEST_API_KEY", "from-env")
	defer os.Unsetenv("TEST_API_KEY")

	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
providers:
  claude:
    api_key: "${TEST_API_KEY}"
    default_model: "claude-sonnet-4-6"
discussion:
  max_rounds: 5
  max_tokens_per_turn: 500
  consensus_threshold: 0.8
  judge_model: "claude-haiku-4-5-20251001"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["claude"].APIKey != "from-env" {
		t.Fatalf("expected from-env, got %s", cfg.Providers["claude"].APIKey)
	}
}

func TestLoadConfigKeepsAbsoluteDataDir(t *testing.T) {
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "app-data")
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "`+dataDir+`"
providers: {}
discussion:
  max_rounds: 5
  max_tokens_per_turn: 500
  consensus_threshold: 0.8
  judge_model: "claude-haiku-4-5-20251001"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server.DataDir != dataDir {
		t.Fatalf("expected absolute data dir unchanged, got %q", cfg.Server.DataDir)
	}
}
