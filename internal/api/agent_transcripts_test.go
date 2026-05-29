package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCodexTranscriptMatchesByCwdAndExtractsConversation(t *testing.T) {
	home := t.TempDir()
	workdir := t.TempDir()
	day := filepath.Join(home, ".codex", "sessions", "2026", "05", "29")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	// A non-matching session in a different cwd must be ignored.
	writeLines(t, filepath.Join(day, "rollout-other.jsonl"), []string{
		`{"type":"session_meta","payload":{"cwd":"/somewhere/else","timestamp":"2026-05-29T10:00:00Z"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"不该出现"}]}}`,
	})
	writeLines(t, filepath.Join(day, "rollout-match.jsonl"), []string{
		`{"type":"session_meta","payload":{"cwd":"` + workdir + `","timestamp":"2026-05-29T12:00:00Z"}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>\n忽略我"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"阅读这个项目"}]}}`,
		`{"type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"好的，开始读。"}]}}`,
	})

	got := codexTranscript(home, workdir, time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC))
	if !strings.Contains(got, "User: 阅读这个项目") || !strings.Contains(got, "Assistant: 好的，开始读。") {
		t.Fatalf("unexpected transcript: %q", got)
	}
	if strings.Contains(got, "不该出现") || strings.Contains(got, "忽略我") {
		t.Fatalf("transcript leaked non-matching or synthetic content: %q", got)
	}
}

func TestClaudeTranscriptMatchesByCwdField(t *testing.T) {
	home := t.TempDir()
	workdir := t.TempDir()
	dir := filepath.Join(home, ".claude", "projects", claudeSlug(workdir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeLines(t, filepath.Join(dir, "session.jsonl"), []string{
		`{"type":"user","cwd":"` + workdir + `","message":{"role":"user","content":"优化性能"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"先看项目结构。"}]}}`,
	})

	got := claudeTranscript(home, workdir, time.Now())
	if !strings.Contains(got, "User: 优化性能") || !strings.Contains(got, "Assistant: 先看项目结构。") {
		t.Fatalf("unexpected claude transcript: %q", got)
	}
}

func TestResolveNativeTranscriptUnknownExecutor(t *testing.T) {
	if got := resolveNativeTranscript("opencode", "/tmp", time.Now()); got != "" {
		t.Fatalf("expected empty for unsupported executor, got %q", got)
	}
}

func writeLines(t *testing.T, path string, lines []string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}
