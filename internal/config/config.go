// internal/config/config.go
package config

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server     ServerConfig            `yaml:"server"`
	Providers  map[string]Provider     `yaml:"providers"`
	Agent      AgentConfig             `yaml:"agent"`
	Discussion DiscussionConfig        `yaml:"discussion"`
	Search     SearchConfig            `yaml:"search"`
	Research   ResearchConfig          `yaml:"research"`
	Media      MediaConfig             `yaml:"media"`
	Notify     map[string]NotifyConfig `yaml:"notify"`
}

type ServerConfig struct {
	Port    int    `yaml:"port"`
	DataDir string `yaml:"data_dir"`
}

type Provider struct {
	Kind         string   `yaml:"kind"`
	APIKey       string   `yaml:"api_key"`
	BaseURL      string   `yaml:"base_url"`
	DefaultModel string   `yaml:"default_model"`
	Protocol     string   `yaml:"protocol"`
	Models       []string `yaml:"models"`
	Multimodal   bool     `yaml:"multimodal"`
	VisionModels []string `yaml:"vision_models"`
}

type MediaConfig struct {
	Image        MediaProviderConfig `yaml:"image" json:"image"`
	Video        MediaProviderConfig `yaml:"video" json:"video"`
	OutputDir    string              `yaml:"output_dir" json:"output_dir"`
	TaskTTLHours int                 `yaml:"task_ttl_hours" json:"task_ttl_hours"`
}

type MediaProviderConfig struct {
	Provider string `yaml:"provider" json:"provider"`
	Model    string `yaml:"model" json:"model"`
}

type AgentConfig struct {
	Provider                 string `yaml:"provider" json:"provider"`
	Model                    string `yaml:"model" json:"model"`
	SmartResearchEscalation  *bool  `yaml:"smart_research_escalation" json:"smart_research_escalation"`
	TurnTimeoutSeconds       int    `yaml:"turn_timeout_seconds" json:"turn_timeout_seconds"`
	QATimeoutSeconds         int    `yaml:"qa_timeout_seconds" json:"qa_timeout_seconds"`
	SearchTimeoutSeconds     int    `yaml:"search_timeout_seconds" json:"search_timeout_seconds"`
	ResearchTimeoutSeconds   int    `yaml:"research_timeout_seconds" json:"research_timeout_seconds"`
	ActionTimeoutSeconds     int    `yaml:"action_timeout_seconds" json:"action_timeout_seconds"`
	DiscussionTimeoutSeconds int    `yaml:"discussion_timeout_seconds" json:"discussion_timeout_seconds"`
}

func (agent AgentConfig) SmartResearchEscalationEnabled() bool {
	return agent.SmartResearchEscalation == nil || *agent.SmartResearchEscalation
}

func (agent *AgentConfig) SetSmartResearchEscalation(enabled bool) {
	agent.SmartResearchEscalation = &enabled
}

type DiscussionConfig struct {
	MaxRounds        int     `yaml:"max_rounds"`
	MaxTokensPerTurn int     `yaml:"max_tokens_per_turn"`
	ConsensusThresh  float64 `yaml:"consensus_threshold"`
	JudgeModel       string  `yaml:"judge_model"`
}

type SearchConfig struct {
	DeepSearchEnabled     bool   `yaml:"deep_search_enabled" json:"deep_search_enabled"`
	EmbeddingProvider     string `yaml:"embedding_provider" json:"embedding_provider"`
	EmbeddingModel        string `yaml:"embedding_model" json:"embedding_model"`
	RerankEnabled         bool   `yaml:"rerank_enabled" json:"rerank_enabled"`
	QueryExpansionEnabled bool   `yaml:"query_expansion_enabled" json:"query_expansion_enabled"`
}

type ResearchConfig struct {
	SourcePolicy ResearchSourcePolicyConfig `yaml:"source_policy" json:"source_policy"`
	WebSearch    ResearchWebSearchConfig    `yaml:"web_search" json:"web_search"`
	Budget       ResearchBudgetConfig       `yaml:"budget" json:"budget"`
	DeepBudget   ResearchBudgetConfig       `yaml:"deep_budget" json:"deep_budget"`
}

