// internal/config/config.go
package config

import (
	"os"
	"regexp"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server     ServerConfig            `yaml:"server"`
	Providers  map[string]Provider     `yaml:"providers"`
	Discussion DiscussionConfig        `yaml:"discussion"`
	Notify     map[string]NotifyConfig `yaml:"notify"`
}

type ServerConfig struct {
	Port    int    `yaml:"port"`
	DataDir string `yaml:"data_dir"`
}

type Provider struct {
	APIKey       string `yaml:"api_key"`
	DefaultModel string `yaml:"default_model"`
}

type DiscussionConfig struct {
	MaxRounds        int     `yaml:"max_rounds"`
	MaxTokensPerTurn int     `yaml:"max_tokens_per_turn"`
	ConsensusThresh  float64 `yaml:"consensus_threshold"`
	JudgeModel       string  `yaml:"judge_model"`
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
	return &cfg, nil
}
