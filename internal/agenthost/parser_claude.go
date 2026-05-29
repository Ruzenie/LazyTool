package agenthost

import (
	"encoding/json"
	"strings"
	"time"
)

// ClaudeParser parses `claude -p --output-format stream-json` JSONL output.
//
// Observed event shapes:
//
//	{"type":"system","subtype":"init",...}
//	{"type":"system","subtype":"hook_started"|"hook_response",...}   (noise)
//	{"type":"assistant","message":{"content":[
//	    {"type":"text","text":"..."},
//	    {"type":"tool_use","id":"...","name":"Read","input":{...}}]}}
//	{"type":"user","message":{"content":[
//	    {"type":"tool_result","tool_use_id":"...","content":"...","is_error":false}]}}
//	{"type":"result","subtype":"success","result":"...","is_error":false}
type ClaudeParser struct{}

func (ClaudeParser) ParseLine(line []byte) ([]Message, error) {
	line = trimLine(line)
	if len(line) == 0 {
		return nil, nil
	}
	var head struct {
		Type    string          `json:"type"`
		Subtype string          `json:"subtype"`
		Message json.RawMessage `json:"message"`
		Result  string          `json:"result"`
		IsError bool            `json:"is_error"`
	}
	if err := json.Unmarshal(line, &head); err != nil {
		return nil, nil
	}
	now := time.Now()
	switch head.Type {
	case "system":
		if head.Subtype == "init" {
			return []Message{{Kind: MessageSystem, Role: "system", Text: "session initialized", Timestamp: now}}, nil
		}
		return nil, nil // hook_started / hook_response / other system noise
	case "assistant":
		return parseClaudeContent(head.Message, "assistant", now), nil
	case "user":
		return parseClaudeContent(head.Message, "user", now), nil
	case "result":
		return []Message{{
			Kind:      MessageResult,
			Role:      "assistant",
			Text:      head.Result,
			IsError:   head.IsError,
			Timestamp: now,
		}}, nil
	default:
		return nil, nil
	}
}

func parseClaudeContent(raw json.RawMessage, role string, now time.Time) []Message {
	if len(raw) == 0 {
		return nil
	}
	var msg struct {
		Content []struct {
			Type      string          `json:"type"`
			Text      string          `json:"text"`
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			Input     json.RawMessage `json:"input"`
			ToolUseID string          `json:"tool_use_id"`
			Content   json.RawMessage `json:"content"`
			IsError   bool            `json:"is_error"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &msg); err != nil {
		return nil
	}
	out := make([]Message, 0, len(msg.Content))
	for _, block := range msg.Content {
		switch block.Type {
		case "text":
			if strings.TrimSpace(block.Text) == "" {
				continue
			}
			out = append(out, Message{Kind: MessageText, Role: role, Text: block.Text, Timestamp: now})
		case "thinking":
			if strings.TrimSpace(block.Text) == "" {
				continue
			}
			out = append(out, Message{Kind: MessageThinking, Role: role, Text: block.Text, Timestamp: now})
		case "tool_use":
			out = append(out, Message{
				Kind:      MessageToolCall,
				Role:      "assistant",
				ToolName:  block.Name,
				ToolInput: string(block.Input),
				ToolID:    block.ID,
				Timestamp: now,
			})
		case "tool_result":
			out = append(out, Message{
				Kind:      MessageToolResult,
				Role:      "user",
				ToolID:    block.ToolUseID,
				Text:      claudeToolResultText(block.Content),
				IsError:   block.IsError,
				Timestamp: now,
			})
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// claudeToolResultText flattens a tool_result content field, which may be a
// plain string or an array of {type:"text",text:...} blocks.
func claudeToolResultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return asString
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &blocks); err == nil {
		parts := make([]string, 0, len(blocks))
		for _, b := range blocks {
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.Join(parts, "\n")
	}
	return string(raw)
}