type ResearchWebSearchConfig struct {
	Providers        []string `yaml:"providers" json:"providers"`
	ProxyURL         string   `yaml:"proxy_url" json:"proxy_url"`
	SearxNGEndpoints []string `yaml:"searxng_endpoints" json:"searxng_endpoints"`
	BraveAPIKey      string   `yaml:"brave_api_key" json:"brave_api_key"`
	SerpAPIKey       string   `yaml:"serpapi_key" json:"serpapi_key"`
	GoogleAPIKey     string   `yaml:"google_api_key" json:"google_api_key"`
	GoogleCX         string   `yaml:"google_cx" json:"google_cx"`
}

type ResearchSourcePolicyConfig struct {
	AllowDomains  []string           `yaml:"allow_domains" json:"allow_domains"`
	DenyDomains   []string           `yaml:"deny_domains" json:"deny_domains"`
	BlockUGC      bool               `yaml:"block_ugc" json:"block_ugc"`
	SourceWeights map[string]float64 `yaml:"source_weights" json:"source_weights"`
}

type ResearchBudgetConfig struct {
	MaxQueries       int `yaml:"max_queries" json:"max_queries"`
	MaxSearchResults int `yaml:"max_search_results" json:"max_search_results"`
	MaxFetches       int `yaml:"max_fetches" json:"max_fetches"`
	MaxConcurrency   int `yaml:"max_concurrency" json:"max_concurrency"`
	MaxRunSeconds    int `yaml:"max_run_seconds" json:"max_run_seconds"`
	MaxTokens        int `yaml:"max_tokens" json:"max_tokens"`
	ProviderQuota    int `yaml:"provider_quota" json:"provider_quota"`
}

const (
	ResearchMinTokens = 1200
	ResearchMaxTokens = 128000
)

type NotifyConfig struct {
	BotToken string `yaml:"bot_token"`
	ChatID   string `yaml:"chat_id"`
	URL      string `yaml:"url"`
}

var envRe = regexp.MustCompile(`\$\{([^}]+)\}`)

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	expanded := envRe.ReplaceAllStringFunc(string(data), func(m string) string {
		key := envRe.FindStringSubmatch(m)[1]
		return os.Getenv(key)
	})
	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, err
	}
	if cfg.Providers == nil {
		cfg.Providers = map[string]Provider{}
	}
	if cfg.Notify == nil {
		cfg.Notify = map[string]NotifyConfig{}
	}
	applyDefaults(&cfg)
	normalizePaths(&cfg, filepath.Dir(path))
	return &cfg, nil
}

