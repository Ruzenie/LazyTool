package agenthost

import "testing"

func TestCodexParser_RealOutput(t *testing.T) {
	lines := []string{
		`{"type":"thread.started","thread_id":"019e72ff-6164-7922-ab0e-01d1cb70ad24"}`,
		`{"type":"turn.started"}`,
		`{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"pong"}}`,
		`{"type":"turn.completed","usage":{"input_tokens":12084}}`,
	}
	var msgs []Message
	for _, line := range lines {
		parsed, err := (CodexParser{}).ParseLine([]byte(line))
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		msgs = append(msgs, parsed...)
	}
	// thread.started -> system, agent_message -> text. turn.* -> nil.
	var text []Message
	for _, m := range msgs {
		if m.Kind == MessageText {
			text = append(text, m)
		}
	}
	if len(text) != 1 || text[0].Text != "pong" {
		t.Fatalf("expected one text message 'pong', got %+v", msgs)
	}
}

func TestCodexParser_CommandExecution(t *testing.T) {
	line := `{"type":"item.completed","item":{"id":"c1","type":"command_execution","command":"ls -la","aggregated_output":"file.txt","exit_code":0}}`
	msgs, err := (CodexParser{}).ParseLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected tool_call + tool_result, got %+v", msgs)
	}
	if msgs[0].Kind != MessageToolCall || msgs[0].ToolInput != "ls -la" {
		t.Fatalf("bad tool_call: %+v", msgs[0])
	}
	if msgs[1].Kind != MessageToolResult || msgs[1].Text != "file.txt" || msgs[1].IsError {
		t.Fatalf("bad tool_result: %+v", msgs[1])
	}
	if msgs[0].ToolID != msgs[1].ToolID {
		t.Fatalf("tool ids should correlate: %q vs %q", msgs[0].ToolID, msgs[1].ToolID)
	}
}

func TestCodexParser_CommandFailure(t *testing.T) {
	line := `{"type":"item.completed","item":{"id":"c2","type":"command_execution","command":"false","aggregated_output":"boom","exit_code":1}}`
	msgs, _ := (CodexParser{}).ParseLine([]byte(line))
	if len(msgs) != 2 || !msgs[1].IsError {
		t.Fatalf("expected failing tool_result, got %+v", msgs)
	}
}

func TestCodexParser_Error(t *testing.T) {
	msgs, _ := (CodexParser{}).ParseLine([]byte(`{"type":"error","message":"rate limited"}`))
	if len(msgs) != 1 || msgs[0].Kind != MessageError || !msgs[0].IsError {
		t.Fatalf("expected error message, got %+v", msgs)
	}
}

func TestParser_SkipsNoise(t *testing.T) {
	for _, p := range []StreamParser{CodexParser{}, ClaudeParser{}, OpenCodeParser{}} {
		for _, line := range []string{"", "   ", "not json", "{}"} {
			msgs, err := p.ParseLine([]byte(line))
			if err != nil {
				t.Fatalf("%T returned error on noise %q: %v", p, line, err)
			}
			if len(msgs) != 0 {
				t.Fatalf("%T should skip noise %q, got %+v", p, line, msgs)
			}
		}
	}
}
