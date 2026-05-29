package agenthost

import (
	"encoding/json"
	"strings"
)

// ParserFor returns the stream parser matching an executor name. The boolean is
// false when the executor has no structured (headless) parser, in which case the
// caller should fall back to the terminal/PTY path.
func ParserFor(executor string) (StreamParser, bool) {
	switch normalizeExecutor(executor) {
	case "codex":
		return CodexParser{}, true
	case "claude":
		return ClaudeParser{}, true
	case "opencode":
		return OpenCodeParser{}, true
	default:
		return nil, false
	}
}

func normalizeExecutor(executor string) string {
	e := strings.ToLower(strings.TrimSpace(executor))
	switch e {
	case "claude", "claude-code":
		return "claude"
	default:
		return e
	}
}

// extractJSONField returns the top-level string field `key` from a JSON line, or
// "" if the line is not an object or lacks the field. Used to sniff session ids
// without committing to a per-event struct.
func extractJSONField(line []byte, key string) string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(line, &obj); err != nil {
		return ""
	}
	raw, ok := obj[key]
	if !ok {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}