func Save(path string, cfg *Config) error {
	if cfg.Providers == nil {
		cfg.Providers = map[string]Provider{}
	}
	if cfg.Notify == nil {
		cfg.Notify = map[string]NotifyConfig{}
	}
	normalizeAgentConfig(&cfg.Agent)
	normalizeSearchConfig(&cfg.Search)
	normalizeResearchConfig(&cfg.Research)
	normalizeProviderKinds(cfg.Providers)
	normalizeMediaConfig(&cfg.Media, cfg.Server.DataDir)
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func NormalizeProtocol(protocol string) string {
	switch strings.TrimSpace(protocol) {
	case "":
		return ""
	case "anthropic", "anthropic_messages":
		return "anthropic_messages"
	case "openai", "openai_chat", "openai_chat_completions":
		return "openai_chat_completions"
	case "openai_responses", "openai_responses_api":
		return "openai_responses_api"
	case "gemini", "gemini_generate_content":
		return "gemini_generate_content"
	default:
		return protocol
	}
}

func applyDefaults(cfg *Config) {
	defaults := map[string]Provider{
		"claude": {
			BaseURL:      "https://api.anthropic.com/v1",
			Protocol:     "anthropic_messages",
			DefaultModel: "claude-sonnet-4-6",
			Models:       []string{"claude-opus-4-7", "claude-sonnet-4-6", "claude-haiku-4-5-20251001"},
		},
		"openai": {
			BaseURL:      "https://api.openai.com/v1",
			Protocol:     "openai_chat_completions",
			DefaultModel: "gpt-4o",
			Models:       []string{"gpt-4o", "gpt-4o-mini", "o3-mini"},
		},
		"gemini": {
			BaseURL:      "https://generativelanguage.googleapis.com/v1beta",
			Protocol:     "gemini_generate_content",
			DefaultModel: "gemini-2.5-pro",
			Models:       []string{"gemini-2.5-pro", "gemini-2.5-flash"},
		},
		"deepseek": {
			BaseURL:      "https://api.deepseek.com",
			Protocol:     "openai_chat_completions",
			DefaultModel: "deepseek-chat",
			Models:       []string{"deepseek-chat", "deepseek-reasoner"},
		},
		"kimi": {
			BaseURL:      "https://api.moonshot.ai/v1",
			Protocol:     "openai_chat_completions",
			DefaultModel: "moonshot-v1-auto",
			Models:       []string{"moonshot-v1-auto", "moonshot-v1-32k", "moonshot-v1-128k"},
		},
		"kimi-coding": {
			BaseURL:      "https://api.kimi.com/coding",
			Protocol:     "openai_chat_completions",
			DefaultModel: "kimi-coding",
			Models:       []string{"kimi-coding"},
		},
		"glm": {
			BaseURL:      "https://open.bigmodel.cn/api/paas/v4",
			Protocol:     "openai_chat_completions",
			DefaultModel: "glm-4-plus",
			Models:       []string{"glm-4-plus", "glm-4-flash", "glm-4-long"},
		},
		"mimo": {
			BaseURL:      "https://api.xiaomimimo.com/anthropic",
			Protocol:     "anthropic_messages",
			DefaultModel: "MiMo-Coding",
			Models:       []string{"MiMo-Coding"},
		},
		"mimo-token-plan": {
			BaseURL:      "https://token-plan-sgp.xiaomimimo.com/anthropic",
			Protocol:     "anthropic_messages",
			DefaultModel: "MiMo-Coding",
			Models:       []string{"MiMo-Coding"},
		},
	}

	for name, def := range defaults {
		p, exists := cfg.Providers[name]
		if !exists {
			continue
		}
		if p.BaseURL == "" {
			p.BaseURL = def.BaseURL
		}
		if p.Kind == "" {
			p.Kind = "text"
		}
		if p.Protocol == "" {
			p.Protocol = def.Protocol
		}
		if p.DefaultModel == "" {
			p.DefaultModel = def.DefaultModel
		}
		if len(p.Models) == 0 {
			p.Models = def.Models
		}
		p.Protocol = NormalizeProtocol(p.Protocol)
		cfg.Providers[name] = p
	}
	normalizeAgentConfig(&cfg.Agent)
	normalizeSearchConfig(&cfg.Search)
	normalizeResearchConfig(&cfg.Research)
	normalizeProviderKinds(cfg.Providers)
	normalizeMediaConfig(&cfg.Media, cfg.Server.DataDir)
}

func NormalizeProviderKind(kind string) string {
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return "text"
	}
	return kind
}

func normalizeProviderKinds(providers map[string]Provider) {
	for name, provider := range providers {
		provider.Kind = NormalizeProviderKind(provider.Kind)
		providers[name] = provider
	}
}

func (p Provider) SupportsVision(model string) bool {
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	if len(p.VisionModels) == 0 {
		return p.Multimodal || IsKnownVisionModel(model)
	}
	for _, m := range p.VisionModels {
		if strings.EqualFold(strings.TrimSpace(m), model) {
			return true
		}
	}
	return false
}

// IsKnownVisionModel reports whether a model name is recognised as commonly
// supporting vision inputs. It is a best-effort heuristic for providers that
// have not set the explicit multimodal flag or vision_models list.
func IsKnownVisionModel(model string) bool {
	model = strings.ToLower(strings.TrimSpace(model))
	if model == "" {
		return false
	}
	patterns := []string{
		"gpt-4o", "gpt-4-turbo", "gpt-4.5", "gpt-4.1", "gpt-4-vision",
		"claude-3", "claude-sonnet", "claude-opus", "claude-haiku",
		"gemini", "kimi-k2", "glm-4v", "qwen-vl",
	}
	for _, p := range patterns {
		if strings.Contains(model, p) {
			return true
		}
	}
	return false
}

