package api

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// maxTranscriptFieldChars caps a single message body in a stored transcript.
	maxTranscriptFieldChars = 4_000
	// maxTranscriptOutputChars caps the whole stored transcript.
	maxTranscriptOutputChars = 50_000
)

// resolveNativeTranscript builds a clean conversation transcript for a terminal
// session by reading the agent CLI's own structured session log, instead of the
// raw PTY byte stream (which is full of ANSI escapes for the full-screen TUI and
// is unreadable). Returns "" if no matching session file can be found, letting
// the caller fall back to a metadata summary.
func resolveNativeTranscript(executor, workdir string, startedAt time.Time) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	switch strings.TrimSpace(executor) {
	case "codex":
		return codexTranscript(home, workdir, startedAt)
	case "claude", "claude-code":
		return claudeTranscript(home, workdir, startedAt)
	default:
		return ""
	}
}

// canonPath resolves symlinks (e.g. /tmp -> /private/tmp) so workdir comparisons
// are reliable. Falls back to a cleaned path when the target does not exist.
func canonPath(p string) string {
	if p == "" {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return filepath.Clean(p)
}

// codexTranscript finds the rollout file whose session_meta.cwd matches workdir
// and whose start time is closest to (and not long before) startedAt.
func codexTranscript(home, workdir string, startedAt time.Time) string {
	root := filepath.Join(home, ".codex", "sessions")
	wantCwd := canonPath(workdir)

	type candidate struct {
		path  string
		start time.Time
	}
	var best *candidate

	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		cwd, start, ok := codexSessionMeta(path)
		if !ok || canonPath(cwd) != wantCwd {
			return nil
		}
		// Prefer the file whose start is nearest the session start; tolerate the
		// rollout being created a little before/after our recorded startedAt.
		if best == nil || absDuration(start.Sub(startedAt)) < absDuration(best.start.Sub(startedAt)) {
			best = &candidate{path: path, start: start}
		}
		return nil
	})

	if best == nil {
		return ""
	}
	return parseCodexConversation(best.path)
}

// codexSessionMeta reads the first line (session_meta) for cwd and start time.
func codexSessionMeta(path string) (cwd string, start time.Time, ok bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", time.Time{}, false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	if !scanner.Scan() {
		return "", time.Time{}, false
	}
	var meta struct {
		Type    string `json:"type"`
		Payload struct {
			Cwd       string `json:"cwd"`
			Timestamp string `json:"timestamp"`
		} `json:"payload"`
	}
	if err := json.Unmarshal(scanner.Bytes(), &meta); err != nil || meta.Type != "session_meta" {
		return "", time.Time{}, false
	}
	t, _ := time.Parse(time.RFC3339, meta.Payload.Timestamp)
	return meta.Payload.Cwd, t, meta.Payload.Cwd != ""
}

func absDuration(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

// parseCodexConversation extracts readable user/assistant turns from a rollout
// file. Synthetic context (environment/permissions wrappers, tool noise) is
// skipped so the stored transcript reads like the real conversation.
func parseCodexConversation(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	var b strings.Builder
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var line struct {
			Type    string `json:"type"`
			Payload struct {
				Type    string `json:"type"`
				Role    string `json:"role"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"payload"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			continue
		}
		if line.Type != "response_item" || line.Payload.Type != "message" {
			continue
		}
		role := line.Payload.Role
		if role != "user" && role != "assistant" {
			continue
		}
		var text strings.Builder
		for _, c := range line.Payload.Content {
			text.WriteString(c.Text)
		}
		body := strings.TrimSpace(text.String())
		if body == "" || isSyntheticContext(body) {
			continue
		}
		appendTurn(&b, role, body)
		if b.Len() > maxTranscriptOutputChars {
			b.WriteString("\n[... 输出过长，已截断 ...]")
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// isSyntheticContext detects the injected wrapper messages the CLI sends to the
// model (environment context, permission instructions) that are not part of the
// human-visible conversation.
func isSyntheticContext(body string) bool {
	prefixes := []string{
		"<environment_context>",
		"<permissions instructions>",
		"<user_instructions>",
		"# AGENTS.md",
	}
	for _, p := range prefixes {
		if strings.HasPrefix(body, p) {
			return true
		}
	}
	return false
}

func appendTurn(b *strings.Builder, role, body string) {
	label := "Assistant"
	if role == "user" {
		label = "User"
	}
	b.WriteString(label)
	b.WriteString(": ")
	b.WriteString(clampText(body, maxTranscriptFieldChars))
	b.WriteString("\n")
}

// claudeTranscript locates the claude session log for workdir. Claude stores
// logs under ~/.claude/projects/<slug>/<uuid>.jsonl, where the slug is a lossy
// encoding of the cwd (every non path-safe char becomes '-'), so we narrow by
// slug then confirm via the exact cwd field inside each file.
func claudeTranscript(home, workdir string, startedAt time.Time) string {
	wantCwd := canonPath(workdir)
	projects := filepath.Join(home, ".claude", "projects")
	dir := filepath.Join(projects, claudeSlug(workdir))

	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	// If the slug directory is missing or empty, the lossy encoding may differ;
	// fall back to scanning all project dirs (bounded, cheap on metadata).
	if len(files) == 0 {
		all, _ := filepath.Glob(filepath.Join(projects, "*", "*.jsonl"))
		files = all
	}

	type candidate struct {
		path  string
		mtime time.Time
	}
	var best *candidate
	for _, path := range files {
		cwd, ok := claudeFileCwd(path)
		if !ok || canonPath(cwd) != wantCwd {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if best == nil || absDuration(info.ModTime().Sub(startedAt)) < absDuration(best.mtime.Sub(startedAt)) {
			best = &candidate{path: path, mtime: info.ModTime()}
		}
	}
	if best == nil {
		return ""
	}
	return parseClaudeConversation(best.path)
}

// claudeSlug mirrors claude's project-dir encoding: replace every character that
// is not a letter or digit with '-'.
func claudeSlug(path string) string {
	var b strings.Builder
	for _, r := range path {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	return b.String()
}

// claudeFileCwd reads the first line that carries a cwd field.
func claudeFileCwd(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for i := 0; i < 50 && scanner.Scan(); i++ {
		var line struct {
			Cwd string `json:"cwd"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err == nil && line.Cwd != "" {
			return line.Cwd, true
		}
	}
	return "", false
}

// parseClaudeConversation extracts user/assistant text turns from a claude log.
func parseClaudeConversation(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	var b strings.Builder
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		var line struct {
			Type    string `json:"type"`
			Message struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil {
			continue
		}
		if line.Type != "user" && line.Type != "assistant" {
			continue
		}
		body := strings.TrimSpace(claudeContentText(line.Message.Content))
		if body == "" || isSyntheticContext(body) {
			continue
		}
		appendTurn(&b, line.Message.Role, body)
		if b.Len() > maxTranscriptOutputChars {
			b.WriteString("\n[... 输出过长，已截断 ...]")
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// claudeContentText handles claude's content field, which is either a plain
// string or an array of typed blocks; only text blocks contribute.
func claudeContentText(raw json.RawMessage) string {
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
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return ""
	}
	var b strings.Builder
	for _, blk := range blocks {
		if blk.Type == "text" {
			b.WriteString(blk.Text)
		}
	}
	return b.String()
}
