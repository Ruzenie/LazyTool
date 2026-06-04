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
	"github.com/ruzenie/lazy-tool/internal/config"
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
			if event.Payload["provider"] != "local_file" {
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
	if len(result.Proposals) == 0 || result.Proposals[0].Type != "search.select_target" {
		t.Fatalf("proposals = %#v", result.Proposals)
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
	if len(provider.queries) != 1 || provider.queries[0] != "original query" {
		t.Fatalf("provider queries = %#v", provider.queries)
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
	if strings.Contains(encoded, "raw file content") {
		t.Fatalf("stream leaked raw content: %s", encoded)
	}
	if result.Evidence[0].Snippet != "matched title only" {
		t.Fatalf("evidence snippet = %#v", result.Evidence[0])
	}
}
