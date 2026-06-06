package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentcommands"
)

func TestListAgentCommandsHandlerReadsNativeSessionAndCommandFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeAgentCommandTestFile(t, filepath.Join(home, ".codex", "session_index.jsonl"), `{"id":"s1"}`)
	writeAgentCommandTestFile(t, filepath.Join(home, ".codex", "plugins", "cache", "demo", "commands", "deploy.md"), "# Deploy\n")

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/agent-commands?executor=codex", nil)

	ListAgentCommandsHandler()(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var items []agentcommands.Suggestion
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if !containsAgentCommand(items, "/resume") {
		t.Fatalf("expected /resume from session history, got %#v", items)
	}
	if !containsAgentCommand(items, "/deploy") {
		t.Fatalf("expected /deploy from command file, got %#v", items)
	}
}

func containsAgentCommand(items []agentcommands.Suggestion, command string) bool {
	for _, item := range items {
		if item.Command == command {
			return true
		}
	}
	return false
}

func writeAgentCommandTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimSpace(content)), 0o644); err != nil {
		t.Fatal(err)
	}
}