func normalizeAgentConfig(agent *AgentConfig) {
	if agent == nil {
		return
	}
	agent.Provider = strings.TrimSpace(agent.Provider)
	agent.Model = strings.TrimSpace(agent.Model)
	if agent.SmartResearchEscalation == nil {
		agent.SetSmartResearchEscalation(true)
	}
	if agent.TurnTimeoutSeconds <= 0 {
		agent.TurnTimeoutSeconds = 60
	}
	if agent.QATimeoutSeconds <= 0 {
		agent.QATimeoutSeconds = 20
	}
	if agent.SearchTimeoutSeconds <= 0 {
		agent.SearchTimeoutSeconds = 15
	}
	if agent.ResearchTimeoutSeconds <= 0 {
		agent.ResearchTimeoutSeconds = 30
	}
	if agent.ActionTimeoutSeconds <= 0 {
		agent.ActionTimeoutSeconds = 10
	}
	if agent.DiscussionTimeoutSeconds <= 0 {
		agent.DiscussionTimeoutSeconds = 10
	}
}

func normalizeSearchConfig(search *SearchConfig) {
	if search == nil {
		return
	}
	search.EmbeddingProvider = strings.TrimSpace(search.EmbeddingProvider)
	search.EmbeddingModel = strings.TrimSpace(search.EmbeddingModel)
	if !search.DeepSearchEnabled {
		search.RerankEnabled = false
	}
}

func normalizeResearchConfig(research *ResearchConfig) {
	NormalizeResearchConfig(research)
}

func normalizeMediaConfig(media *MediaConfig, dataDir string) {
	if media == nil {
		return
	}
	media.Image.Provider = strings.TrimSpace(media.Image.Provider)
	media.Image.Model = strings.TrimSpace(media.Image.Model)
	media.Video.Provider = strings.TrimSpace(media.Video.Provider)
	media.Video.Model = strings.TrimSpace(media.Video.Model)
	media.OutputDir = strings.TrimSpace(media.OutputDir)
	if media.OutputDir == "" {
		media.OutputDir = filepath.Join(dataDir, "generated-media")
	}
	if media.TaskTTLHours <= 0 {
		media.TaskTTLHours = 168
	}
}

