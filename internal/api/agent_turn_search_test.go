package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/search"
)

type fakeAgentTurnLocalSearchProvider struct {
	results []search.LocalFileSearchResult
	queries []string
}

func (p *fakeAgentTurnLocalSearchProvider) Search(_ context.Context, query string, limit int) ([]search.LocalFileSearchResult, error) {
	p.queries = append(p.queries, query)
	if limit <= 0 || limit > len(p.results) {
		limit = len(p.results)
	}
	return append([]search.LocalFileSearchResult(nil), p.results[:limit]...), nil
}

func TestAgentTurnSearchUsesInjectedLocalProviderAndReturnsSelection(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{results: []search.LocalFileSearchResult{
		{
			Title:     "Search Design.md",
			Path:      "/Users/me/Documents/Search Design.md",
			URI:       "file:///Users/me/Documents/Search%20Design.md",
			Snippet:   "Search pipeline notes",
			UpdatedAt: time.Unix(10, 0).UTC(),
			Source:    "fake",
		},
		{
			Title:     "Search Backlog.md",
			Path:      "/Users/me/Documents/Search Backlog.md",
			URI:       "file:///Users/me/Documents/Search%20Backlog.md",
			Snippet:   "Search task backlog",
			UpdatedAt: time.Unix(20, 0).UTC(),
			Source:    "fake",
		},
	}}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"search design","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var sawSearchStep bool
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventSearchStep {
			sawSearchStep = true
			if event.Payload["provider"] != "local_composite" {
				t.Fatalf("search step payload = %#v", event.Payload)
			}
		}
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if !sawSearchStep {
		t.Fatalf("missing search step event: %s", rec.Body.String())
	}
	if result.Route.Kind != contract.IntentKindSearch {
		t.Fatalf("route kind = %q", result.Route.Kind)
	}
	if result.Route.AllowNetwork {
		t.Fatalf("search result route should not allow network: %#v", result.Route)
	}
	if len(provider.queries) != 1 || provider.queries[0] != "search design" {
		t.Fatalf("provider queries = %#v", provider.queries)
	}
	if len(result.Evidence) != 2 {
		t.Fatalf("evidence = %#v", result.Evidence)
	}
	if result.Evidence[0].Title != "Search Design.md" || result.Evidence[0].URI == "" || result.Evidence[0].Snippet == "" {
		t.Fatalf("first evidence = %#v", result.Evidence[0])
	}
	if strings.Contains(result.Evidence[0].URI, "file://") || strings.Contains(result.Evidence[0].URI, "/Users/me") {
		t.Fatalf("first evidence leaked local URI/path = %#v", result.Evidence[0])
	}
	if len(result.Proposals) == 0 || result.Proposals[0].Type != "search.select_target" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	encoded := rec.Body.String()
	if strings.Contains(encoded, "file://") || strings.Contains(encoded, "/Users/me") {
		t.Fatalf("stream leaked local path data: %s", encoded)
	}
	if strings.Contains(strings.ToLower(result.Message), "research") {
		t.Fatalf("unexpected research mention: %q", result.Message)
	}
}

func TestAgentTurnSearchMissReturnsLocalRefinementOnlyByDefault(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"nonexistent local thing","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 0 {
		t.Fatalf("evidence = %#v", result.Evidence)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Type != "search.refine_local" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	if got := result.Proposals[0].Payload["control_action"]; got != contract.ControlContinueLocalSearch {
		t.Fatalf("control_action = %#v", got)
	}
	assertAgentTurnLocalSearchMissMessage(t, result.Message)
	if strings.Contains(strings.ToLower(result.Message), "research") {
		t.Fatalf("unexpected research mention: %q", result.Message)
	}
}

func TestAgentTurnSearchMissMayOfferResearchWhenExplicitlyAllowed(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"nonexistent local thing","force_kind":"search","allow_network":true}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Proposals) != 2 {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	if result.Proposals[1].Type != "research.supplement" {
		t.Fatalf("research proposal = %#v", result.Proposals[1])
	}
	if got := result.Proposals[1].Payload["control_action"]; got != contract.ControlSupplementWithResearch {
		t.Fatalf("control_action = %#v", got)
	}
	assertAgentTurnLocalSearchMissMessage(t, result.Message)
}

