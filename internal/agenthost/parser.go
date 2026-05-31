package agenthost

import (
	"encoding/json"
	"strings"
)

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
