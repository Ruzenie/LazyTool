package agenthost

import (
	"strings"
	"testing"
)

func TestBuildHeadlessCommand_CodexResumeFlagOrder(t *testing.T) {
	// First turn: no resume.
	cmd, sid := buildHeadlessCommand("codex", "hello", "")
	if cmd.name != "codex" {
		t.Fatalf("name = %q", cmd.name)
	}
	if sid != "" {
		t.Fatalf("first turn should have no session id, got %q", sid)
	}
	joined := strings.Join(cmd.args, " ")
	if !strings.HasPrefix(joined, "exec --json --skip-git-repo-check --sandbox workspace-write") {
		t.Fatalf("unexpected first-turn args: %v", cmd.args)
	}
	if cmd.args[len(cmd.args)-1] != "hello" {
		t.Fatalf("prompt should be last arg: %v", cmd.args)
	}

	// Resume turn: --sandbox must come BEFORE the resume subcommand.
	cmd, sid = buildHeadlessCommand("codex", "again", "thread-1")
	if sid != "thread-1" {
		t.Fatalf("resume should echo session id, got %q", sid)
	}
	sandboxIdx := indexOf(cmd.args, "--sandbox")
	resumeIdx := indexOf(cmd.args, "resume")
	if sandboxIdx < 0 || resumeIdx < 0 || sandboxIdx > resumeIdx {
		t.Fatalf("--sandbox must precede resume; args=%v", cmd.args)
	}
	if indexOf(cmd.args, "thread-1") != resumeIdx+1 {
		t.Fatalf("session id must follow resume; args=%v", cmd.args)
	}
}

func TestBuildHeadlessCommand_Claude(t *testing.T) {
	// First turn assigns a session id via --session-id.
	cmd, sid := buildHeadlessCommand("claude-code", "hi", "")
	if cmd.name != "claude" {
		t.Fatalf("name = %q", cmd.name)
	}
	if sid == "" || indexOf(cmd.args, "--session-id") < 0 {
		t.Fatalf("first turn should set --session-id; args=%v sid=%q", cmd.args, sid)
	}
	// Resume turn uses --resume with the prior id.
	cmd, sid = buildHeadlessCommand("claude-code", "more", "sess-9")
	if sid != "sess-9" || indexOf(cmd.args, "--resume") < 0 {
		t.Fatalf("resume turn should use --resume; args=%v", cmd.args)
	}
	if indexOf(cmd.args, "--session-id") >= 0 {
		t.Fatalf("resume turn should not re-assign session id; args=%v", cmd.args)
	}
}

func indexOf(items []string, target string) int {
	for i, v := range items {
		if v == target {
			return i
		}
	}
	return -1
}