func assertAgentTurnLocalSearchMissMessage(t *testing.T, message string) {
	t.Helper()
	for _, want := range []string{
		"本机没有找到足够证据。",
		"文件权限",
		"全磁盘访问授权",
		"Spotlight 系统索引",
		"换一个关键词继续本机搜索",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("local search miss message missing %q: %q", want, message)
		}
	}
	for _, forbidden := range []string{
		"Local search did not find enough evidence",
		"LazyTool",
		"项目目录",
		"项目文件夹",
	} {
		if strings.Contains(message, forbidden) {
			t.Fatalf("local search miss message should not contain %q: %q", forbidden, message)
		}
	}
}

func TestAgentTurnSearchContinueLocalSearchReusesPreviousRouteQuery(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{results: []search.LocalFileSearchResult{
		{Title: "Original.md", Path: "/Users/me/Original.md", URI: "file:///Users/me/Original.md", Snippet: "original query hit", Source: "fake"},
	}}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"message":"continue",
		"control_action":"continue_local_search",
		"context":{"previous_route":{"kind":"search","name":"local_machine_search","query":"original query","scope":"local"}}
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var routeDecided contract.AgentRoute
	var completed contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventRouteDecided {
			routeDecided = decodeEventPayload[contract.AgentRoute](t, event.Payload, "route")
		}
		if event.Type == contract.EventTurnCompleted {
			completed = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(provider.queries) != 1 || provider.queries[0] != "original query" {
		t.Fatalf("provider queries = %#v", provider.queries)
	}
	if routeDecided.Query != "original query" || completed.Route.Query != "original query" {
		t.Fatalf("route_decided=%#v completed_route=%#v", routeDecided, completed.Route)
	}
}

func TestAgentTurnSearchEvidenceDoesNotExposeRawLocalContent(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{results: []search.LocalFileSearchResult{
		{
			Title:   "Secrets.md",
			Path:    "/Users/me/Secrets.md",
			URI:     "file:///Users/me/Secrets.md",
			Snippet: "matched title only",
			Source:  "fake",
		},
	}}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"secret","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}

	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 1 {
		t.Fatalf("evidence = %#v", result.Evidence)
	}
	encoded := rec.Body.String()
	if strings.Contains(encoded, "raw file content") || strings.Contains(encoded, "file://") || strings.Contains(encoded, "/Users/me") {
		t.Fatalf("stream leaked raw content: %s", encoded)
	}
	if result.Evidence[0].Snippet != "matched title only" {
		t.Fatalf("evidence snippet = %#v", result.Evidence[0])
	}
}

func TestAgentTurnSearchSanitizesPathLikeTitles(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{results: []search.LocalFileSearchResult{
		{
			Title:   "",
			Path:    "/Users/me/Private/Secret Plan.md",
			URI:     "file:///Users/me/Private/Secret%20Plan.md",
			Snippet: "/Users/me/Private/Secret Plan.md",
			Source:  "fake",
		},
		{
			Title:   "file:///Users/me/Private/Second.md",
			Path:    "",
			URI:     "file:///Users/me/Private/Second.md",
			Snippet: "second hit",
			Source:  "fake",
		},
	}}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"secret plan","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 2 {
		t.Fatalf("evidence = %#v", result.Evidence)
	}
	if result.Evidence[0].Title != "Secret Plan.md" || result.Evidence[1].Title != "Second.md" {
		t.Fatalf("sanitized titles = %#v", []string{result.Evidence[0].Title, result.Evidence[1].Title})
	}
	encoded := rec.Body.String()
	if strings.Contains(encoded, "file://") || strings.Contains(encoded, "/Users/me") {
		t.Fatalf("stream leaked title path data: %s", encoded)
	}
}

