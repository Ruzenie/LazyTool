package api

import (
	"github.com/go-chi/chi/v5"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRouterRegistersCriticalAPIRoutes(t *testing.T) {
	router := (&Server{}).Router()
	tests := []struct {
		method string
		path   string
	}{
		{method: "POST", path: "/api/agent/turns/stream"},
		{method: "POST", path: "/api/agent/chat"},
		{method: "POST", path: "/api/agent/search-stream"},
		{method: "POST", path: "/api/automation/preview"},
		{method: "POST", path: "/api/automation/execute"},
		{method: "POST", path: "/api/research/runs"},
		{method: "GET", path: "/api/research/runs/research-1/events"},
		{method: "GET", path: "/api/discussions"},
		{method: "POST", path: "/api/discussions"},
		{method: "POST", path: "/api/search/query"},
		{method: "GET", path: "/api/agent-commands"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rctx := chi.NewRouteContext()
			if !router.Match(rctx, tt.method, tt.path) {
				t.Fatalf("route not registered: %s %s", tt.method, tt.path)
			}
		})
	}
}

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
