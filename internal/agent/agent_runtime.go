package agent

import (
	"strings"
)

// ──────────────────────────────────────────────
// AgentRuntime — tool-assisted agent execution
// ──────────────────────────────────────────────

// ToolResult carries the output of an analysis tool run.
type ToolResult struct {
	ToolName string
	Result   string
	Error    string
}

// AgentRuntime orchestrates tool execution against a SharedKnowledgeBase.
// It is the bridge between the agent's ToolSet and the LLM call:
//
//	1. Run pre-call tools on the KB
//	2. Return enriched context for system prompt injection
//
// In Phase 2a (current), tools run once before the LLM call and the
// results are injected as extra context. Full agentic loop (multi-step
// tool ↔ LLM interaction) is reserved for Phase 2b.
type AgentRuntime struct {
	kb *SharedKnowledgeBase
}

// NewAgentRuntime creates a runtime bound to the given KB.
func NewAgentRuntime(kb *SharedKnowledgeBase) *AgentRuntime {
	return &AgentRuntime{kb: kb}
}

// RunTools executes the agent's ToolSet against the KB and returns
// concatenated results ready for system prompt injection.
// Returns "" if the agent has no tools or the KB is nil.
func (r *AgentRuntime) RunTools(agent SystemAgent) string {
	if r.kb == nil || len(agent.ToolSet) == 0 {
		return ""
	}
	return RunAnalyzeTools(r.kb, agent.ToolSet)
}

// EnrichSystemPrompt builds the complete system prompt for an agent,
// including KB context and tool results. The layout is designed for
// DeepSeek prefix cache:
//
//	[KB TaskContext + Artifacts + DomainRules]  ← cache-stable prefix
//	[Tool results]                               ← varies per agent (but computed once from KB)
//	[Agent role prompt]                          ← varies per agent
func (r *AgentRuntime) EnrichSystemPrompt(agent SystemAgent) string {
	var sb strings.Builder

	// Layer 1 + Layer 2 + Layer 3 (cache-stable shared prefix)
	sb.WriteString(r.kb.RenderSharedPrefix(agent))

	// Tool results (computed from KB, deterministic for same KB state)
	if toolResults := r.RunTools(agent); toolResults != "" {
		sb.WriteString(toolResults)
	}

	// Agent role prompt
	sb.WriteString("\n---\n")
	sb.WriteString("【你的角色】")
	sb.WriteString(agent.SystemPrompt)
	sb.WriteString("\n\n发言规则：")
	for _, rule := range agent.StyleRules {
		sb.WriteString("\n- ")
		sb.WriteString(rule)
	}

	// Output contract
	sb.WriteString("\n\n输出契约：")
	sb.WriteString(agent.OutputContract)

	// Structured output hint
	if agent.OutputSchema != nil {
		sb.WriteString("\n\n输出必须为 JSON，符合以下 Schema：\n")
		sb.Write(*agent.OutputSchema)
		sb.WriteString("\n不要输出 JSON 之外的任何内容。")
	}

	return sb.String()
}
