package api

import "testing"

func TestResolveAppModulesFindsSearchAndTools(t *testing.T) {
	searchMatches := ResolveAppModules("帮我看下 lazytool 的搜索模块")
	if len(searchMatches) == 0 || searchMatches[0].ID != "search" {
		t.Fatalf("search module not resolved: %#v", searchMatches)
	}

	toolMatches := ResolveAppModules("帮我看下 lazytool 的工具模块")
	if len(toolMatches) == 0 || toolMatches[0].ID != "tools" {
		t.Fatalf("tools module not resolved: %#v", toolMatches)
	}
}

func TestAppModuleSearchDocumentContainsFilesRoutesAndSettings(t *testing.T) {
	module, ok := AppModuleByID("tools")
	if !ok {
		t.Fatal("tools module missing")
	}

	body := module.SearchText()
	for _, want := range []string{"internal/tools/registry.go", "internal/api/tools.go", "/api/tools/preview", "工具审计"} {
		if !containsAny(body, want) {
			t.Fatalf("module search text missing %q: %s", want, body)
		}
	}
}
