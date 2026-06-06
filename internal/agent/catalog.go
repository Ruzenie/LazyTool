package agent

import "strings"

var commonStyleRules = []string{
	"先给结论，再给理由。",
	"只讨论自己职责范围内的关键判断。",
	"明确指出假设、不确定性和需要用户确认的问题。",
}

func systemAgent(id, name, category, role string, capabilities []string, systemPrompt, outputContract string) SystemAgent {
	return SystemAgent{
		ID:             id,
		Name:           name,
		Category:       category,
		Role:           role,
		Capabilities:   capabilities,
		SystemPrompt:   systemPrompt,
		StyleRules:     append([]string(nil), commonStyleRules...),
		OutputContract: outputContract,
		AvailableIn:    []string{"discussion"},
		// New fields default to zero/empty — agents override in init() after construction.
		ThinkingMode: "light",
		Temperature:  0.2,
		TopP:         0.88,
	}
}

// SystemPrompt renders an agent's full system prompt, combining its base prompt,
// shared style rules, and output contract.
func SystemPrompt(agent SystemAgent) string {
	var sb strings.Builder
	sb.WriteString(agent.SystemPrompt)
	sb.WriteString("\n\n发言规则：")
	for _, rule := range agent.StyleRules {
		sb.WriteString("\n- ")
		sb.WriteString(rule)
	}
	sb.WriteString("\n\n输出契约：")
	sb.WriteString(agent.OutputContract)
	return sb.String()
}

// SystemPromptWithKB renders the agent's system prompt with shared KB context injected.
// Layout order designed for DeepSeek prefix cache:
//
//	[KB shared prefix] → [agent role prompt] → [output contract]
//
// The KB prefix is byte-stable across all agents; the suffix varies per agent.
func SystemPromptWithKB(agent SystemAgent, kb *SharedKnowledgeBase) string {
	var sb strings.Builder

	// ── Prefix: KB shared context (cache-stable) ──
	if kb != nil {
		sb.WriteString(kb.RenderSharedPrefix(agent))
	}

	// ── Agent role prompt ──
	sb.WriteString("\n---\n")
	sb.WriteString("【你的角色】")
	sb.WriteString(agent.SystemPrompt)
	sb.WriteString("\n\n发言规则：")
	for _, rule := range agent.StyleRules {
		sb.WriteString("\n- ")
		sb.WriteString(rule)
	}

	// ── Output contract ──
	sb.WriteString("\n\n输出契约：")
	sb.WriteString(agent.OutputContract)

	// ── Structured output hint ──
	if agent.OutputSchema != nil {
		sb.WriteString("\n\n输出必须为 JSON，符合以下 Schema：\n")
		sb.Write(*agent.OutputSchema)
		sb.WriteString("\n不要输出 JSON 之外的任何内容。")
	}

	return sb.String()
}

// FirstNonEmpty returns the first non-blank value, or "" if all are blank.
func FirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func cloneSystemAgent(agent SystemAgent) SystemAgent {
	agent.Capabilities = append([]string(nil), agent.Capabilities...)
	agent.StyleRules = append([]string(nil), agent.StyleRules...)
	agent.AvailableIn = append([]string(nil), agent.AvailableIn...)
	agent.ToolSet = append([]string(nil), agent.ToolSet...)
	// OutputSchema is *json.RawMessage; shallow copy is sufficient for Phase 0.
	return agent
}
