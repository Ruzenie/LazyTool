package agenthost

import "testing"

func TestClaudeParser_RealConversation(t *testing.T) {
	lines := []string{
		`{"type":"system","subtype":"hook_started","hook_id":"x","session_id":"s"}`,
		`{"type":"system","subtype":"init","cwd":"/tmp","session_id":"s","model":"claude-opus-4-8"}`,
		`{"type":"assistant","message":{"content":[{"id":"tooluse_1","input":{"file_path":"/tmp/note.txt"},"name":"Read","type":"tool_use"}],"role":"assistant"}}`,
		`{"type":"user","message":{"role":"user","content":[{"tool_use_id":"tooluse_1","type":"tool_result","content":"1\tprobe content\n"}]}}`,
		`{"type":"assistant","message":{"content":[{"text":"done","type":"text"}],"role":"assistant"}}`,
		`{"type":"result","subtype":"success","is_error":false,"result":"done"}`,
	}
	var msgs []Message
	for _, line := range lines {
		parsed, err := (ClaudeParser{}).ParseLine([]byte(line))
		if err != nil {
			t.Fatalf("parse error: %v", err)
		}
		msgs = append(msgs, parsed...)
	}

	var kinds []MessageKind
	for _, m := range msgs {
		kinds = append(kinds, m.Kind)
	}
	// hook_started skipped; init -> system; tool_use -> tool_call;
	// tool_result -> tool_result; text -> text; result -> result.
	want := []MessageKind{MessageSystem, MessageToolCall, MessageToolResult, MessageText, MessageResult}
	if len(kinds) != len(want) {
		t.Fatalf("kinds = %v, want %v (msgs=%+v)", kinds, want, msgs)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("kinds[%d] = %v, want %v", i, kinds[i], want[i])
		}
	}

	// tool_call/result correlation
	if msgs[1].ToolName != "Read" || msgs[1].ToolID != "tooluse_1" {
		t.Fatalf("bad tool_call: %+v", msgs[1])
	}
	if msgs[2].ToolID != "tooluse_1" || msgs[2].Text == "" {
		t.Fatalf("bad tool_result: %+v", msgs[2])
	}
	if msgs[4].Text != "done" {
		t.Fatalf("bad result: %+v", msgs[4])
	}
}

func TestClaudeParser_ToolResultArrayContent(t *testing.T) {
	line := `{"type":"user","message":{"role":"user","content":[{"tool_use_id":"t","type":"tool_result","content":[{"type":"text","text":"hello"},{"type":"text","text":"world"}],"is_error":true}]}}`
	msgs, _ := (ClaudeParser{}).ParseLine([]byte(line))
	if len(msgs) != 1 || msgs[0].Text != "hello\nworld" || !msgs[0].IsError {
		t.Fatalf("expected joined error tool_result, got %+v", msgs)
	}
}

func TestClaudeParser_MixedTextAndTool(t *testing.T) {
	line := `{"type":"assistant","message":{"content":[{"type":"text","text":"Let me check."},{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"ls"}}],"role":"assistant"}}`
	msgs, _ := (ClaudeParser{}).ParseLine([]byte(line))
	if len(msgs) != 2 || msgs[0].Kind != MessageText || msgs[1].Kind != MessageToolCall {
		t.Fatalf("expected text + tool_call, got %+v", msgs)
	}
	if msgs[1].ToolName != "Bash" {
		t.Fatalf("bad tool name: %+v", msgs[1])
	}
}

func TestOpenCodeParser_Error(t *testing.T) {
	line := `{"type":"error","timestamp":1780045970590,"sessionID":"ses_x","error":{"name":"UnknownError","data":{"message":"Unexpected server error."}}}`
	msgs, _ := (OpenCodeParser{}).ParseLine([]byte(line))
	if len(msgs) != 1 || msgs[0].Kind != MessageError || msgs[0].Text != "Unexpected server error." {
		t.Fatalf("expected error message, got %+v", msgs)
	}
}

func TestParserFor(t *testing.T) {
	for _, name := range []string{"codex", "claude", "claude-code", "opencode"} {
		if _, ok := ParserFor(name); !ok {
			t.Fatalf("expected parser for %q", name)
		}
	}
	if _, ok := ParserFor("unknown"); ok {
		t.Fatal("expected no parser for unknown executor")
	}
}
