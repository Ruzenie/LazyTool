package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestNormalizeAgentActionsAllowsAutomationRequest(t *testing.T) {
	actions := normalizeAgentActions([]AgentAction{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "browser.open_url",
				"url":        "https://example.com",
				"target":     "Google Chrome",
			},
		},
	})
	if len(actions) != 1 {
		t.Fatalf("expected one action, got %#v", actions)
	}
	if actions[0].Type != "automation_request" {
		t.Fatalf("bad type %s", actions[0].Type)
	}
	if actions[0].Payload["capability"] != "browser.open_url" {
		t.Fatalf("bad capability payload %#v", actions[0].Payload)
	}
	if actions[0].Payload["url"] != "https://example.com" {
		t.Fatalf("bad url payload %#v", actions[0].Payload)
	}
	if actions[0].Payload["target"] != "Google Chrome" {
		t.Fatalf("bad target payload %#v", actions[0].Payload)
	}
}

func TestFilterAgentActionsDropsUnmentionedLarkSearch(t *testing.T) {
	actions := filterAgentActionsForMessage("帮我找下实验一", []AgentAction{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "lark.open_search",
				"query":      "实验一",
			},
		},
	})
	if len(actions) != 0 {
		t.Fatalf("unexpected lark action: %#v", actions)
	}
}

func TestFilterAgentActionsAllowsExplicitLarkSearch(t *testing.T) {
	actions := filterAgentActionsForMessage("帮我在飞书里搜索实验一", []AgentAction{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "lark.open_search",
				"query":      "实验一",
			},
		},
	})
	if len(actions) != 1 || actions[0].Payload["capability"] != "lark.open_search" {
		t.Fatalf("expected explicit lark action, got %#v", actions)
	}
}

func TestHeuristicAgentResponseForOpenURL(t *testing.T) {
	resp := heuristicAgentResponse("用浏览器打开 https://example.com")
	found := false
	for _, action := range resp.Actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "browser.open_url" {
			found = true
			if action.Payload["url"] != "https://example.com" {
				t.Fatalf("bad url payload %#v", action.Payload)
			}
		}
	}
	if !found {
		t.Fatalf("missing browser automation action: %#v", resp.Actions)
	}
}

func TestFirstURLExtractsAdjacentURL(t *testing.T) {
	if got := firstURL("用浏览器打开https://example.com。"); got != "https://example.com" {
		t.Fatalf("expected adjacent URL, got %q", got)
	}
}

func TestFirstURLTrimsTrailingClosingPunctuation(t *testing.T) {
	if got := firstURL("打开 https://example.com)"); got != "https://example.com" {
		t.Fatalf("expected trimmed URL, got %q", got)
	}
}

func TestFirstURLRejectsMissingHost(t *testing.T) {
	if got := firstURL("打开 https://"); got != "" {
		t.Fatalf("expected invalid URL to be rejected, got %q", got)
	}
}

func TestHeuristicAgentResponseDoesNotOpenMalformedURL(t *testing.T) {
	resp := heuristicAgentResponse("打开 https://")
	if hasBrowserOpenURLAction(resp.Actions) {
		t.Fatalf("unexpected browser automation action: %#v", resp.Actions)
	}
}

func TestHeuristicAgentResponseDoesNotTreatAPISettingsAsURL(t *testing.T) {
	resp := heuristicAgentResponse("打开 API 设置")
	if hasBrowserOpenURLAction(resp.Actions) {
		t.Fatalf("unexpected browser automation action: %#v", resp.Actions)
	}
}

func TestHeuristicAgentResponseForOpenFeishu(t *testing.T) {
	resp := heuristicAgentResponse("打开飞书")
	for _, action := range resp.Actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "macos.open_app" {
			if action.Payload["target"] != "飞书" {
				t.Fatalf("bad target payload %#v", action.Payload)
			}
			return
		}
	}
	t.Fatalf("missing Feishu automation action: %#v", resp.Actions)
}

func TestShouldPerformAgentSearchForLookupRequest(t *testing.T) {
	if !shouldPerformAgentSearch("搜索最近讨论里的索引方案") {
		t.Fatal("expected search request to enable agent search")
	}
	if !shouldPerformAgentSearch("帮我查一下最近失败的任务") {
		t.Fatal("expected lookup request to enable agent search")
	}
	if !shouldPerformAgentSearch("帮我找下实验一") {
		t.Fatal("expected shortened lookup request to enable agent search")
	}
	if !shouldPerformAgentSearch("帮我看下实验一在哪") {
		t.Fatal("expected location lookup request to enable agent search")
	}
	if !shouldPerformAgentSearch("实验一在哪里") {
		t.Fatal("expected where lookup request to enable agent search")
	}
	if !shouldPerformAgentSearch("实验一的位置") {
		t.Fatal("expected position lookup request to enable agent search")
	}
}

func TestShouldPerformAgentSearchSkipsOperationalRequest(t *testing.T) {
	if shouldPerformAgentSearch("打开 API 设置") {
		t.Fatal("settings navigation must not enable agent search")
	}
	if shouldPerformAgentSearch("关闭飞书") {
		t.Fatal("process control must not enable agent search")
	}
}

