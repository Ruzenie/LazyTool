package agenthost

import "time"

// MessageKind classifies a normalized headless agent message. The structured
// headless path emits these instead of raw terminal bytes, so the UI can render
// chat bubbles and tool cards without parsing terminal control sequences.
type MessageKind string

const (
	MessageText       MessageKind = "text"        // assistant prose
	MessageThinking   MessageKind = "thinking"    // reasoning/thinking content
	MessageToolCall   MessageKind = "tool_call"   // agent invoked a tool
	MessageToolResult MessageKind = "tool_result" // result of a tool call
	MessagePermission MessageKind = "permission"  // agent is asking to run something
	MessageResult     MessageKind = "result"      // final turn result
	MessageError      MessageKind = "error"       // executor or run error
	MessageSystem     MessageKind = "system"      // session init / metadata
)

// Message is the normalized unit emitted by every headless parser. Fields that
// do not apply to a given kind are left empty.
type Message struct {
	Kind      MessageKind `json:"kind"`
	Role      string      `json:"role,omitempty"`       // "assistant" | "user" | "system"
	Text      string      `json:"text,omitempty"`       // prose / thinking / result text
	ToolName  string      `json:"tool_name,omitempty"`  // for tool_call / permission
	ToolInput string      `json:"tool_input,omitempty"` // compact JSON of tool args
	ToolID    string      `json:"tool_id,omitempty"`    // correlates call <-> result
	IsError   bool        `json:"is_error,omitempty"`   // tool_result / result failures
	Timestamp time.Time   `json:"timestamp"`
}

// StreamParser converts a single line of an executor's JSON output stream into
// zero or more normalized messages. Returning nil means the line carried no
// user-visible content (noise, keepalives, hook chatter).
type StreamParser interface {
	// ParseLine parses one newline-delimited JSON object. Unparseable or
	// irrelevant lines return (nil, nil) so the caller can skip them.
	ParseLine(line []byte) ([]Message, error)
}
