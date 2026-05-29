package agenthost

import (
	"encoding/json"
	"strings"
	"time"
)

// CodexParser parses `codex exec --json` JSONL output.
//
// Observed event shapes:
//
//	{"type":"thread.started","thread_id":"..."}
//	{"type":"turn.started"}
//	{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"..."}}
//	{"type":"item.completed","item":{"id":"...","type":"command_execution","command":"...","aggregated_output":"..."}}
//	{"type":"turn.completed","usage":{...}}
//	{"type":"error","message":"..."}
type CodexParser struct{}

func (CodexParser) ParseLine(line []byte) ([]Message, error) {
	line = trimLine(line)
	if len(line) == 0 {
		return nil, nil
	}
	var evt struct {
		Type     string          `json:"type"`
		ThreadID string          `json:"thread_id"`
		Message  string          `json:"message"`
		Item     json.RawMessage `json:"item"`
	}
	if err := json.Unmarshal(line, &evt); err != nil {
		return nil, nil // not a JSON event line; skip
	}
	now := time.Now()
	switch evt.Type {
	case "thread.started":
		return []Message{{Kind: MessageSystem, Role: "system", Text: "thread " + evt.ThreadID, Timestamp: now}}, nil
	case "error":
		return []Message{{Kind: MessageError, IsError: true, Text: evt.Message, Timestamp: now}}, nil
	case "item.completed", "item.updated":
		if len(evt.Item) == 0 {
			return nil, nil
		}
		return parseCodexItem(evt.Item, now), nil
	default:
		return nil, nil
	}
}

func parseCodexItem(raw json.RawMessage, now time.Time) []Message {
	var item struct {
		ID               string          `json:"id"`
		Type             string          `json:"type"`
		Text             string          `json:"text"`
		Command          string          `json:"command"`
		AggregatedOutput string          `json:"aggregated_output"`
		ExitCode         *int            `json:"exit_code"`
		Args             json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &item); err != nil {
		return nil
	}
	switch item.Type {
	case "agent_message", "assistant_message":
		if strings.TrimSpace(item.Text) == "" {
			return nil
		}
		return []Message{{Kind: MessageText, Role: "assistant", Text: item.Text, Timestamp: now}}
	case "reasoning":
		if strings.TrimSpace(item.Text) == "" {
			return nil
		}
		return []Message{{Kind: MessageThinking, Role: "assistant", Text: item.Text, Timestamp: now}}
	case "command_execution":
		msgs := []Message{{
			Kind:      MessageToolCall,
			Role:      "assistant",
			ToolName:  "shell",
			ToolInput: item.Command,
			ToolID:    item.ID,
			Timestamp: now,
		}}
		if strings.TrimSpace(item.AggregatedOutput) != "" || item.ExitCode != nil {
			isErr := item.ExitCode != nil && *item.ExitCode != 0
			msgs = append(msgs, Message{
				Kind:      MessageToolResult,
				Role:      "user",
				ToolName:  "shell",
				ToolID:    item.ID,
				Text:      item.AggregatedOutput,
				IsError:   isErr,
				Timestamp: now,
			})
		}
		return msgs
	case "file_change", "patch_apply", "mcp_tool_call":
		return []Message{{
			Kind:      MessageToolCall,
			Role:      "assistant",
			ToolName:  item.Type,
			ToolInput: string(item.Args),
			ToolID:    item.ID,
			Timestamp: now,
		}}
	default:
		return nil
	}
}

func trimLine(line []byte) []byte {
	return []byte(strings.TrimSpace(string(line)))
}
