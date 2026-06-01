package api

import "testing"

func TestRouteAgentRequestClassifiesCorePipelines(t *testing.T) {
	cases := []struct {
		message string
		intent  AgentPipelineIntent
	}{
		{"帮我看下 LazyTool 的工具模块", AgentIntentSearch},
		{"停止其他应用", AgentIntentAction},
		{"发起一个讨论评审搜索方案", AgentIntentWorkflow},
		{"解释一下 BM25 是什么", AgentIntentQA},
		{"找一下搜索模块然后打开设置", AgentIntentMixed},
	}
	for _, tc := range cases {
		route := RouteAgentRequest(tc.message)
		if route.Intent != tc.intent {
			t.Fatalf("%q intent = %s, want %s route=%#v", tc.message, route.Intent, tc.intent, route)
		}
	}
}

func TestRouteAgentRequestIncludesResolvedModules(t *testing.T) {
	route := RouteAgentRequest("帮我看下 LazyTool 的工具模块")
	if len(route.Modules) == 0 || route.Modules[0].ID != "tools" {
		t.Fatalf("expected tools module, got %#v", route.Modules)
	}
}

func TestRouteAgentRequestActionBeatsSearchForStopRequests(t *testing.T) {
	route := RouteAgentRequest("帮我查一下哪些应用可以停止，然后停止其他应用")
	if route.Intent != AgentIntentMixed {
		t.Fatalf("compound search/action should be mixed, got %#v", route)
	}
	if len(route.Steps) < 2 || route.Steps[0].Intent != AgentIntentSearch || route.Steps[1].Intent != AgentIntentAction {
		t.Fatalf("bad mixed steps: %#v", route.Steps)
	}
}

func TestAgentRouteSearchQueryIncludesModuleEvidenceTerms(t *testing.T) {
	route := RouteAgentRequest("帮我看下 LazyTool 的工具模块")
	query := route.SearchQuery()
	for _, want := range []string{"工具模块", "internal/tools/registry.go", "/api/tools/preview", "tool registry"} {
		if !containsAny(query, want) {
			t.Fatalf("search query missing %q: %s", want, query)
		}
	}
}
