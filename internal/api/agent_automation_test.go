package api

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestNormalizeAgentActionsAllowsAutomationRequest(t *testing.T) {
	actions := normalizeAgentActions([]agentapi.Action{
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

func TestFilterAgentActionsDropsBrowserOpenURLWithoutURL(t *testing.T) {
	// Safety gate: browser.open_url cannot execute without a valid URL, so it
	// is dropped regardless of the message wording.
	actions := filterAgentActionsForMessage("帮我打开那个网页", []agentapi.Action{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "browser.open_url",
				"url":        "",
			},
		},
	})
	if len(actions) != 0 {
		t.Fatalf("expected URL-less browser action dropped, got %#v", actions)
	}
}

func TestFilterAgentActionsKeepsLarkSearchDecidedByRouter(t *testing.T) {
	// The router decides intent; the post-filter no longer re-derives it from
	// phrasing, so a well-formed lark.open_search passes through even when the
	// message does not literally mention 飞书.
	actions := filterAgentActionsForMessage("帮我找下实验一", []agentapi.Action{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "lark.open_search",
				"query":      "实验一",
			},
		},
	})
	if len(actions) != 1 || actions[0].Payload["capability"] != "lark.open_search" {
		t.Fatalf("expected lark action kept, got %#v", actions)
	}
}