func TestAgentSearchResponseUsesSearchStoreHits(t *testing.T) {
	store, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := search.Source{ID: "docs", Type: search.SourceFolder, Title: "Docs", Path: "/tmp", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := search.Document{ID: "doc1", SourceID: source.ID, URI: "file:///tmp/search.md", Title: "search.md", ContentHash: "h1", ModifiedAt: time.Now()}
	if err := store.ReplaceDocument(document, []search.Chunk{{ID: "chunk1", DocumentID: document.ID, Text: "FTS5 支持本地搜索引用"}}); err != nil {
		t.Fatal(err)
	}
	server := &Server{searchStore: store}

	response, ok := server.agentSearchResponse("搜索 FTS5 本地搜索")

	if !ok {
		t.Fatal("expected search response")
	}
	if !response.SearchPerformed || len(response.Knowledge) != 1 {
		t.Fatalf("bad search response: %#v", response)
	}
	if len(response.Actions) != 0 {
		t.Fatalf("search response should not include app actions: %#v", response.Actions)
	}
}

func TestAgentChatUsesSearchPipelineWithoutExplicitSearchWord(t *testing.T) {
	store, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := search.Source{ID: "docs", Type: search.SourceFolder, Title: "Docs", Path: "/tmp", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := search.Document{ID: "doc1", SourceID: source.ID, URI: "file:///tmp/experiment.md", Title: "实验一说明", ContentHash: "h1", ModifiedAt: time.Now()}
	if err := store.ReplaceDocument(document, []search.Chunk{{ID: "chunk1", DocumentID: document.ID, Text: "实验一文件在 /Users/ruzenie/Documents/实验一.md"}}); err != nil {
		t.Fatal(err)
	}
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	llm := &discussionMockLLM{
		responses: []string{`{"queries":["实验一","实验一 文件"]}`},
	}
	server := &Server{
		store:       coreStore,
		searchStore: store,
		llmClient:   llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Search: config.SearchConfig{
				DeepSearchEnabled:     true,
				QueryExpansionEnabled: true,
			},
		},
	}
	body, err := json.Marshal(AgentChatRequest{Message: "帮我定位实验一"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.AgentChat(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response AgentChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.SearchPerformed {
		t.Fatalf("expected routed search, got %#v", response)
	}
	if len(response.Actions) != 0 {
		t.Fatalf("search response should not return app actions: %#v", response.Actions)
	}
	if len(response.Knowledge) == 0 || !strings.Contains(response.Knowledge[0].Content, "实验一") {
		t.Fatalf("expected search evidence for experiment, got %#v", response.Knowledge)
	}
	if response.Knowledge[0].URI != "file:///tmp/experiment.md" {
		t.Fatalf("expected knowledge item to carry the document URI for opening, got %q", response.Knowledge[0].URI)
	}
	for _, call := range llm.lastCalls() {
		if strings.Contains(call.system, "意图路由") {
			t.Fatalf("search route should not call legacy LLM intent routing, got %#v", call)
		}
	}
}

func TestAgentChatUsesAIQueryUnderstandingInStandardSearch(t *testing.T) {
	store, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	llm := &discussionMockLLM{
		responses: []string{`{"queries":["实验一","实验一 文件"]}`},
	}
	server := &Server{
		store:       coreStore,
		searchStore: store,
		llmClient:   llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent:  config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Search: config.SearchConfig{DeepSearchEnabled: false, QueryExpansionEnabled: true},
		},
	}
	body, err := json.Marshal(AgentChatRequest{Message: "帮我定位实验一"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.AgentChat(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response AgentChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.SearchPerformed {
		t.Fatalf("standard search should work with deep search off, got %#v", response)
	}
	hasQueryUnderstanding := false
	for _, call := range llm.lastCalls() {
		if strings.Contains(call.system, "意图路由") {
			t.Fatalf("standard search route should not need LLM intent routing, got %#v", call)
		}
		if strings.Contains(call.system, "查询理解器") {
			hasQueryUnderstanding = true
		}
	}
	if !hasQueryUnderstanding {
		t.Fatalf("standard search should allow AI query understanding, got %#v", llm.lastCalls())
	}
}

func TestAgentChatRoutesStopOtherAppsToActionNotSearch(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveDevice(core.Device{
		ID:       "local-mac",
		Name:     "开发 Mac",
		Platform: "macos",
		Status:   "online",
		Meta:     `{"Apps":[{"Name":"Safari","PID":123,"IsFront":false},{"Name":"LazyTool","PID":456,"IsFront":true}]}`,
	}); err != nil {
		t.Fatal(err)
	}
	server := &Server{store: coreStore}
	body, _ := json.Marshal(AgentChatRequest{Message: "停止其他应用"})
	rr := httptest.NewRecorder()

	server.AgentChat(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var response AgentChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.SearchPerformed {
		t.Fatalf("action request must not search: %#v", response)
	}
	if len(response.Actions) == 0 {
		t.Fatalf("expected confirmation/navigation action, got %#v", response)
	}
}

func TestAgentChatMixedSearchThenActionReturnsPlanAndNoDirectKill(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		store:              coreStore,
		searchStore:        searchStore,
		discussionSessions: discussion.NewSessionStore(),
	}
	source := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := server.indexAppSearchSource(context.Background(), searchStore, source); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(AgentChatRequest{Message: "找一下工具模块然后打开设置"})
	rr := httptest.NewRecorder()

	server.AgentChat(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var response AgentChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentMixed) || len(response.Plan) < 2 {
		t.Fatalf("expected mixed plan, got %#v", response)
	}
	if hasAction(response.Actions, "confirm_kill_process", "") {
		t.Fatalf("mixed request should not directly create destructive action: %#v", response.Actions)
	}
}

func TestHeuristicAgentResponseDoesNotNavigateHomeForAmbiguousPrompt(t *testing.T) {
	resp := heuristicAgentResponse("帮我定位实验一")
	if len(resp.Actions) != 0 {
		t.Fatalf("ambiguous fallback should not navigate home: %#v", resp.Actions)
	}
}

func TestSaveProviderSetsAgentDefaultWhenAgentConfigIsNotReady(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{},
		},
		cfgPath: cfgPath,
	}

	err := server.saveProviderLocked("deepseek", config.Provider{
		APIKey:       "sk-test",
		BaseURL:      "https://api.deepseek.com",
		DefaultModel: "deepseek-chat",
		Protocol:     "openai_chat_completions",
	})

	if err != nil {
		t.Fatal(err)
	}
	if server.cfg.Agent.Provider != "deepseek" {
		t.Fatalf("expected provider deepseek, got %q", server.cfg.Agent.Provider)
	}
	if server.cfg.Agent.Model != "deepseek-chat" {
		t.Fatalf("expected model deepseek-chat, got %q", server.cfg.Agent.Model)
	}
	if response := agentConfigResponse(server.cfg.Agent, server.cfg.Providers); !response.Ready {
		t.Fatalf("expected agent config to be ready, got %#v", response)
	}
}

func TestSaveProviderDoesNotOverwriteReadyAgentConfig(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"openai": {
					APIKey:       "sk-existing",
					BaseURL:      "https://api.openai.com/v1",
					DefaultModel: "gpt-4o",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "openai", Model: "gpt-4o"},
		},
		cfgPath: cfgPath,
	}

	err := server.saveProviderLocked("deepseek", config.Provider{
		APIKey:       "sk-test",
		BaseURL:      "https://api.deepseek.com",
		DefaultModel: "deepseek-chat",
		Protocol:     "openai_chat_completions",
	})

	if err != nil {
		t.Fatal(err)
	}
	if server.cfg.Agent.Provider != "openai" {
		t.Fatalf("expected provider openai to remain selected, got %q", server.cfg.Agent.Provider)
	}
	if server.cfg.Agent.Model != "gpt-4o" {
		t.Fatalf("expected model gpt-4o to remain selected, got %q", server.cfg.Agent.Model)
	}
}

func TestUpsertProviderCanExplicitlySetAgentDefault(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {
					APIKey:       "sk-existing",
					BaseURL:      "https://api.deepseek.com",
					DefaultModel: "deepseek-v4-flash",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-v4-flash"},
		},
		cfgPath: cfgPath,
	}
	body, err := json.Marshal(map[string]any{
		"api_key":              "sk-updated",
		"base_url":             "https://api.deepseek.com",
		"default_model":        "deepseek-v4-pro",
		"protocol":             "openai_chat_completions",
		"models":               []string{"deepseek-v4-pro", "deepseek-v4-flash"},
		"set_as_agent_default": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/api/providers/deepseek", bytes.NewReader(body))
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("name", "deepseek")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))
	rr := httptest.NewRecorder()

	server.UpsertProvider(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	if server.cfg.Agent.Provider != "deepseek" {
		t.Fatalf("expected provider deepseek, got %q", server.cfg.Agent.Provider)
	}
	if server.cfg.Agent.Model != "deepseek-v4-pro" {
		t.Fatalf("expected model deepseek-v4-pro, got %q", server.cfg.Agent.Model)
	}
}

func TestEnsureAgentDefaultFromProvidersRepairsExistingConfig(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {
					APIKey:       "sk-test",
					BaseURL:      "https://api.deepseek.com",
					DefaultModel: "deepseek-chat",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "ds", Model: "deepseek-v4-flash"},
		},
		cfgPath: cfgPath,
	}

	changed, err := server.ensureAgentDefaultFromProvidersLocked()

	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected existing invalid agent config to be repaired")
	}
	if server.cfg.Agent.Provider != "deepseek" {
		t.Fatalf("expected provider deepseek, got %q", server.cfg.Agent.Provider)
	}
	if server.cfg.Agent.Model != "deepseek-chat" {
		t.Fatalf("expected model deepseek-chat, got %q", server.cfg.Agent.Model)
	}
}

func hasBrowserOpenURLAction(actions []AgentAction) bool {
	for _, action := range actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "browser.open_url" {
			return true
		}
	}
	return false
}
