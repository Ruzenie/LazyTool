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
	}
}

// SystemPrompt renders an agent's full system prompt, combining its base prompt,
// shared style rules, and output contract. Exported for the discussion package,
// which builds participants from agents.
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
	return agent
}
