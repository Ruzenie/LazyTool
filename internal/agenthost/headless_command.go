package agenthost

import (
	"github.com/google/uuid"
)

// headlessCommand describes how to launch one turn of a structured headless run.
type headlessCommand struct {
	name string
	args []string
}

// buildHeadlessCommand assembles the CLI invocation for one turn.
//
// resume is empty for the first turn and carries the provider session id for
// follow-up turns. Permissions follow the agreed "auto-adapt" policy: Claude
// runs with acceptEdits, Codex/OpenCode with a workspace-write sandbox.
func buildHeadlessCommand(executor, prompt, resume string) (headlessCommand, string) {
	switch normalizeExecutor(executor) {
	case "claude":
		// Claude uses a client-supplied session id so we can resume deterministically.
		sessionID := resume
		args := []string{
			"-p", prompt,
			"--output-format", "stream-json",
			"--verbose",
			"--permission-mode", "acceptEdits",
		}
		if resume == "" {
			sessionID = uuid.NewString()
			args = append(args, "--session-id", sessionID)
		} else {
			args = append(args, "--resume", resume)
		}
		return headlessCommand{name: "claude", args: args}, sessionID
	case "codex":
		// Shared flags must precede the `resume` subcommand; codex rejects them
		// when placed after it.
		base := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", "workspace-write"}
		if resume == "" {
			return headlessCommand{name: "codex", args: append(base, prompt)}, ""
		}
		args := append(base, "resume", resume, prompt)
		return headlessCommand{name: "codex", args: args}, resume
	case "opencode":
		args := []string{"run", prompt, "--format", "json"}
		if resume != "" {
			args = append(args, "--session", resume)
		}
		return headlessCommand{name: "opencode", args: args}, resume
	default:
		return headlessCommand{}, ""
	}
}

// sessionIDFromLine extracts the provider session id from a parser's raw event
// line, so follow-up turns can resume. Returns "" when the line has none.
func sessionIDFromLine(executor string, line []byte) string {
	switch normalizeExecutor(executor) {
	case "codex":
		return extractJSONField(line, "thread_id")
	case "claude":
		return extractJSONField(line, "session_id")
	case "opencode":
		return extractJSONField(line, "sessionID")
	default:
		return ""
	}
}
