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

func TestLoadConfigProviderWithoutKindDefaultsToText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
providers:
  claude:
    api_key: "sk-test"
    default_model: "claude-sonnet-4-6"
  blank:
    kind: "  "
    api_key: "sk-test"
    default_model: "example"
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Providers["claude"].Kind; got != "text" {
		t.Fatalf("missing provider kind=%q, want text", got)
	}
	if got := cfg.Providers["blank"].Kind; got != "text" {
		t.Fatalf("blank provider kind=%q, want text", got)
	}
}

func TestLoadConfigMediaDefaultsPreserveProviderKindsAndNormalizeOutputDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
providers:
  openai:
    kind: text
    api_key: "text-key"
    default_model: "gpt-4o"
  image-provider:
    kind: image
    api_key: "image-key"
    default_model: "image-model"
  video-provider:
    kind: video
    api_key: "video-key"
    default_model: "video-model"
media:
  image:
    provider: " image-provider "
    model: " image-model "
  video:
    provider: " video-provider "
    model: " video-model "
`), 0644)

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Providers["image-provider"].Kind; got != "image" {
		t.Fatalf("image provider kind=%q, want image", got)
	}
	if got := cfg.Providers["video-provider"].Kind; got != "video" {
		t.Fatalf("video provider kind=%q, want video", got)
	}
	if cfg.Media.Image.Provider != "image-provider" || cfg.Media.Image.Model != "image-model" {
		t.Fatalf("image media config not trimmed: %#v", cfg.Media.Image)
	}
	if cfg.Media.Video.Provider != "video-provider" || cfg.Media.Video.Model != "video-model" {
		t.Fatalf("video media config not trimmed: %#v", cfg.Media.Video)
	}
	if got, want := cfg.Media.OutputDir, filepath.Join(dir, "data", "generated-media"); got != want {
		t.Fatalf("media output dir=%q, want %q", got, want)
	}
	if got := cfg.Media.TaskTTLHours; got != 168 {
		t.Fatalf("media task ttl hours=%d, want 168", got)
	}
}

func TestSaveConfigDefaultsZeroMediaConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	cfg := &Config{
		Server:    ServerConfig{Port: 8080, DataDir: "./data"},
		Providers: map[string]Provider{},
		Notify:    map[string]NotifyConfig{},
	}

	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := loaded.Media.OutputDir, filepath.Join(dir, "data", "generated-media"); got != want {
		t.Fatalf("media output dir=%q, want %q", got, want)
	}
	if got := loaded.Media.TaskTTLHours; got != 168 {
		t.Fatalf("media task ttl hours=%d, want 168", got)
	}
}

func TestLoadConfigSearchDefaultsOff(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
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
	if cfg.Search.DeepSearchEnabled {
		t.Fatal("deep search must be disabled by default")
	}
	if cfg.Search.RerankEnabled || cfg.Search.QueryExpansionEnabled {
		t.Fatalf("AI search features should be disabled by default: %#v", cfg.Search)
	}
}

func TestLoadConfigAgentRuntimeDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: ./data
providers: {}
agent:
  provider: ""
  model: ""
notify: {}
`), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.RuntimeVersion != "v1" {
		t.Fatalf("runtime version = %q, want v1", cfg.Agent.RuntimeVersion)
	}
	if !cfg.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("smart research escalation should default true")
	}
	if cfg.Agent.TurnTimeoutSeconds != 60 ||
		cfg.Agent.QATimeoutSeconds != 20 ||
		cfg.Agent.SearchTimeoutSeconds != 15 ||
		cfg.Agent.ResearchTimeoutSeconds != 30 ||
		cfg.Agent.ActionTimeoutSeconds != 10 ||
		cfg.Agent.DiscussionTimeoutSeconds != 10 {
		t.Fatalf("runtime timeouts should default to expected values: %#v", cfg.Agent)
	}
}

func TestLoadConfigNormalizesAgentRuntime(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: ./data
providers: {}
agent:
  provider: ""
  model: ""
  runtime_version: " v2 "
  runtime_v2_enabled: true
  turn_timeout_seconds: -1
  search_timeout_seconds: 0
  research_timeout_seconds: 0
notify: {}
`), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.RuntimeVersion != "v2" {
		t.Fatalf("runtime version = %q, want v2", cfg.Agent.RuntimeVersion)
	}
	if !cfg.Agent.RuntimeV2Enabled {
		t.Fatal("runtime_v2_enabled should remain true")
	}
	if !cfg.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("smart research escalation should default true")
	}
	if cfg.Agent.TurnTimeoutSeconds != 60 ||
		cfg.Agent.QATimeoutSeconds != 20 ||
		cfg.Agent.SearchTimeoutSeconds != 15 ||
		cfg.Agent.ResearchTimeoutSeconds != 30 ||
		cfg.Agent.ActionTimeoutSeconds != 10 ||
		cfg.Agent.DiscussionTimeoutSeconds != 10 {
		t.Fatalf("timeouts should be normalized to defaults: %#v", cfg.Agent)
	}
}

func TestLoadConfigPreservesExplicitSmartResearchEscalationFalse(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	if err := os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: ./data
providers: {}
agent:
  provider: ""
  model: ""
  smart_research_escalation: false
notify: {}
`), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("explicit smart_research_escalation false should remain false")
	}

	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("explicit smart_research_escalation false should survive save/load")
	}
}

