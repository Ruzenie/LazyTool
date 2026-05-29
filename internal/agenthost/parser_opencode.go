package agenthost

import (
	"encoding/json"
	"strings"
	"time"
)

// OpenCodeParser parses `opencode run --format json` JSONL output.
//
// Observed error shape:
//
//	{"type":"error","timestamp":...,"sessionID":"...","error":{"name":"...","data":{"message":"..."}}}
//
// Success events stream message parts; we map text parts to text messages and
// tool parts to tool_call/tool_result. Shapes vary by version, so parsing is
// defensive: unrecognized events are skipped rather than erroring the run.
type OpenCodeParser struct{}

func (OpenCodeParser) ParseLine(line []byte) ([]Message, error) {
	line = trimLine(line)
	if len(line) == 0 {
		return nil, nil
	}
	var evt struct {
		Type  string `json:"type"`
		Error *struct {
			Name string `json:"name"`
			Data struct {
				Message string `json:"message"`
			} `json:"data"`
		} `json:"error"`
		Part *struct {
			Type string          `json:"type"`
			Text string          `json:"text"`
			Tool string          `json:"tool"`
			ID   string          `json:"id"`
			Args json.RawMessage `json:"args"`
		} `json:"part"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(line, &evt); err != nil {
		return nil, nil
	}
	now := time.Now()
	switch evt.Type {
	case "error":
		msg := "unknown error"
		if evt.Error != nil {
			if evt.Error.Data.Message != "" {
				msg = evt.Error.Data.Message
			} else if evt.Error.Name != "" {
				msg = evt.Error.Name
			}
		}
		return []Message{{Kind: MessageError, IsError: true, Text: msg, Timestamp: now}}, nil
	case "text", "message":
		text := evt.Text
		if evt.Part != nil && evt.Part.Text != "" {
			text = evt.Part.Text
		}
		if strings.TrimSpace(text) == "" {
			return nil, nil
		}
		return []Message{{Kind: MessageText, Role: "assistant", Text: text, Timestamp: now}}, nil
	case "part":
		if evt.Part == nil {
			return nil, nil
		}
		switch evt.Part.Type {
		case "text":
			if strings.TrimSpace(evt.Part.Text) == "" {
				return nil, nil
			}
			return []Message{{Kind: MessageText, Role: "assistant", Text: evt.Part.Text, Timestamp: now}}, nil
		case "tool", "tool_use":
			return []Message{{
				Kind:      MessageToolCall,
				Role:      "assistant",
				ToolName:  evt.Part.Tool,
				ToolInput: string(evt.Part.Args),
				ToolID:    evt.Part.ID,
				Timestamp: now,
			}}, nil
		}
		return nil, nil
	default:
		return nil, nil
	}
}
