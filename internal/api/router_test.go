package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUserAutomationDirectoryUsesTestTempDirectory(t *testing.T) {
	t.Setenv("LAZYTOOL_APP_SUPPORT_DIR", "")

	dir := userAutomationDirectory()

	if !strings.Contains(dir, filepath.Join(os.TempDir(), "LazyTool-tests")) {
		t.Fatalf("userAutomationDirectory() = %q, want test temp directory", dir)
	}
}

func TestUserAutomationDirectoryAllowsExplicitOverride(t *testing.T) {
	expected := filepath.Join(t.TempDir(), "support")
	t.Setenv("LAZYTOOL_APP_SUPPORT_DIR", expected)

	if got := userAutomationDirectory(); got != expected {
		t.Fatalf("userAutomationDirectory() = %q, want %q", got, expected)
	}
}