func TestFilterAgentActionsAllowsExplicitLarkSearch(t *testing.T) {
	actions := filterAgentActionsForMessage("帮我在飞书里搜索实验一", []agentapi.Action{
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

func TestAgentWorkflowPipelineReturnsDraftJSONAction(t *testing.T) {
	server := &Server{}
	resp := server.runAgentWorkflowPipeline(context.Background(), AgentRoute{
		Intent: AgentIntentWorkflow,
		Query:  "打开飞书再总结待办",
	}, agentapi.ChatRequest{Message: "帮我生成一个打开飞书再总结待办的工作流"})
	if resp.Pipeline != string(AgentIntentWorkflow) {
		t.Fatalf("pipeline = %q, want workflow", resp.Pipeline)
	}
	var action *agentapi.Action
	for index := range resp.Actions {
		if resp.Actions[index].Type == "edit_workflow_draft" {
			action = &resp.Actions[index]
			break
		}
	}
	if action == nil {
		t.Fatalf("missing workflow draft action: %#v", resp.Actions)
	}
	if action.Payload["workflow_json"] == "" {
		t.Fatalf("workflow_json missing from payload: %#v", action.Payload)
	}
	if !strings.Contains(action.Payload["workflow_json"], `"nodes"`) {
		t.Fatalf("workflow_json does not look like workflow: %s", action.Payload["workflow_json"])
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
	if err := store.ReplaceDocument(context.Background(), document, []search.Chunk{{ID: "chunk1", DocumentID: document.ID, Text: "FTS5 支持本地搜索引用"}}); err != nil {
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
	if err := store.ReplaceDocument(context.Background(), document, []search.Chunk{{ID: "chunk1", DocumentID: document.ID, Text: "实验一文件在 /Users/ruzenie/Documents/实验一.md"}}); err != nil {
		t.Fatal(err)
	}
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	llm := &discussionMockLLM{
		responses: []string{`{"intent":"search","query":"实验一"}`, `{"queries":["实验一","实验一 文件"]}`},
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
	body, err := json.Marshal(agentapi.ChatRequest{Message: "帮我定位实验一"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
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
	routedViaLLM := false
	for _, call := range llm.lastCalls() {
		if strings.Contains(call.system, "意图路由") {
			routedViaLLM = true
		}
	}
	if !routedViaLLM {
		t.Fatalf("search should be reached via LLM intent routing, got %#v", llm.lastCalls())
	}
}

func TestAgentChatQARouteDropsDiscussionActionsFromLLMResponse(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{
			`{"intent":"qa","query":"agent 如何落地"}`,
			`{"message":"我来帮你梳理 Agent 落地实践。","actions":[{"type":"navigate","target":"discussion"},{"type":"start_discussion","payload":{"topic":"Agent 落地","max_rounds":"3"}}]}`,
		},
	}
	server := &Server{
		llmClient: llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	body, err := json.Marshal(agentapi.ChatRequest{Message: "agent 如何落地"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentQA) {
		t.Fatalf("expected qa pipeline, got %#v", response)
	}
	if len(response.Actions) != 0 {
		t.Fatalf("qa response must not surface discussion actions: %#v", response.Actions)
	}
	if strings.Contains(response.Message, "start_discussion") || strings.Contains(response.Message, "navigate") {
		t.Fatalf("qa response should not expose action JSON: %q", response.Message)
	}
	calls := llm.lastCalls()
	if len(calls) < 2 {
		t.Fatalf("expected route and qa llm calls, got %#v", calls)
	}
	if !strings.Contains(calls[1].system, "通用问答助手") {
		t.Fatalf("qa route should use the plain qa prompt, got %q", calls[1].system)
	}
	if strings.Contains(calls[1].system, "LazyTool") || strings.Contains(calls[1].prompt, "当前应用知识") {
		t.Fatalf("general qa prompt must not inject app context, system=%q prompt=%q", calls[1].system, calls[1].prompt)
	}
	if strings.Contains(calls[1].system, "start_discussion") || strings.Contains(calls[1].system, "automation_request") {
		t.Fatalf("plain qa prompt must not expose action schema: %q", calls[1].system)
	}
}

func TestAgentChatQARouteUsesPlainAnswer(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{
			`{"intent":"qa","query":"agent 如何落地"}`,
			`Agent 落地可以从场景、工具、权限、记忆和评估闭环开始，小步验证后再扩大自动化范围。`,
		},
	}
	server := &Server{
		llmClient: llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	body, err := json.Marshal(agentapi.ChatRequest{Message: "agent 如何落地"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentQA) {
		t.Fatalf("expected qa pipeline, got %#v", response)
	}
	if response.SearchPerformed {
		t.Fatalf("qa response should not run search: %#v", response)
	}
	if len(response.Actions) != 0 {
		t.Fatalf("qa response must not surface actions: %#v", response.Actions)
	}
	if !strings.Contains(response.Message, "场景") || !strings.Contains(response.Message, "评估闭环") {
		t.Fatalf("expected plain qa answer, got %q", response.Message)
	}
}

func TestAgentChatOfflineQADoesNotSynthesizeDiscussionActions(t *testing.T) {
	server := &Server{}
	body, err := json.Marshal(agentapi.ChatRequest{Message: "agent 方案如何落地"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentQA) {
		t.Fatalf("expected qa pipeline, got %#v", response)
	}
	if len(response.Actions) != 0 {
		t.Fatalf("offline qa must not synthesize discussion actions: %#v", response.Actions)
	}
}

func TestAgentChatActionIntentUsesLLMRouter(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{`{"intent":"action","query":"打开飞书","confidence":0.9}`},
	}
	server := &Server{
		llmClient: llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	body, err := json.Marshal(agentapi.ChatRequest{Message: "打开飞书"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentAction) {
		t.Fatalf("expected action pipeline, got %#v", response)
	}
	for _, action := range response.Actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "macos.open_app" && action.Payload["target"] == "飞书" {
			return
		}
	}
	t.Fatalf("expected Feishu open action, got %#v", response.Actions)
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
		responses: []string{`{"intent":"search","query":"实验一"}`, `{"queries":["实验一","实验一 文件"]}`},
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
	body, err := json.Marshal(agentapi.ChatRequest{Message: "帮我定位实验一"})
	if err != nil {
		t.Fatal(err)
	}
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.SearchPerformed {
		t.Fatalf("standard search should work with deep search off, got %#v", response)
	}
	hasQueryUnderstanding := false
	for _, call := range llm.lastCalls() {
		if strings.Contains(call.system, "查询理解器") {
			hasQueryUnderstanding = true
		}
	}
	if !hasQueryUnderstanding {
		t.Fatalf("standard search should allow AI query understanding, got %#v", llm.lastCalls())
	}
}

func TestAgentChatSearchPlannerUsesBodyFallbackOnlyWhenDeepSearchEnabled(t *testing.T) {
	store, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := search.Source{ID: "docs", Type: search.SourceFolder, Title: "Docs", Path: "/tmp", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := search.Document{
		ID:          "doc-body",
		SourceID:    source.ID,
		URI:         "file:///tmp/notes.md",
		Title:       "notes.md",
		ContentHash: "h",
		ModifiedAt:  time.Now(),
		Metadata: `{
			"kind":"file",
			"index_version":2,
			"relative_path":"notes.md",
			"parent_path":"",
			"file_name":"notes.md",
			"extension":"md"
		}`,
	}
	if err := store.ReplaceDocument(context.Background(), document, []search.Chunk{
		{ID: "chunk-path", DocumentID: document.ID, Ordinal: 0, Heading: "file", Text: "file\nnotes.md"},
		{ID: "chunk-body", DocumentID: document.ID, Ordinal: 1, Heading: "body", Text: "uniquedeepcontenttoken"},
	}); err != nil {
		t.Fatal(err)
	}

	coreStoreOff, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStoreOff.Close()
	deepOffLLM := &discussionMockLLM{
		responses: []string{
			`{"intent":"search","query":"uniquedeepcontenttoken"}`,
			`{"queries":["uniquedeepcontenttoken"]}`,
		},
	}
	deepOff := &Server{
		store:       coreStoreOff,
		searchStore: store,
		llmClient:   deepOffLLM,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent:  config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Search: config.SearchConfig{DeepSearchEnabled: false},
		},
	}
	offBody, _ := json.Marshal(agentapi.ChatRequest{Message: "找 uniquedeepcontenttoken"})
	offRec := httptest.NewRecorder()
	deepOff.Router().ServeHTTP(offRec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(offBody)))
	if offRec.Code != http.StatusOK {
		t.Fatalf("deep off status=%d body=%s", offRec.Code, offRec.Body.String())
	}
	var offResponse agentapi.ChatResponse
	if err := json.Unmarshal(offRec.Body.Bytes(), &offResponse); err != nil {
		t.Fatal(err)
	}
	if len(offResponse.Knowledge) != 0 {
		t.Fatalf("deep-search off must not surface body-only hit: %#v", offResponse)
	}

	coreStoreOn, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStoreOn.Close()
	deepOnLLM := &discussionMockLLM{
		responses: []string{
			`{"intent":"search","query":"uniquedeepcontenttoken"}`,
			`{"queries":["uniquedeepcontenttoken"]}`,
			`{"queries":["uniquedeepcontenttoken"]}`,
			`命中 notes.md [1]`,
		},
	}
	deepOn := &Server{
		store:       coreStoreOn,
		searchStore: store,
		llmClient:   deepOnLLM,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent:  config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Search: config.SearchConfig{DeepSearchEnabled: true},
		},
	}
	onBody, _ := json.Marshal(agentapi.ChatRequest{Message: "找 uniquedeepcontenttoken"})
	onRec := httptest.NewRecorder()
	deepOn.Router().ServeHTTP(onRec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(onBody)))
	if onRec.Code != http.StatusOK {
		t.Fatalf("deep on status=%d body=%s", onRec.Code, onRec.Body.String())
	}
	var onResponse agentapi.ChatResponse
	if err := json.Unmarshal(onRec.Body.Bytes(), &onResponse); err != nil {
		t.Fatal(err)
	}
	if len(onResponse.Knowledge) != 1 || onResponse.Knowledge[0].URI != "file:///tmp/notes.md" {
		t.Fatalf("deep-search on should surface body fallback hit: %#v", onResponse)
	}
	if onResponse.Message != "命中 notes.md [1]" {
		t.Fatalf("deep-search on should use the synthesis response after planned stages, got %q", onResponse.Message)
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
	llm := &discussionMockLLM{
		responses: []string{`{"intent":"action","query":"停止其他应用"}`},
	}
	server := &Server{
		store:     coreStore,
		llmClient: llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	body, _ := json.Marshal(agentapi.ChatRequest{Message: "停止其他应用"})
	rr := httptest.NewRecorder()

	server.Router().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var response agentapi.ChatResponse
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

func TestHeuristicAgentResponseDoesNotNavigateHomeForAmbiguousPrompt(t *testing.T) {
	resp := heuristicAgentResponse("帮我定位实验一")
	if len(resp.Actions) != 0 {
		t.Fatalf("ambiguous fallback should not navigate home: %#v", resp.Actions)
	}
}

func TestUpdateAgentConfigPreservesRuntimeSettings(t *testing.T) {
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
			Agent:  agentRuntimeSettingsFixture("", ""),
			Notify: map[string]config.NotifyConfig{},
		},
		cfgPath: cfgPath,
	}
	_, _, _, err := server.UpdateAgentConfigSelection("deepseek", "deepseek-chat")
	if err != nil {
		t.Fatal(err)
	}
	if server.cfg.Agent.Provider != "deepseek" {
		t.Fatalf("expected provider deepseek, got %q", server.cfg.Agent.Provider)
	}
	if server.cfg.Agent.Model != "deepseek-chat" {
		t.Fatalf("expected model deepseek-chat, got %q", server.cfg.Agent.Model)
	}
	assertAgentRuntimeSettingsPreserved(t, server.cfg.Agent)
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	assertAgentRuntimeSettingsPreserved(t, loaded.Agent)
}

func TestUpdateAgentConfigPreservesYAMLExplicitSmartResearchEscalationFalse(t *testing.T) {
	dir := t.TempDir()
	cfgPath := dir + "/config.yaml"
	if err := os.WriteFile(cfgPath, []byte(`
server:
  port: 8080
  data_dir: ./data
providers:
  deepseek:
    api_key: sk-test
    default_model: deepseek-chat
agent:
  provider: ""
  model: ""
  smart_research_escalation: false
notify: {}
`), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("fixture should load explicit smart_research_escalation false")
	}
	server := &Server{cfg: loaded, cfgPath: cfgPath}
	_, _, _, err = server.UpdateAgentConfigSelection("deepseek", "deepseek-chat")
	if err != nil {
		t.Fatal(err)
	}
	if server.cfg.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("YAML-loaded smart_research_escalation false should survive agent config update")
	}
	reloaded, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.Agent.SmartResearchEscalationEnabled() {
		t.Fatal("YAML-loaded smart_research_escalation false should survive save/load after update")
	}
}

func TestSaveProviderSetsAgentDefaultWhenAgentConfigIsNotReady(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{},
			Agent:     agentRuntimeSettingsFixture("", ""),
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
	assertAgentRuntimeSettingsPreserved(t, server.cfg.Agent)
}

func TestSaveImageProviderDoesNotSetAgentDefault(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{},
			Agent:     agentRuntimeSettingsFixture("", ""),
		},
		cfgPath: cfgPath,
	}

	err := server.saveProviderLocked("openai-image", config.Provider{
		Kind:         "image",
		APIKey:       "sk-test",
		BaseURL:      "https://api.openai.com/v1",
		DefaultModel: "gpt-image-1",
		Protocol:     "openai_images",
	})

	if err != nil {
		t.Fatal(err)
	}
	if server.cfg.Agent.Provider != "" || server.cfg.Agent.Model != "" {
		t.Fatalf("image provider should not become agent default: %#v", server.cfg.Agent)
	}
}

func TestUpdateAgentConfigRejectsImageProvider(t *testing.T) {
	cfgPath := t.TempDir() + "/config.yaml"
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"openai-image": {
					Kind:         "image",
					APIKey:       "sk-test",
					BaseURL:      "https://api.openai.com/v1",
					DefaultModel: "gpt-image-1",
					Protocol:     "openai_images",
				},
			},
			Agent: agentRuntimeSettingsFixture("", ""),
		},
		cfgPath: cfgPath,
	}

	_, _, _, err := server.UpdateAgentConfigSelection("openai-image", "gpt-image-1")
	if err == nil || err.Error() != "agent provider must support chat" {
		t.Fatalf("err=%v", err)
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
			Agent: agentRuntimeSettingsFixture("openai", "gpt-4o"),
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
	assertAgentRuntimeSettingsPreserved(t, server.cfg.Agent)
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
			Agent: agentRuntimeSettingsFixture("deepseek", "deepseek-v4-flash"),
		},
		cfgPath: cfgPath,
	}
	apiKey := "sk-updated"
	_, err := server.UpsertProviderConfig("deepseek", modelproviders.UpsertRequest{
		APIKey:            &apiKey,
		BaseURL:           "https://api.deepseek.com",
		DefaultModel:      "deepseek-v4-pro",
		Protocol:          "openai_chat_completions",
		Models:            []string{"deepseek-v4-pro", "deepseek-v4-flash"},
		SetAsAgentDefault: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if server.cfg.Agent.Provider != "deepseek" {
		t.Fatalf("expected provider deepseek, got %q", server.cfg.Agent.Provider)
	}
	if server.cfg.Agent.Model != "deepseek-v4-pro" {
		t.Fatalf("expected model deepseek-v4-pro, got %q", server.cfg.Agent.Model)
	}
	assertAgentRuntimeSettingsPreserved(t, server.cfg.Agent)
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
			Agent: agentRuntimeSettingsFixture("ds", "deepseek-v4-flash"),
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
	assertAgentRuntimeSettingsPreserved(t, server.cfg.Agent)
}

func agentRuntimeSettingsFixture(provider, model string) config.AgentConfig {
	agent := config.AgentConfig{
		Provider:                 provider,
		Model:                    model,
		TurnTimeoutSeconds:       101,
		QATimeoutSeconds:         102,
		SearchTimeoutSeconds:     103,
		ResearchTimeoutSeconds:   104,
		ActionTimeoutSeconds:     105,
		DiscussionTimeoutSeconds: 106,
	}
	agent.SetSmartResearchEscalation(true)
	return agent
}

func assertAgentRuntimeSettingsPreserved(t *testing.T, agent config.AgentConfig) {
	t.Helper()
	if !agent.SmartResearchEscalationEnabled() ||
		agent.TurnTimeoutSeconds != 101 ||
		agent.QATimeoutSeconds != 102 ||
		agent.SearchTimeoutSeconds != 103 ||
		agent.ResearchTimeoutSeconds != 104 ||
		agent.ActionTimeoutSeconds != 105 ||
		agent.DiscussionTimeoutSeconds != 106 {
		t.Fatalf("agent runtime settings were not preserved: %#v", agent)
	}
}

func hasBrowserOpenURLAction(actions []agentapi.Action) bool {
	for _, action := range actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "browser.open_url" {
			return true
		}
	}
	return false
}