func TestSaveConfigDefaultsSmartResearchEscalationForZeroAgent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	cfg := &Config{
		Server:    ServerConfig{Port: 8080, DataDir: "./data"},
		Providers: map[string]Provider{},
		Notify:    map[string]NotifyConfig{},
	}

	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("programmatic zero agent should save with smart research escalation default true")
	}
}

func TestSaveConfigKeepsQueryUnderstandingForStandardSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	cfg := &Config{
		Server: ServerConfig{Port: 8080, DataDir: "./data"},
		Search: SearchConfig{
			DeepSearchEnabled:     false,
			EmbeddingProvider:     " openai ",
			EmbeddingModel:        " text-embedding-3-large ",
			RerankEnabled:         true,
			QueryExpansionEnabled: true,
		},
		Providers: map[string]Provider{},
		Notify:    map[string]NotifyConfig{},
	}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Search.RerankEnabled {
		t.Fatalf("disabled deep search should clear rerank: %#v", loaded.Search)
	}
	if !loaded.Search.QueryExpansionEnabled {
		t.Fatalf("AI query understanding should remain available for standard search: %#v", loaded.Search)
	}
	if loaded.Search.EmbeddingProvider != "openai" || loaded.Search.EmbeddingModel != "text-embedding-3-large" {
		t.Fatalf("embedding config should be trimmed and preserved: %#v", loaded.Search)
	}
}

func TestLoadConfigNormalizesResearchSourcePolicy(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
providers: {}
research:
  source_policy:
    allow_domains: [" Docs.Example.com ", "docs.example.com", "WWW.GitHub.com"]
    deny_domains: [" Spam.Example.com ", "www.bad.example.com"]
    block_ugc: true
    source_weights:
      " Docs ": 0.31
      "": 0.9
      "Community": -0.25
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
	policy := cfg.Research.SourcePolicy
	if got, want := policy.AllowDomains, []string{"docs.example.com", "github.com"}; !equalStringSlices(got, want) {
		t.Fatalf("allow domains=%#v want %#v", got, want)
	}
	if got, want := policy.DenyDomains, []string{"spam.example.com", "bad.example.com"}; !equalStringSlices(got, want) {
		t.Fatalf("deny domains=%#v want %#v", got, want)
	}
	if !policy.BlockUGC {
		t.Fatalf("block_ugc should load true: %#v", policy)
	}
	if len(policy.SourceWeights) != 2 || policy.SourceWeights["docs"] != 0.31 || policy.SourceWeights["community"] != -0.25 {
		t.Fatalf("source weights not normalized: %#v", policy.SourceWeights)
	}
}

func TestLoadConfigNormalizesResearchWebSearch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.Setenv("TEST_SEARXNG_URL", " https://searx.example/search ")
	defer os.Unsetenv("TEST_SEARXNG_URL")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
providers: {}
research:
  web_search:
    providers: [" DDG ", "stack-overflow", "hn", "semantic", "open-alex", "cross-ref", "europepmc", "git-lab", "nodejs", "crates-io", "maven-central", "google", "google-cse", "Wikipedia"]
    proxy_url: " http://127.0.0.1:7890 "
    searxng_endpoints: ["", "${TEST_SEARXNG_URL}", "https://searx.example/search"]
    brave_api_key: " brave "
    serpapi_key: " serp "
    google_api_key: " google "
    google_cx: " cx "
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
	web := cfg.Research.WebSearch
	if got, want := web.Providers, []string{"duckduckgo", "stackexchange", "hackernews", "semantic_scholar", "openalex", "crossref", "pubmed", "gitlab", "npm", "crates", "maven", "google_cse", "wikipedia"}; !equalStringSlices(got, want) {
		t.Fatalf("providers=%#v want %#v", got, want)
	}
	if got, want := web.SearxNGEndpoints, []string{"https://searx.example/search"}; !equalStringSlices(got, want) {
		t.Fatalf("searxng endpoints=%#v want %#v", got, want)
	}
	if web.ProxyURL != "http://127.0.0.1:7890" || web.BraveAPIKey != "brave" || web.SerpAPIKey != "serp" || web.GoogleAPIKey != "google" || web.GoogleCX != "cx" {
		t.Fatalf("web search config not trimmed: %#v", web)
	}
}

func TestLoadConfigDefaultsResearchWebSearchProviders(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.yaml")
	os.WriteFile(path, []byte(`
server:
  port: 8080
  data_dir: "./data"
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
	want := []string{"bing", "duckduckgo", "wikipedia", "stackexchange", "hackernews", "semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "arxiv", "searxng", "brave", "serpapi", "google_cse"}
	if got := cfg.Research.WebSearch.Providers; !equalStringSlices(got, want) {
		t.Fatalf("default providers=%#v want %#v", got, want)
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

func equalStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
