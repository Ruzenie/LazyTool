package api

import (
	"testing"
	"time"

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

func hasBrowserOpenURLAction(actions []AgentAction) bool {
	for _, action := range actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "browser.open_url" {
			return true
		}
	}
	return false
}
