package discussion

import "context"

type Participant struct {
	Name     string `json:"name"`
	Role     string `json:"role"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	System   string `json:"system"`
}

type LLMClient interface {
	Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error)
}

type RoundMessage struct {
	Participant string `json:"participant"`
	Content     string `json:"content"`
	Round       int    `json:"round"`
}
