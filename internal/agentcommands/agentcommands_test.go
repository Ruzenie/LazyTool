package agentcommands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseNativeHelpCommandsUsesCLIHelpOutput(t *testing.T) {
	helpText := `Codex CLI

Commands:
  plugin          Manage Codex plugins
  resume          Resume a previous interactive session
  help            Print this message

Options:
  -h, --help      Print help
`
	items := ParseNativeHelpCommands("codex", helpText)
	if !containsCommand(items, "/plugin") {
		t.Fatalf("expected /plugin from help output, got %#v", items)
	}
	if !containsCommand(items, "/resume") {
		t.Fatalf("expected /resume from help output, got %#v", items)
	}
}

func TestDiscoverReadsNativeSessionAndCommandFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeTestFile(t, filepath.Join(home, ".codex", "session_index.jsonl"), `{"id":"s1"}`)
	writeTestFile(t, filepath.Join(home, ".codex", "plugins", "cache", "demo", "commands", "deploy.md"), "# Deploy\n")

	items := Discover("codex", "")
	if !containsCommand(items, "/resume") {
		t.Fatalf("expected /resume from session history, got %#v", items)
	}
	if !containsCommand(items, "/deploy") {
		t.Fatalf("expected /deploy from command file, got %#v", items)
	}
}

func containsCommand(items []Suggestion, command string) bool {
	for _, item := range items {
		if item.Command == command {
			return true
		}
	}
	return false
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimSpace(content)), 0o644); err != nil {
		t.Fatal(err)
	}
}