func NormalizeResearchConfig(research *ResearchConfig) {
	if research == nil {
		return
	}
	web := &research.WebSearch
	web.Providers = normalizeResearchProviderNames(web.Providers)
	if len(web.Providers) == 0 {
		web.Providers = []string{"bing", "duckduckgo", "wikipedia", "stackexchange", "hackernews", "semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "arxiv", "searxng", "brave", "serpapi", "google_cse"}
	}
	web.ProxyURL = strings.TrimSpace(web.ProxyURL)
	web.SearxNGEndpoints = normalizeResearchEndpoints(web.SearxNGEndpoints)
	web.BraveAPIKey = strings.TrimSpace(web.BraveAPIKey)
	web.SerpAPIKey = strings.TrimSpace(web.SerpAPIKey)
	web.GoogleAPIKey = strings.TrimSpace(web.GoogleAPIKey)
	web.GoogleCX = strings.TrimSpace(web.GoogleCX)

	policy := &research.SourcePolicy
	policy.AllowDomains = normalizeResearchDomains(policy.AllowDomains)
	policy.DenyDomains = normalizeResearchDomains(policy.DenyDomains)
	if len(policy.SourceWeights) > 0 {
		weights := map[string]float64{}
		for sourceType, weight := range policy.SourceWeights {
			sourceType = strings.ToLower(strings.TrimSpace(sourceType))
			if sourceType == "" {
				continue
			}
			weights[sourceType] = weight
		}
		policy.SourceWeights = weights
	}
	research.Budget = NormalizeResearchBudget(research.Budget, DefaultResearchBudget())
	research.DeepBudget = NormalizeResearchBudget(research.DeepBudget, DefaultDeepResearchBudget())
}

func DefaultResearchBudget() ResearchBudgetConfig {
	return ResearchBudgetConfig{
		MaxQueries:       8,
		MaxSearchResults: 36,
		MaxFetches:       16,
		MaxConcurrency:   6,
		MaxRunSeconds:    150,
		MaxTokens:        4000,
		ProviderQuota:    6,
	}
}

func DefaultDeepResearchBudget() ResearchBudgetConfig {
	return ResearchBudgetConfig{
		MaxQueries:       12,
		MaxSearchResults: 60,
		MaxFetches:       30,
		MaxConcurrency:   10,
		MaxRunSeconds:    300,
		MaxTokens:        8000,
		ProviderQuota:    10,
	}
}

func NormalizeResearchBudget(value, fallback ResearchBudgetConfig) ResearchBudgetConfig {
	if value.MaxQueries <= 0 {
		value.MaxQueries = fallback.MaxQueries
	}
	if value.MaxSearchResults <= 0 {
		value.MaxSearchResults = fallback.MaxSearchResults
	}
	if value.MaxFetches <= 0 {
		value.MaxFetches = fallback.MaxFetches
	}
	if value.MaxConcurrency <= 0 {
		value.MaxConcurrency = fallback.MaxConcurrency
	}
	if value.MaxRunSeconds <= 0 {
		value.MaxRunSeconds = fallback.MaxRunSeconds
	}
	if value.MaxTokens <= 0 {
		value.MaxTokens = fallback.MaxTokens
	}
	if value.ProviderQuota <= 0 {
		value.ProviderQuota = fallback.ProviderQuota
	}
	value.MaxQueries = clipInt(value.MaxQueries, 1, 32)
	value.MaxSearchResults = clipInt(value.MaxSearchResults, 1, 200)
	value.MaxFetches = clipInt(value.MaxFetches, 1, 80)
	value.MaxConcurrency = clipInt(value.MaxConcurrency, 1, 24)
	value.MaxRunSeconds = clipInt(value.MaxRunSeconds, 10, 900)
	value.MaxTokens = clipInt(value.MaxTokens, ResearchMinTokens, ResearchMaxTokens)
	value.ProviderQuota = clipInt(value.ProviderQuota, 1, 32)
	return value
}

func clipInt(value, low, high int) int {
	if value < low {
		return low
	}
	if value > high {
		return high
	}
	return value
}

func normalizeResearchProviderNames(providers []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, provider := range providers {
		provider = strings.ToLower(strings.TrimSpace(provider))
		provider = strings.ReplaceAll(provider, "-", "_")
		provider = strings.ReplaceAll(provider, " ", "_")
		switch provider {
		case "ddg":
			provider = "duckduckgo"
		case "stack_overflow", "stackoverflow":
			provider = "stackexchange"
		case "google", "google_custom_search":
			provider = "google_cse"
		case "hn", "hacker_news":
			provider = "hackernews"
		case "semantic", "semanticscholar", "semantic_scholar_graph":
			provider = "semantic_scholar"
		case "open_alex":
			provider = "openalex"
		case "cross_ref":
			provider = "crossref"
		case "pub_med", "europepmc", "europe_pmc":
			provider = "pubmed"
		case "git_lab":
			provider = "gitlab"
		case "node", "nodejs", "npmjs":
			provider = "npm"
		case "crate", "crates_io", "rust":
			provider = "crates"
		case "maven_central", "mvn", "java":
			provider = "maven"
		}
		if provider == "" || seen[provider] {
			continue
		}
		seen[provider] = true
		out = append(out, provider)
	}
	return out
}

func normalizeResearchEndpoints(endpoints []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, endpoint := range endpoints {
		endpoint = strings.TrimSpace(endpoint)
		if endpoint == "" || seen[endpoint] {
			continue
		}
		seen[endpoint] = true
		out = append(out, endpoint)
	}
	return out
}

func normalizeResearchDomains(domains []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, domain := range domains {
		domain = strings.ToLower(strings.TrimSpace(domain))
		domain = strings.TrimPrefix(domain, "www.")
		if domain == "" || seen[domain] {
			continue
		}
		seen[domain] = true
		out = append(out, domain)
	}
	return out
}

func normalizePaths(cfg *Config, configDir string) {
	dataDir := strings.TrimSpace(cfg.Server.DataDir)
	if configDir == "" {
		configDir = "."
	}
	if dataDir != "" && !filepath.IsAbs(dataDir) {
		cfg.Server.DataDir = filepath.Clean(filepath.Join(configDir, dataDir))
	}
	outputDir := strings.TrimSpace(cfg.Media.OutputDir)
	if outputDir != "" && !filepath.IsAbs(outputDir) {
		cfg.Media.OutputDir = filepath.Clean(filepath.Join(configDir, outputDir))
	}
}
