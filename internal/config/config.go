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
	Notify     map[string]NotifyConfig `yaml:"notify"`
}

type ServerConfig struct {
	Port    int    `yaml:"port"`
	DataDir string `yaml:"data_dir"`
}

type Provider struct {
	APIKey       string   `yaml:"api_key"`
	BaseURL      string   `yaml:"base_url"`
	DefaultModel string   `yaml:"default_model"`
	Protocol     string   `yaml:"protocol"`
	Models       []string `yaml:"models"`
}

type AgentConfig struct {
	Provider                 string `yaml:"provider"`
	Model                    string `yaml:"model"`
	RuntimeVersion           string `yaml:"runtime_version" json:"runtime_version"`
	RuntimeV2Enabled         bool   `yaml:"runtime_v2_enabled" json:"runtime_v2_enabled"`
	SmartResearchEscalation  bool   `yaml:"smart_research_escalation" json:"smart_research_escalation"`
	TurnTimeoutSeconds       int    `yaml:"turn_timeout_seconds" json:"turn_timeout_seconds"`
	QATimeoutSeconds         int    `yaml:"qa_timeout_seconds" json:"qa_timeout_seconds"`
	SearchTimeoutSeconds     int    `yaml:"search_timeout_seconds" json:"search_timeout_seconds"`
	ResearchTimeoutSeconds   int    `yaml:"research_timeout_seconds" json:"research_timeout_seconds"`
	ActionTimeoutSeconds     int    `yaml:"action_timeout_seconds" json:"action_timeout_seconds"`
	DiscussionTimeoutSeconds int    `yaml:"discussion_timeout_seconds" json:"discussion_timeout_seconds"`

	smartResearchEscalationSet bool
}

func (agent *AgentConfig) UnmarshalYAML(node *yaml.Node) error {
	type rawAgentConfig AgentConfig
	var raw rawAgentConfig
	if err := node.Decode(&raw); err != nil {
		return err
	}
	*agent = AgentConfig(raw)
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == "smart_research_escalation" {
			agent.smartResearchEscalationSet = true
			break
		}
	}
	return nil
}

func (agent *AgentConfig) SetSmartResearchEscalation(enabled bool) {
	agent.SmartResearchEscalation = enabled
	agent.smartResearchEscalationSet = true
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
}

type ResearchSourcePolicyConfig struct {
	AllowDomains  []string           `yaml:"allow_domains" json:"allow_domains"`
	DenyDomains   []string           `yaml:"deny_domains" json:"deny_domains"`
	BlockUGC      bool               `yaml:"block_ugc" json:"block_ugc"`
	SourceWeights map[string]float64 `yaml:"source_weights" json:"source_weights"`
}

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
}

func normalizeAgentConfig(agent *AgentConfig) {
	if agent == nil {
		return
	}
	agent.Provider = strings.TrimSpace(agent.Provider)
	agent.Model = strings.TrimSpace(agent.Model)
	agent.RuntimeVersion = strings.TrimSpace(agent.RuntimeVersion)
	if agent.RuntimeVersion == "" {
		agent.RuntimeVersion = "v1"
	}
	if !agent.smartResearchEscalationSet {
		agent.SmartResearchEscalation = true
		agent.smartResearchEscalationSet = true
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
	if research == nil {
		return
	}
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
	if dataDir == "" || filepath.IsAbs(dataDir) {
		return
	}
	if configDir == "" {
		configDir = "."
	}
	cfg.Server.DataDir = filepath.Clean(filepath.Join(configDir, dataDir))
}
