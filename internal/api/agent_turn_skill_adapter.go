package api

import (
	"context"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

// RunSkill implements handlers.SkillRunner. It resolves the named skill from
// the layered skill store, then runs the skill body as a system prompt against
// the user's message using the same LLM client used for QA turns.
func (s *Server) RunSkill(ctx context.Context, skillID string, turn pipeline.Turn) (handlers.SkillResult, error) {
	if s.skillStore == nil {
		return handlers.SkillResult{}, fmt.Errorf("skill store is not initialised")
	}

	sk, ok, err := s.skillStore.Find(skillID)
	if err != nil {
		return handlers.SkillResult{}, fmt.Errorf("skill %q: store error: %w", skillID, err)
	}
	if !ok {
		return handlers.SkillResult{}, fmt.Errorf("skill %q not found", skillID)
	}
	if !sk.Enabled {
		return handlers.SkillResult{}, fmt.Errorf("skill %q is disabled", skillID)
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()

	if llmClient == nil || providerName == "" || model == "" {
		return handlers.SkillResult{}, fmt.Errorf("skill %q: LLM provider not configured", skillID)
	}

	// Build the user prompt. Prefer the routed query (already standalone), and
	// fall back to the raw message, mirroring qaQueryForTurn. As a last resort,
	// use the skill's own description so an empty turn still has a request.
	userMsg := strings.TrimSpace(turn.Route.Query)
	if userMsg == "" {
		userMsg = strings.TrimSpace(turn.Request.Message)
	}
	if userMsg == "" {
		userMsg = strings.TrimSpace(sk.Description)
	}

	system := strings.TrimSpace(sk.Body)
	if system == "" {
		system = "你是 LazyTool 的技能助手。请按照技能说明完成任务。"
	}

	text, err := llmClient.Chat(ctx, providerName, model, system, userMsg, 1200)
	if err != nil {
		return handlers.SkillResult{}, fmt.Errorf("skill %q: LLM call failed: %w", skillID, err)
	}
	text = strings.TrimSpace(text)

	return handlers.SkillResult{Answer: text}, nil
}