func TestAgentTurnSearchScopedStoreQueryDoesNotCallLLM(t *testing.T) {
	searchStore := newAgentTurnSearchStore(t, search.SourceFolder, "folder-docs", "Docs", "file:///tmp/docs/scoped.md", "scoped doc", "scoped doc")
	defer searchStore.Close()
	llm := &discussionMockLLM{responses: []string{`{"queries":["expanded query"]}`}}
	server := &Server{
		cfg: &config.Config{
			Agent: config.AgentConfig{Provider: "openai", Model: "gpt-4o", RuntimeVersion: "v2", RuntimeV2Enabled: true},
			Providers: map[string]config.Provider{
				"openai": {APIKey: "sk-test", DefaultModel: "gpt-4o"},
			},
		},
		llmClient:   llm,
		searchStore: searchStore,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"message":"scoped doc",
		"force_kind":"search",
		"context":{"params":{"source_id":"folder-docs"}}
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if calls := llm.lastCalls(); len(calls) != 0 {
		t.Fatalf("scoped v2 search called LLM: %#v", calls)
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 1 || result.Evidence[0].Title != "scoped doc" {
		t.Fatalf("result evidence = %#v", result.Evidence)
	}
}

func TestAgentTurnSearchSelectTargetConsumesSelectedTargetWithoutSearch(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{results: []search.LocalFileSearchResult{
		{Title: "Should Not Run.md", Path: "/Users/me/Should Not Run.md", URI: "file:///Users/me/Should%20Not%20Run.md", Snippet: "provider should not run", Source: "fake"},
	}}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"message":"select",
		"control_action":"select_search_target",
		"context":{
			"previous_route":{"kind":"search","name":"local_machine_search","query":"original query","scope":"local"},
			"selected_target":{"type":"file","title":"Chosen.md","uri":"file:///Users/me/Chosen.md","path":"/Users/me/Chosen.md","source_title":"fake","summary":"/Users/me/Chosen.md raw summary"}
		}
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(provider.queries) != 0 {
		t.Fatalf("select target reran provider queries = %#v", provider.queries)
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 1 || result.Evidence[0].Title != "Chosen.md" {
		t.Fatalf("selected evidence = %#v", result.Evidence)
	}
	encoded := rec.Body.String()
	if strings.Contains(encoded, "file://") || strings.Contains(encoded, "/Users/me") {
		t.Fatalf("selected target leaked local path data: %s", encoded)
	}
}

func TestAgentTurnSearchSelectTargetSanitizesPathLikeTitle(t *testing.T) {
	provider := &fakeAgentTurnLocalSearchProvider{}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{
		"protocol_version":"v2",
		"message":"select",
		"control_action":"select_search_target",
		"context":{
			"previous_route":{"kind":"search","name":"local_machine_search","query":"original query","scope":"local"},
			"selected_target":{"type":"file","title":"/Users/me/Private/Chosen.md","uri":"file:///Users/me/Private/Chosen.md","path":"/Users/me/Private/Chosen.md","source_title":"fake","summary":"safe summary"}
		}
	}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 1 || result.Evidence[0].Title != "Chosen.md" {
		t.Fatalf("selected evidence = %#v", result.Evidence)
	}
	if encoded := rec.Body.String(); strings.Contains(encoded, "file://") || strings.Contains(encoded, "/Users/me") {
		t.Fatalf("selected target leaked local path data: %s", encoded)
	}
}

func TestAgentTurnSearchComposesProviderAndIndexedStoreResults(t *testing.T) {
	searchStore := newAgentTurnSearchStore(t, search.SourceApp, "app-local", "LazyTool", "lazytool://task/search", "Indexed Task", "indexed task")
	defer searchStore.Close()
	provider := &fakeAgentTurnLocalSearchProvider{results: []search.LocalFileSearchResult{
		{Title: "Provider.md", Path: "/Users/me/Provider.md", URI: "file:///Users/me/Provider.md", Snippet: "provider hit", Source: "fake"},
	}}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
		searchStore:             searchStore,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"indexed task","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if len(provider.queries) != 1 {
		t.Fatalf("provider queries = %#v", provider.queries)
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != 2 {
		t.Fatalf("evidence = %#v", result.Evidence)
	}
	titles := []string{result.Evidence[0].Title, result.Evidence[1].Title}
	if !containsString(titles, "Provider.md") || !containsString(titles, "Indexed Task") {
		t.Fatalf("evidence titles = %#v", titles)
	}
}

func TestAgentTurnSearchCompositeKeepsIndexedHitWhenProviderFillsLimit(t *testing.T) {
	searchStore := newAgentTurnSearchStore(t, search.SourceApp, "app-local", "LazyTool", "lazytool://task/indexed", "Indexed Critical Task", "indexed critical")
	defer searchStore.Close()
	provider := &fakeAgentTurnLocalSearchProvider{results: makeProviderSearchResults(10)}
	server := &Server{
		cfg:                     &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}},
		localFileSearchProvider: provider,
		searchStore:             searchStore,
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"indexed critical","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	if len(result.Evidence) != handlers.LocalSearchLimit {
		t.Fatalf("evidence len = %d evidence = %#v", len(result.Evidence), result.Evidence)
	}
	titles := make([]string, 0, len(result.Evidence))
	for _, item := range result.Evidence {
		titles = append(titles, item.Title)
	}
	if !containsString(titles, "Indexed Critical Task") {
		t.Fatalf("indexed store hit hidden by provider results: %#v", titles)
	}
}

func TestAgentTurnSearchUnscopedRefreshesDefaultAppSourceWithoutLLM(t *testing.T) {
	coreStore, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer coreStore.Close()
	if err := coreStore.SaveTaskResult(core.TaskResult{
		TaskID:    "review-gap-task",
		Output:    "indexed app source review gap output",
		Status:    "success",
		CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	llm := &discussionMockLLM{responses: []string{`{"queries":["expanded"]}`}}
	server := &Server{
		store:                   coreStore,
		searchStore:             searchStore,
		llmClient:               llm,
		localFileSearchProvider: &fakeAgentTurnLocalSearchProvider{},
		cfg: &config.Config{
			Agent: config.AgentConfig{Provider: "openai", Model: "gpt-4o", RuntimeVersion: "v2", RuntimeV2Enabled: true},
			Providers: map[string]config.Provider{
				"openai": {APIKey: "sk-test", DefaultModel: "gpt-4o"},
			},
		},
	}
	rec := httptest.NewRecorder()
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"review-gap-task","force_kind":"search"}`)
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if calls := llm.lastCalls(); len(calls) != 0 {
		t.Fatalf("unscoped v2 search called LLM: %#v", calls)
	}
	var result contract.AgentTurnResult
	for _, event := range decodeAgentTurnEvents(t, rec.Body.Bytes()) {
		if event.Type == contract.EventTurnCompleted {
			result = decodeEventPayload[contract.AgentTurnResult](t, event.Payload, "result")
		}
	}
	titles := []string{}
	for _, item := range result.Evidence {
		titles = append(titles, item.Title)
	}
	if !containsString(titles, "任务 review-gap-task") {
		t.Fatalf("default app indexed evidence missing: %#v", result.Evidence)
	}
}

func newAgentTurnSearchStore(t *testing.T, sourceType search.SourceType, sourceID, sourceTitle, uri, title, text string) *search.Store {
	t.Helper()
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	source := search.Source{ID: sourceID, Type: sourceType, Title: sourceTitle, Path: "/tmp/" + sourceID, Enabled: true}
	if err := searchStore.UpsertSource(source); err != nil {
		searchStore.Close()
		t.Fatal(err)
	}
	document := search.Document{
		ID:          sourceID + "-doc",
		SourceID:    source.ID,
		URI:         uri,
		Title:       title,
		ContentHash: "hash-" + sourceID,
		ModifiedAt:  time.Now(),
	}
	chunks := []search.Chunk{{ID: sourceID + "-chunk", DocumentID: document.ID, Ordinal: 0, Heading: "title", Text: text}}
	if err := searchStore.ReplaceDocument(document, chunks); err != nil {
		searchStore.Close()
		t.Fatal(err)
	}
	return searchStore
}

func makeProviderSearchResults(count int) []search.LocalFileSearchResult {
	results := make([]search.LocalFileSearchResult, 0, count)
	for i := 0; i < count; i++ {
		results = append(results, search.LocalFileSearchResult{
			Title:   "Provider Result " + string(rune('A'+i)),
			Path:    "/Users/me/Provider.md",
			URI:     "file:///Users/me/Provider.md",
			Snippet: "provider hit",
			Source:  "fake",
		})
	}
	return results
}
