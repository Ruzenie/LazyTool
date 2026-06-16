package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestAgentChatRoutesResearchLikePromptToResearchRun(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{
		searchStore:  searchStore,
		researchRuns: NewResearchRunStore(),
		llmClient: &discussionMockLLM{
			responses: []string{`{"intent":"research","query":"deep research agent 架构资料"}`},
		},
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	server.researchRunner = func(ctx context.Context, runID string, req researchrun.CreateRequest) {}

	body, _ := json.Marshal(agentapi.ChatRequest{
		SessionID: "session-1",
		Message:   "联网调研 deep research agent 架构资料",
	})
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentResearch) {
		t.Fatalf("pipeline=%q response=%#v", response.Pipeline, response)
	}
	if response.ResearchRunID == "" {
		t.Fatalf("expected research_run_id in response: %#v", response)
	}
	if run, ok := server.researchRuns.Get(response.ResearchRunID); !ok || run.Query != "deep research agent 架构资料" {
		t.Fatalf("research run not created: ok=%v run=%#v", ok, run)
	}
}

func TestAgentChatUsesLLMToRouteAmbiguousExternalResearchPrompt(t *testing.T) {
	server := &Server{
		researchRuns: NewResearchRunStore(),
		llmClient: &discussionMockLLM{
			responses: []string{`{"intent":"research","query":"对比主流 AI 搜索产品的过程可见交互方案","confidence":0.86}`},
		},
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	server.researchRunner = func(ctx context.Context, runID string, req researchrun.CreateRequest) {}

	body, _ := json.Marshal(agentapi.ChatRequest{
		SessionID: "session-1",
		Message:   "帮我对比主流 AI 搜索产品的过程可见交互方案",
	})
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentResearch) || response.ResearchRunID == "" {
		t.Fatalf("expected LLM-assisted research route, got %#v", response)
	}
	if run, ok := server.researchRuns.Get(response.ResearchRunID); !ok || run.Query != "对比主流 AI 搜索产品的过程可见交互方案" {
		t.Fatalf("research run not created from routed query: ok=%v run=%#v", ok, run)
	}
	calls := server.llmClient.(*discussionMockLLM).lastCalls()
	if len(calls) != 1 || !strings.Contains(calls[0].system, "意图路由") {
		t.Fatalf("expected one intent router LLM call, got %#v", calls)
	}
}

func TestAgentChatNetworkSearchCorrectionUsesPreviousTopic(t *testing.T) {
	server := &Server{researchRuns: NewResearchRunStore()}
	server.researchRunner = func(ctx context.Context, runID string, req researchrun.CreateRequest) {}

	body, _ := json.Marshal(agentapi.ChatRequest{
		SessionID: "session-1",
		Message:   "我是让你去联网搜索",
		History: []agentapi.ChatMessage{
			{Role: "user", Content: "agent 如何落地"},
			{Role: "assistant", Content: "Agent 落地可以从工具调用、记忆和任务编排几个方面看。"},
		},
	})
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentResearch) || response.ResearchRunID == "" {
		t.Fatalf("expected network research correction route, got %#v", response)
	}
	run, ok := server.researchRuns.Get(response.ResearchRunID)
	if !ok {
		t.Fatal("research run not created")
	}
	if run.Query != "agent 如何落地" {
		t.Fatalf("research correction should reuse previous topic, got %q", run.Query)
	}
}

func TestAgentChatKeepsLocalModuleSearchOutOfResearch(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore, researchRuns: NewResearchRunStore()}

	body, _ := json.Marshal(agentapi.ChatRequest{Message: "帮我找一下 LazyTool 的搜索模块在哪里"})
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline == string(AgentIntentResearch) || response.ResearchRunID != "" {
		t.Fatalf("local module search should not route to research: %#v", response)
	}
}

func TestAgentChatKeepsRecentLocalDiscussionSearchOutOfResearch(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore, researchRuns: NewResearchRunStore()}

	body, _ := json.Marshal(agentapi.ChatRequest{Message: "搜索最近讨论里的索引方案"})
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response agentapi.ChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline == string(AgentIntentResearch) || response.ResearchRunID != "" {
		t.Fatalf("recent local discussion search should not route to research: %#v", response)
	}
}

func TestResearchRunStoreEventsAreAppendOnlyAndOrdered(t *testing.T) {
	store := NewResearchRunStore()
	run := store.Create(researchrun.CreateRequest{SessionID: "s1", Query: "test"})
	first := store.Append(run.ID, "research.started", map[string]any{"query": "test"})
	second := store.Append(run.ID, "research.done", map[string]any{"summary": "done"})

	events, ok := store.Events(run.ID)
	if !ok {
		t.Fatal("run events missing")
	}
	if len(events) != 2 {
		t.Fatalf("events=%#v", events)
	}
	if events[0].Type != "research.started" || events[1].Type != "research.done" {
		t.Fatalf("bad event order: %#v", events)
	}
	if first.Sequence >= second.Sequence {
		t.Fatalf("sequence not increasing: %d >= %d", first.Sequence, second.Sequence)
	}
}

func TestPersistentResearchRunStoreRestoresRunsAndEvents(t *testing.T) {
	path := filepath.Join(t.TempDir(), "research_runs.json")
	store, err := NewPersistentResearchRunStore(path)
	if err != nil {
		t.Fatal(err)
	}
	run := store.Create(researchrun.CreateRequest{SessionID: "s1", Query: "agent search"})
	store.Update(run.ID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusCompleted
		run.Summary = "done"
	})
	store.Append(run.ID, "research.started", map[string]any{"query": "agent search"})
	store.Append(run.ID, "research.done", map[string]any{"summary": "done"})

	restarted, err := NewPersistentResearchRunStore(path)
	if err != nil {
		t.Fatal(err)
	}

	restoredRun, ok := restarted.Get(run.ID)
	if !ok {
		t.Fatal("persisted run was not restored")
	}
	if restoredRun.SessionID != "s1" || restoredRun.Query != "agent search" || restoredRun.Status != researchrun.StatusCompleted {
		t.Fatalf("restored run mismatch: %#v", restoredRun)
	}
	events, ok := restarted.Events(run.ID)
	if !ok {
		t.Fatal("persisted events were not restored")
	}
	if len(events) != 2 || events[0].Type != "research.started" || events[1].Type != "research.done" {
		t.Fatalf("restored events mismatch: %#v", events)
	}
}

func TestPersistentResearchRunStoreRestoresEvidenceForSynthesisRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "research_runs.json")
	store, err := NewPersistentResearchRunStore(path)
	if err != nil {
		t.Fatal(err)
	}
	run := store.Create(researchrun.CreateRequest{SessionID: "s1", Query: "agent search"})
	store.Append(run.ID, "research.done", map[string]any{
		"evidence": []ResearchEvidence{{
			ID:         "ev-1",
			URL:        "https://docs.example.com/agent",
			Title:      "Agent Docs",
			Domain:     "docs.example.com",
			SourceType: "docs",
			Status:     "accepted",
			Score:      0.9,
			CitationID: 1,
		}},
	})

	restarted, err := NewPersistentResearchRunStore(path)
	if err != nil {
		t.Fatal(err)
	}

	evidence := researchEvidenceForSynthesisRetry(restarted, run.ID)
	if len(evidence) != 1 || evidence[0].ID != "ev-1" || evidence[0].CitationID != 1 {
		t.Fatalf("restored retry evidence mismatch: %#v", evidence)
	}
}

func TestResearchRunEventsEndpointRestoresEventsAfterServerRestart(t *testing.T) {
	dataDir := t.TempDir()
	cfg := &config.Config{Server: config.ServerConfig{DataDir: dataDir}}
	firstServer := NewServer(nil, nil, nil, DiscussionCfg{}, cfg, "", nil)
	run := firstServer.researchRuns.Create(researchrun.CreateRequest{SessionID: "s1", Query: "agent search"})
	firstServer.researchRuns.Update(run.ID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusCompleted
		run.Summary = "done"
	})
	firstServer.researchRuns.Append(run.ID, "research.started", map[string]any{"query": "agent search"})
	firstServer.researchRuns.Append(run.ID, "research.done", map[string]any{"summary": "done"})

	restartedServer := NewServer(nil, nil, nil, DiscussionCfg{}, cfg, "", nil)
	rec := httptest.NewRecorder()
	restartedServer.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/research/runs/"+run.ID+"/events", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var types []string
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		var event researchrun.Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatalf("invalid event line %q: %v", scanner.Text(), err)
		}
		types = append(types, event.Type)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(types) != 2 || types[0] != "research.started" || types[1] != "research.done" {
		t.Fatalf("restored stream event types=%v", types)
	}
}

func TestRunResearchCompletesWithAcceptedAndRejectedEvidence(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{
		researchRuns:     store,
		researchProvider: fakeResearchProvider{},
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/research": {
					URL:          "https://docs.example.com/research",
					CanonicalURL: "https://docs.example.com/research",
					Title:        "Research Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("deep research architecture evidence ", 20),
					Snippet:      "deep research architecture evidence",
					StatusCode:   http.StatusOK,
				},
				"https://thin.example.com/post": {
					URL: "https://thin.example.com/post",
				},
			},
			errs: map[string]error{
				"https://thin.example.com/post": errors.New("too short"),
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research architecture"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "deep research architecture",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 2,
			MaxFetches:       2,
			MaxRunSeconds:    5,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted {
		t.Fatalf("status=%s summary=%s", got.Status, got.Summary)
	}
	if got.Stats.AcceptedEvidenceCount != 1 || got.Stats.RejectedEvidenceCount != 1 {
		t.Fatalf("bad stats: %#v", got.Stats)
	}
	if got.Stats.FetchCount != 2 {
		t.Fatalf("fetch attempts should include accepted and rejected sources: %#v", got.Stats)
	}
	events, _ := store.Events(run.ID)
	if !hasResearchEvent(events, "research.evidence.accepted") || !hasResearchEvent(events, "research.evidence.rejected") || !hasResearchEvent(events, "research.done") {
		t.Fatalf("missing expected events: %#v", eventTypes(events))
	}
	for _, event := range events {
		if event.Type == "research.plan.created" {
			if event.Payload["query_count"] != 1 || event.Payload["max_fetches"] != 2 {
				t.Fatalf("plan payload should expose visible budget info, got %#v", event.Payload)
			}
			if event.Payload["max_queries"] != 1 || event.Payload["max_concurrency"] != 6 || event.Payload["max_tokens"] != 4000 || event.Payload["provider_quota"] != 6 {
				t.Fatalf("plan payload should expose full budget info, got %#v", event.Payload)
			}
		}
		if event.Type == "research.fetch.done" {
			if event.Payload["status_code"] != http.StatusOK {
				t.Fatalf("fetch payload should expose status code, got %#v", event.Payload)
			}
		}
		if event.Type == "research.evidence.accepted" {
			if event.Payload["title"] != "Research Docs" {
				t.Fatalf("accepted payload should expose title, got %#v", event.Payload)
			}
			if event.Payload["source_type"] != "docs" {
				t.Fatalf("accepted payload should classify source, got %#v", event.Payload)
			}
			if event.Payload["source_weight"] != researchSourceWeight("docs") {
				t.Fatalf("accepted payload should expose source weight, got %#v", event.Payload)
			}
		}
		if event.Type == "research.evidence.rejected" {
			if event.Payload["title"] != "Thin Post" || event.Payload["reason"] != "too short" {
				t.Fatalf("rejected payload should expose title and reason, got %#v", event.Payload)
			}
		}
		if event.Type == "research.done" {
			if event.Payload["summary"] != "已完成联网研究：搜索 1 组 query，发现 2 条候选，读取 2 个网页，采纳 1 个来源，拒绝 1 个。" {
				t.Fatalf("done payload should expose detailed summary, got %#v", event.Payload)
			}
			stats, ok := event.Payload["stats"].(map[string]any)
			if !ok {
				t.Fatalf("done payload should expose stats, got %#v", event.Payload)
			}
			if stats["query_count"] != 1 || stats["search_result_count"] != 2 || stats["fetch_count"] != 2 || stats["accepted_evidence_count"] != 1 || stats["rejected_evidence_count"] != 1 {
				t.Fatalf("done stats should expose complete run counts, got %#v", stats)
			}
		}
		if event.Type == "research.synthesis.started" {
			if event.Payload["evidence_count"] != 1 {
				t.Fatalf("synthesis payload should expose evidence count, got %#v", event.Payload)
			}
		}
		if event.Type == "research.conflict.checked" {
			if event.Payload["status"] != "single_source" {
				t.Fatalf("conflict payload should expose structured status, got %#v", event.Payload)
			}
			if event.Payload["source_count"] != 1 || event.Payload["domain_count"] != 1 {
				t.Fatalf("conflict payload should expose source/domain counts, got %#v", event.Payload)
			}
			if event.Payload["weak_count"] != 0 {
				t.Fatalf("weak_count should only count weak source types, got %#v", event.Payload)
			}
		}
		if event.Type == "research.verification.done" {
			if event.Payload["status"] != "supported" {
				t.Fatalf("verification payload should expose structured status, got %#v", event.Payload)
			}
			if event.Payload["supported_claims"] != 1 || event.Payload["unsupported"] != 0 {
				t.Fatalf("verification payload should expose claim coverage, got %#v", event.Payload)
			}
			if event.Payload["citation_count"] != 1 || event.Payload["evidence_count"] != 1 {
				t.Fatalf("verification payload should expose citation/evidence counts, got %#v", event.Payload)
			}
		}
	}
}

func TestRunResearchAppliesCitationPolicyBeforeDone(t *testing.T) {
	store := NewResearchRunStore()
	llm := &discussionMockLLM{
		responses: []string{
			`{"goal":"验证 citation policy","questions":["引用是否有效"],"queries":[]}`,
			"结论：deep research architecture evidence 方案可行。[1][9]",
		},
	}
	server := &Server{
		researchRuns: store,
		llmClient:    llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{{Title: "Research Docs", URL: "https://docs.example.com/research"}}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/research": {
					URL:          "https://docs.example.com/research",
					CanonicalURL: "https://docs.example.com/research",
					Title:        "Research Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("deep research architecture evidence supports the research plan. ", 12),
					Snippet:      "deep research architecture evidence supports the research plan",
					StatusCode:   http.StatusOK,
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research architecture evidence"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "deep research architecture evidence",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 1,
			MaxFetches:       1,
			MaxRunSeconds:    5,
		},
	})

	events, _ := store.Events(run.ID)
	var sawVerification, sawDone bool
	for _, event := range events {
		switch event.Type {
		case "research.verification.done":
			sawVerification = true
			if event.Payload["status"] != "citation_policy_warning" {
				t.Fatalf("verification should warn on invalid citation, got %#v", event.Payload)
			}
			invalid, ok := event.Payload["invalid_citations"].([]int)
			if !ok || len(invalid) != 1 || invalid[0] != 9 {
				t.Fatalf("invalid citations should be reported, got %#v", event.Payload["invalid_citations"])
			}
			unused, ok := event.Payload["unused_citations"].([]int)
			if !ok || len(unused) != 0 {
				t.Fatalf("unused citations should be empty, got %#v", event.Payload["unused_citations"])
			}
			if event.Payload["citation_coverage_ratio"] != 1.0 {
				t.Fatalf("citation coverage should be complete, got %#v", event.Payload)
			}
		case "research.done":
			sawDone = true
			answer, _ := event.Payload["answer"].(string)
			if strings.Contains(answer, "[9]") {
				t.Fatalf("final answer should remove invalid citation markers: %q", answer)
			}
			if !strings.Contains(answer, "[1]") || !strings.Contains(answer, "证据校验提示：已移除无效引用 ID 9") {
				t.Fatalf("final answer should retain valid citation and expose verification notice: %q", answer)
			}
		}
	}
	if !sawVerification || !sawDone {
		t.Fatalf("missing verification/done events: %#v", eventTypes(events))
	}
}

func TestResearchBudgetClipsAllVisibleBudgetFields(t *testing.T) {
	budget := defaultResearchBudget(&researchrun.Budget{
		MaxQueries:       99,
		MaxSearchResults: 99,
		MaxFetches:       99,
		MaxConcurrency:   99,
		MaxRunSeconds:    999,
		MaxTokens:        99999,
		ProviderQuota:    99,
	})

	if budget.MaxQueries != 12 || budget.MaxSearchResults != 60 || budget.MaxFetches != 30 || budget.MaxConcurrency != 10 || budget.MaxRunSeconds != 300 || budget.MaxTokens != 8000 || budget.ProviderQuota != 10 {
		t.Fatalf("budget was not clipped: %#v", budget)
	}
	if budget.Timeout != 300*time.Second {
		t.Fatalf("timeout should match clipped max run seconds, got %s", budget.Timeout)
	}
}

func TestResearchBudgetPreservesHighConfiguredTokenCap(t *testing.T) {
	server := &Server{
		cfg: &config.Config{
			Research: config.ResearchConfig{
				Budget: config.ResearchBudgetConfig{
					MaxQueries:       8,
					MaxSearchResults: 36,
					MaxFetches:       16,
					MaxConcurrency:   6,
					MaxRunSeconds:    150,
					MaxTokens:        128000,
					ProviderQuota:    6,
				},
			},
		},
	}

	budget := server.defaultResearchBudget(nil)

	if budget.MaxTokens != 128000 {
		t.Fatalf("configured token cap should be preserved, got %#v", budget)
	}
}

func TestDeepResearchBudgetExpandsNetworkSearchBudgets(t *testing.T) {
	budget := deepResearchBudget(defaultResearchBudget(nil))

	if budget.MaxQueries != 12 ||
		budget.MaxSearchResults != 60 ||
		budget.MaxFetches != 30 ||
		budget.MaxConcurrency != 10 ||
		budget.MaxRunSeconds != 300 ||
		budget.MaxTokens != 8000 ||
		budget.ProviderQuota != 10 {
		t.Fatalf("deep research budget should expand to network search caps: %#v", budget)
	}
	if budget.Timeout != 300*time.Second {
		t.Fatalf("deep timeout should match expanded run seconds, got %s", budget.Timeout)
	}
}

func TestRunResearchDeepSearchRunsPlannedQueriesInParallel(t *testing.T) {
	store := NewResearchRunStore()
	var calls atomic.Int32
	var active atomic.Int32
	var maxActive atomic.Int32
	server := &Server{
		researchRuns: store,
		cfg:          &config.Config{Search: config.SearchConfig{DeepSearchEnabled: true}},
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			call := calls.Add(1)
			current := active.Add(1)
			for {
				previous := maxActive.Load()
				if current <= previous || maxActive.CompareAndSwap(previous, current) {
					break
				}
			}
			defer active.Add(-1)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(25 * time.Millisecond):
			}
			return []webSearchResult{{Title: query, URL: "https://docs.example.com/deep-" + strconv.Itoa(int(call))}}, nil
		}),
		researchFetcher: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			return fetchedDocument{
				URL:          rawURL,
				CanonicalURL: rawURL,
				Title:        "Deep Network Evidence",
				Domain:       "docs.example.com",
				Content:      strings.Repeat("deep research agent paper github evidence citations verification network search ", 14),
				Snippet:      "deep research agent paper github evidence",
				StatusCode:   http.StatusOK,
				ContentType:  "text/html",
			}, nil
		}),
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research agent paper github"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{Query: "deep research agent paper github"})

	if calls.Load() != 4 {
		t.Fatalf("deep network search should execute provider quota of planned queries, got %d", calls.Load())
	}
	if maxActive.Load() < 2 {
		t.Fatalf("deep network search should run planned queries in parallel, max active=%d", maxActive.Load())
	}
	events, _ := store.Events(run.ID)
	if !hasResearchEventPayload(events, "research.plan.created", "deep_search_enabled", true) {
		t.Fatalf("plan event should expose deep search mode: %#v", events)
	}
	if !hasResearchEventPayload(events, "research.plan.created", "provider_quota", 10) {
		t.Fatalf("deep search should expand provider quota: %#v", events)
	}
}

func TestResearchPlannerAddsAcademicAndGitHubSourceQueries(t *testing.T) {
	server := &Server{}
	plan := server.planResearch(context.Background(), "deep research agent 论文 GitHub 开源实现", researchrun.Budget{MaxQueries: 4})

	// 该查询以英文为主，Phase 6 双语伴随查询会被跳过（英文内容已在原查询中可检索），
	// 因此总数为原始 + arxiv + openreview + github 四条规划查询。
	if len(plan.Queries) != 4 {
		t.Fatalf("query count=%d queries=%#v", len(plan.Queries), plan.Queries)
	}
	if plan.Queries[0].Text != "deep research agent 论文 GitHub 开源实现" || plan.Queries[0].SourceHint != "" {
		t.Fatalf("first query should preserve original prompt: %#v", plan.Queries[0])
	}
	if !hasResearchPlanQuery(plan.Queries, "site:arxiv.org", "paper") {
		t.Fatalf("missing arxiv paper query: %#v", plan.Queries)
	}
	if !hasResearchPlanQuery(plan.Queries, "site:openreview.net", "paper") {
		t.Fatalf("missing openreview paper query: %#v", plan.Queries)
	}
	if !hasResearchPlanQuery(plan.Queries, "site:github.com", "github") {
		t.Fatalf("missing github query: %#v", plan.Queries)
	}
	for index, query := range plan.Queries {
		if query.ID != "q"+strconv.Itoa(index+1) {
			t.Fatalf("query ids should be stable after planning: %#v", plan.Queries)
		}
	}
}

func TestResearchPlannerUsesStructuredLLMPlanWithSourceHints(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{`{
			"goal":"调研 AI 搜索过程可见体验",
			"questions":["过程状态如何展示","引用和来源如何呈现"],
			"queries":[
				{"text":"Perplexity search process citations UX","source_hint":"product"},
				{"text":"AI search engine source citation interaction","source_hint":"article"},
				{"text":"deep research process visibility UX","source_hint":"paper"}
			]
		}`},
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

	plan := server.planResearch(context.Background(), "帮我对比 AI 搜索产品的过程可见体验", researchrun.Budget{MaxQueries: 3})

	if plan.Goal != "调研 AI 搜索过程可见体验" {
		t.Fatalf("goal should come from LLM plan, got %#v", plan)
	}
	if len(plan.Questions) != 2 || plan.Questions[0] != "过程状态如何展示" {
		t.Fatalf("questions should come from LLM plan, got %#v", plan.Questions)
	}
	// MaxQueries=3 覆盖原始 + product + article 三条规划查询（第三条 LLM 查询 paper 被裁剪）；
	// Phase 6 双语英文伴随查询是附加槽位，不占预算，因此总数为 4。
	if len(plan.Queries) != 4 {
		t.Fatalf("query count should respect budget plus additive bilingual companion, got %#v", plan.Queries)
	}
	if plan.Queries[0].Text != "帮我对比 AI 搜索产品的过程可见体验" {
		t.Fatalf("first query should preserve original prompt: %#v", plan.Queries)
	}
	// 英文双语伴随查询紧跟原始查询，位于 index 1，并带 english_translation 标记。
	if plan.Queries[1].SourceHint != "english_translation" {
		t.Fatalf("english companion should sit at index 1 with english_translation hint: %#v", plan.Queries)
	}
	if !hasResearchPlanQuery(plan.Queries, "Perplexity search process citations UX", "product") {
		t.Fatalf("missing structured product query: %#v", plan.Queries)
	}
	if !hasResearchPlanQuery(plan.Queries, "AI search engine source citation interaction", "article") {
		t.Fatalf("missing structured article query: %#v", plan.Queries)
	}
	if hasResearchPlanQuery(plan.Queries, "deep research process visibility UX", "paper") {
		t.Fatalf("third LLM query should be clipped by budget: %#v", plan.Queries)
	}
	if calls := llm.lastCalls(); len(calls) != 1 || !strings.Contains(calls[0].system, "查询规划器") {
		t.Fatalf("expected one query planner LLM call, got %#v", calls)
	}
}

func TestResearchPlannerAddsLLMEnglishCompanionQueryForChinese(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{`{
			"goal":"调研多智能体协作框架",
			"questions":["有哪些主流框架","如何评估协作效果"],
			"queries":[
				{"text":"多智能体协作框架 对比","source_hint":"article"}
			],
			"english_query":"comparison of multi-agent collaboration frameworks for LLM systems"
		}`},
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

	plan := server.planResearch(context.Background(), "对比一下多智能体协作框架", researchrun.Budget{MaxQueries: 8})

	// 英文忠实翻译伴随查询带 english_translation 标记，供下游识别双语平行轨道。
	if !hasResearchPlanQuery(plan.Queries, "comparison of multi-agent collaboration frameworks for LLM systems", "english_translation") {
		t.Fatalf("plan should include the LLM faithful English companion query: %#v", plan.Queries)
	}
	if plan.Queries[0].Text != "对比一下多智能体协作框架" {
		t.Fatalf("first query should preserve the original Chinese prompt: %#v", plan.Queries)
	}
}

func TestResearchEnglishCompanionQueryPrefersLLMTranslation(t *testing.T) {
	// LLM 给出忠实翻译时，优先用它，不走字典桥接。
	got := researchEnglishCompanionQuery("对比一下多智能体协作框架", "comparison of multi-agent collaboration frameworks")
	if got != "comparison of multi-agent collaboration frameworks" {
		t.Fatalf("should prefer the LLM English translation, got %q", got)
	}
	// 纯英文查询不需要英文伴随 query。
	if got := researchEnglishCompanionQuery("compare multi-agent frameworks", ""); got != "" {
		t.Fatalf("English-only query should not get a companion, got %q", got)
	}
	// LLM 把原文照抄/返回仍含中文的退化结果时，降级到字典桥接（可能为空或关键词级）。
	degraded := researchEnglishCompanionQuery("对比一下多智能体协作框架", "对比一下多智能体协作框架")
	if researchQueryContainsChinese(degraded) {
		t.Fatalf("fallback companion query should not contain Chinese, got %q", degraded)
	}
}

func TestResearchEnglishCompanionQuerySkipsMostlyEnglishMixedQuery(t *testing.T) {
	// 以英文为主、仅含少量中文的混合查询：英文内容已可在原始查询中被检索，
	// 字典桥接只会把英文部分碎片化成噪声，因此应跳过英文伴随查询（LLM 未给翻译时）。
	if got := researchEnglishCompanionQuery("deep research agent 论文 GitHub 开源实现", ""); got != "" {
		t.Fatalf("mostly-English mixed query should not get a dictionary-bridge companion, got %q", got)
	}
	// 但 LLM 给出忠实翻译时仍应采用，不受 mostly-English 判定影响。
	if got := researchEnglishCompanionQuery("deep research agent 论文 GitHub 开源实现", "deep research agent papers and open-source implementations"); got != "deep research agent papers and open-source implementations" {
		t.Fatalf("LLM faithful translation should still be used for mixed queries, got %q", got)
	}
	// 以中文为主的查询仍会走字典桥接产出英文伴随查询。
	if got := researchEnglishCompanionQuery("对比一下多智能体协作框架", ""); got == "" {
		t.Fatalf("Chinese-dominant query should still produce a bridged companion")
	}
}

func TestResearchQueryMostlyEnglish(t *testing.T) {
	cases := []struct {
		query string
		want  bool
	}{
		{"deep research agent 论文 GitHub 开源实现", true},
		{"compare multi-agent frameworks", true},
		{"对比一下多智能体协作框架", false},
		{"AI 智能体 应用", false},
		{"", false},
		{"   ", false},
	}
	for _, tc := range cases {
		if got := researchQueryMostlyEnglish(tc.query); got != tc.want {
			t.Errorf("researchQueryMostlyEnglish(%q) = %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestResearchPlannerClipsSpecializedQueriesByBudget(t *testing.T) {
	server := &Server{}
	plan := server.planResearch(context.Background(), "autonomous research agent paper github", researchrun.Budget{MaxQueries: 2})

	if len(plan.Queries) != 2 {
		t.Fatalf("query count should respect budget, got %#v", plan.Queries)
	}
	if !hasResearchPlanQuery(plan.Queries, "paper github", "") {
		t.Fatalf("first query should preserve original prompt within budget: %#v", plan.Queries)
	}
	if !hasResearchPlanQuery(plan.Queries, "site:arxiv.org", "paper") {
		t.Fatalf("paper query should be first specialized query under budget: %#v", plan.Queries)
	}
	if hasResearchPlanQuery(plan.Queries, "site:github.com", "github") {
		t.Fatalf("github query should be clipped when budget is exhausted: %#v", plan.Queries)
	}
}

func TestRunResearchEnforcesProviderQuota(t *testing.T) {
	store := NewResearchRunStore()
	var providerCalls atomic.Int32
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			providerCalls.Add(1)
			return []webSearchResult{{Title: "Quota Research Docs", URL: "https://docs.example.com/quota"}}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/quota": {
					URL:          "https://docs.example.com/quota",
					CanonicalURL: "https://docs.example.com/quota",
					Title:        "Quota Research Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("provider quota research pipeline evidence citations verification ", 12),
					Snippet:      "provider quota research pipeline evidence",
					StatusCode:   http.StatusOK,
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "provider quota research paper github"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "provider quota research paper github",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       4,
			MaxSearchResults: 4,
			MaxFetches:       1,
			MaxRunSeconds:    5,
			ProviderQuota:    1,
		},
	})

	if providerCalls.Load() != 1 {
		t.Fatalf("provider quota should cap provider calls at 1, got %d", providerCalls.Load())
	}
	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Stats.QueryCount != 1 {
		t.Fatalf("query stats should count executed provider calls, got %#v", got.Stats)
	}
	events, _ := store.Events(run.ID)
	if !hasResearchEventPayload(events, "research.query.skipped", "reason", "provider quota reached") {
		t.Fatalf("missing provider quota skipped event: %#v", eventTypes(events))
	}
}

func TestRunResearchFetchesWithBoundedConcurrency(t *testing.T) {
	store := NewResearchRunStore()
	var activeFetches atomic.Int32
	var maxActiveFetches atomic.Int32
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Concurrent Research A", URL: "https://docs.example.com/a"},
				{Title: "Concurrent Research B", URL: "https://docs.example.com/b"},
				{Title: "Concurrent Research C", URL: "https://docs.example.com/c"},
				{Title: "Concurrent Research D", URL: "https://docs.example.com/d"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			current := activeFetches.Add(1)
			for {
				previous := maxActiveFetches.Load()
				if current <= previous || maxActiveFetches.CompareAndSwap(previous, current) {
					break
				}
			}
			defer activeFetches.Add(-1)
			select {
			case <-ctx.Done():
				return fetchedDocument{}, ctx.Err()
			case <-time.After(35 * time.Millisecond):
			}
			suffix := strings.TrimPrefix(rawURL, "https://docs.example.com/")
			return fetchedDocument{
				URL:          rawURL,
				CanonicalURL: rawURL,
				Title:        "Concurrent Research " + strings.ToUpper(suffix),
				Domain:       "docs.example.com",
				Content:      strings.Repeat("bounded concurrency research pipeline evidence citations verification "+suffix+" ", 14),
				Snippet:      "bounded concurrency research pipeline evidence " + suffix,
				StatusCode:   http.StatusOK,
				ContentType:  "text/html",
			}, nil
		}),
	}
	run := store.Create(researchrun.CreateRequest{Query: "bounded concurrency research pipeline"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "bounded concurrency research pipeline",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 4,
			MaxFetches:       4,
			MaxConcurrency:   2,
			MaxRunSeconds:    5,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted {
		t.Fatalf("status=%s summary=%s", got.Status, got.Summary)
	}
	if got.Stats.FetchCount != 4 {
		t.Fatalf("expected four fetch attempts, got %#v", got.Stats)
	}
	if maxActiveFetches.Load() < 2 {
		t.Fatalf("expected fetches to overlap with concurrency 2, max active=%d", maxActiveFetches.Load())
	}
	if maxActiveFetches.Load() > 2 {
		t.Fatalf("fetch concurrency exceeded budget: max active=%d", maxActiveFetches.Load())
	}
}

func TestResearchRunEndToEndLocalAcceptance(t *testing.T) {
	pageOne := strings.Repeat("Network research pipeline planning search fetch extraction citation verification visible process timeline budget source policy product telemetry. ", 16)
	pageTwo := strings.Repeat("Network research pipeline retrieval evidence ranking conflict checker answer verifier citations synthesis source diversity technical architecture. ", 16)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/docs/research-process":
			_, _ = w.Write([]byte(`<html><head><title>Visible Research Process Docs</title><link rel="canonical" href="` + server.URL + `/docs/research-process"></head><body><main><h1>Visible Research Process Docs</h1><p>` + pageOne + `</p></main></body></html>`))
		case "/architecture/citations":
			_, _ = w.Write([]byte(`<html><head><title>Citation Verification Architecture</title></head><body><article><h1>Citation Verification Architecture</h1><p>` + pageTwo + `</p></article></body></html>`))
		case "/thin":
			_, _ = w.Write([]byte(`<html><head><title>Thin Result</title></head><body><p>too short</p></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := NewResearchRunStore()
	researchServer := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Visible Research Process Docs", URL: server.URL + "/docs/research-process"},
				{Title: "Citation Verification Architecture", URL: server.URL + "/architecture/citations"},
				{Title: "Thin Result", URL: server.URL + "/thin"},
			}, nil
		}),
	}
	run := store.Create(researchrun.CreateRequest{Query: "network research pipeline citations verification"})

	researchServer.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "network research pipeline citations verification",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 3,
			MaxFetches:       3,
			MaxRunSeconds:    10,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted {
		t.Fatalf("status=%s summary=%s", got.Status, got.Summary)
	}
	if got.Stats.QueryCount != 1 || got.Stats.SearchResultCount != 3 || got.Stats.FetchCount != 3 || got.Stats.AcceptedEvidenceCount != 2 || got.Stats.RejectedEvidenceCount != 1 {
		t.Fatalf("unexpected final stats: %#v", got.Stats)
	}
	events, ok := store.Events(run.ID)
	if !ok {
		t.Fatal("events missing")
	}
	requireResearchEventsInOrder(t, events,
		"research.started",
		"research.plan.created",
		"research.query.started",
		"research.query.result",
		"research.fetch.started",
		"research.fetch.done",
		"research.evidence.accepted",
		"research.evidence.rejected",
		"research.conflict.checked",
		"research.synthesis.started",
		"research.answer.delta",
		"research.verification.done",
		"research.done",
	)
	if !hasResearchEventPayload(events, "research.evidence.rejected", "reason", "too short") {
		t.Fatalf("expected visible rejection reason, got events %#v", eventTypes(events))
	}
	if !hasResearchEventPayload(events, "research.conflict.checked", "source_count", 2) {
		t.Fatalf("conflict checker should see accepted evidence count, got events %#v", events)
	}

	var sawVerification bool
	for _, event := range events {
		switch event.Type {
		case "research.verification.done":
			sawVerification = true
			if event.Payload["citation_count"] != 2 || event.Payload["evidence_count"] != 2 {
				t.Fatalf("verification should cover both accepted sources, got %#v", event.Payload)
			}
			if status, _ := event.Payload["status"].(string); status == "" || status == "missing_citations" {
				t.Fatalf("verification should not lose citations, got %#v", event.Payload)
			}
		case "research.done":
			answer, _ := event.Payload["answer"].(string)
			if !strings.Contains(answer, "[1]") || !strings.Contains(answer, "[2]") || !strings.Contains(answer, "来源") {
				t.Fatalf("final answer should keep stable citations and source list: %q", answer)
			}
			evidence, ok := event.Payload["evidence"].([]ResearchEvidence)
			if !ok || len(evidence) != 2 {
				t.Fatalf("done payload should expose accepted evidence, got %#v", event.Payload["evidence"])
			}
			for index, item := range evidence {
				if item.CitationID != index+1 {
					t.Fatalf("done evidence should expose stable citation ids: %#v", evidence)
				}
			}
			payloadJSON, err := json.Marshal(event.Payload)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(payloadJSON), `"content":`) || strings.Contains(string(payloadJSON), `"Content":`) {
				t.Fatalf("serialized done payload should not expose crawled page body fields: %s", payloadJSON)
			}
			stats, ok := event.Payload["stats"].(map[string]any)
			if !ok || stats["accepted_evidence_count"] != 2 || stats["rejected_evidence_count"] != 1 {
				t.Fatalf("done payload should expose final stats, got %#v", event.Payload)
			}
		}
	}
	if !sawVerification {
		t.Fatalf("missing verification event: %#v", eventTypes(events))
	}
}

func TestResearchRunRealWebAcceptance(t *testing.T) {
	if os.Getenv("LAZYTOOL_RESEARCH_REAL_WEB") != "1" {
		t.Skip("set LAZYTOOL_RESEARCH_REAL_WEB=1 to run the real web research acceptance test")
	}
	store := NewResearchRunStore()
	query := "retrieval augmented generation survey arxiv"
	server := &Server{
		researchRuns: store,
		researchProvider: defaultResearchProvider{
			providers: []namedWebSearchProvider{
				{name: "arxiv", provider: arxivAtomProvider{}},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: query})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	server.runResearch(ctx, run.ID, researchrun.CreateRequest{
		Query: query,
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 3,
			MaxFetches:       2,
			MaxRunSeconds:    45,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted {
		events, _ := store.Events(run.ID)
		t.Fatalf("real web research did not complete: status=%s summary=%s events=%#v", got.Status, got.Summary, eventTypes(events))
	}
	events, _ := store.Events(run.ID)
	requireResearchEventsInOrder(t, events, "research.started", "research.plan.created", "research.query.started", "research.conflict.checked", "research.verification.done", "research.done")
}

func TestCancelledResearchRunEmitsDetailedSummaryAndStats(t *testing.T) {
	store := NewResearchRunStore()
	run := store.Create(researchrun.CreateRequest{Query: "test"})
	store.Update(run.ID, func(run *researchrun.Run) {
		run.Stats = researchrun.Stats{
			QueryCount:            2,
			SearchResultCount:     5,
			FetchCount:            3,
			AcceptedEvidenceCount: 1,
			RejectedEvidenceCount: 2,
		}
	})
	cancelledResearchRun(store, run.ID, func(eventType string, payload map[string]any) {
		store.Append(run.ID, eventType, payload)
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCancelled {
		t.Fatalf("status=%s", got.Status)
	}
	if got.Summary != "已取消联网研究：已搜索 2 组 query，读取 3 个网页，采纳 1 个来源，拒绝 2 个。" {
		t.Fatalf("summary=%q", got.Summary)
	}
	events, _ := store.Events(run.ID)
	for _, event := range events {
		if event.Type != "research.cancelled" {
			continue
		}
		stats, ok := event.Payload["stats"].(map[string]any)
		if !ok {
			t.Fatalf("cancelled payload should expose stats, got %#v", event.Payload)
		}
		if stats["query_count"] != 2 || stats["fetch_count"] != 3 || stats["accepted_evidence_count"] != 1 || stats["rejected_evidence_count"] != 2 {
			t.Fatalf("bad cancelled stats: %#v", stats)
		}
		return
	}
	t.Fatalf("missing research.cancelled event: %#v", eventTypes(events))
}

func TestInterruptedResearchRunUsesTimeoutErrorForDeadline(t *testing.T) {
	store := NewResearchRunStore()
	run := store.Create(researchrun.CreateRequest{Query: "test"})
	store.Update(run.ID, func(run *researchrun.Run) {
		run.Stats = researchrun.Stats{
			QueryCount:        1,
			SearchResultCount: 5,
			FetchCount:        5,
		}
	})
	interruptedResearchRun(store, run.ID, context.DeadlineExceeded, func(eventType string, payload map[string]any) {
		store.Append(run.ID, eventType, payload)
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusError {
		t.Fatalf("deadline should mark run as error, got %s", got.Status)
	}
	if got.Summary != "联网研究超时：已搜索 1 组 query，读取 5 个网页，采纳 0 个来源，拒绝 0 个。" {
		t.Fatalf("bad timeout summary: %q", got.Summary)
	}
	events, _ := store.Events(run.ID)
	if !hasResearchEvent(events, "research.error") || hasResearchEvent(events, "research.cancelled") {
		t.Fatalf("deadline should emit research.error instead of research.cancelled: %#v", eventTypes(events))
	}
}

func TestRunResearchEmitsSkippedEventsForInvalidAndDuplicateResults(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Broken", URL: "not a url"},
				{Title: "Research Docs", URL: "https://docs.example.com/research"},
				{Title: "Research Docs Duplicate", URL: "https://docs.example.com/research"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/research": {
					URL:          "https://docs.example.com/research",
					CanonicalURL: "https://docs.example.com/research",
					Title:        "Research Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("deep research architecture evidence ", 20),
					Snippet:      "deep research architecture evidence",
					StatusCode:   http.StatusOK,
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research architecture"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "deep research architecture",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 3,
			MaxFetches:       1,
			MaxRunSeconds:    5,
		},
	})

	events, _ := store.Events(run.ID)
	if !hasResearchEventPayload(events, "research.query.skipped", "reason", "invalid url") {
		t.Fatalf("missing invalid url skipped event: %#v", eventTypes(events))
	}
	if !hasResearchEventPayload(events, "research.query.skipped", "reason", "duplicate result") {
		t.Fatalf("missing duplicate result skipped event: %#v", eventTypes(events))
	}
}

func TestRunResearchCarriesDetectedLanguageThroughEventsAndEvidence(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "联网研究方案", URL: "https://docs.example.com/zh-research"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/zh-research": {
					URL:          "https://docs.example.com/zh-research",
					CanonicalURL: "https://docs.example.com/zh-research",
					Title:        "联网研究方案",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("联网 研究 方案 搜索 证据 引用 过程 可见 校验 ", 35),
					Snippet:      "联网研究方案搜索证据引用",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
					Language:     "zh",
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "联网研究方案"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "联网研究方案",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 1,
			MaxFetches:       1,
			MaxRunSeconds:    5,
		},
	})

	events, _ := store.Events(run.ID)
	if !hasResearchEventPayload(events, "research.fetch.done", "language", "zh") {
		t.Fatalf("fetch done should expose document language: %#v", events)
	}
	for _, event := range events {
		if event.Type != "research.evidence.accepted" {
			continue
		}
		if event.Payload["language"] != "zh" {
			t.Fatalf("accepted payload should expose language, got %#v", event.Payload)
		}
		item, ok := event.Payload["evidence_item"].(ResearchEvidence)
		if !ok {
			t.Fatalf("accepted payload should expose typed evidence item, got %#v", event.Payload["evidence_item"])
		}
		if item.Language != "zh" {
			t.Fatalf("evidence item should carry language, got %#v", item)
		}
		return
	}
	t.Fatalf("missing accepted evidence event: %#v", eventTypes(events))
}

func TestResearchSourcePolicyClassifiesAndWeightsSources(t *testing.T) {
	tests := []struct {
		url        string
		sourceType string
	}{
		{"https://example.com", "official"},
		{"https://example.com/docs/api", "docs"},
		{"https://docs.example.com/api", "docs"},
		{"https://pkg.readthedocs.io/en/latest", "docs"},
		{"https://github.com/org/repo", "github"},
		{"https://arxiv.org/abs/2501.12345", "paper"},
		{"https://openreview.net/forum?id=abc", "paper"},
		{"https://stackoverflow.com/questions/1", "community"},
		{"https://x.com/user/status/1", "social"},
		{"https://blog.vendor.example/article", "article"},
	}
	for _, tt := range tests {
		if got := classifyResearchSource(tt.url); got != tt.sourceType {
			t.Fatalf("classifyResearchSource(%q)=%q want %q", tt.url, got, tt.sourceType)
		}
	}

	if got := classifyResearchSource("https://notgithub.com/post"); got == "github" {
		t.Fatalf("domain matching should not classify notgithub.com as github")
	}
	if researchSourceWeight("docs") <= 0 || researchSourceWeight("paper") <= 0 || researchSourceWeight("official") <= 0 {
		t.Fatal("primary source types should receive positive source weight")
	}
	if researchSourceWeight("community") >= 0 || researchSourceWeight("social") >= 0 {
		t.Fatal("UGC/social source types should receive negative source weight")
	}
	if researchSourceWeight("article") != 0 {
		t.Fatal("article should be neutral by default")
	}
}

func TestResearchSourcePolicyAppliesAllowDenyUGCAndWeightOverrides(t *testing.T) {
	policy := config.ResearchSourcePolicyConfig{
		AllowDomains: []string{"docs.example.com", "github.com"},
		DenyDomains:  []string{"spam.example.com"},
		BlockUGC:     true,
		SourceWeights: map[string]float64{
			"docs": 0.35,
		},
	}

	if decision := applyResearchSourcePolicy("https://spam.example.com/post", "article", policy); decision.Allowed || decision.Reason != "source policy deny domain" {
		t.Fatalf("deny domain decision=%#v", decision)
	}
	if decision := applyResearchSourcePolicy("https://blog.example.com/post", "article", policy); decision.Allowed || decision.Reason != "source policy outside allowlist" {
		t.Fatalf("allowlist decision=%#v", decision)
	}
	if decision := applyResearchSourcePolicy("https://reddit.com/r/search/comments/1", "community", config.ResearchSourcePolicyConfig{BlockUGC: true}); decision.Allowed || decision.Reason != "source policy blocks UGC" {
		t.Fatalf("UGC decision=%#v", decision)
	}
	if decision := applyResearchSourcePolicy("https://sub.docs.example.com/guide", "docs", policy); !decision.Allowed {
		t.Fatalf("subdomain should be allowed: %#v", decision)
	}
	if got := researchSourceWeightWithPolicy("docs", policy); got != 0.35 {
		t.Fatalf("configured docs source weight=%f", got)
	}
	if got := researchSourceWeightWithPolicy("paper", policy); got != researchSourceWeight("paper") {
		t.Fatalf("unconfigured source weight should use default: %f", got)
	}
}

func TestRunResearchUsesConfiguredSourcePolicy(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{
		researchRuns: store,
		cfg: &config.Config{
			Research: config.ResearchConfig{
				SourcePolicy: config.ResearchSourcePolicyConfig{
					DenyDomains: []string{"spam.example.com"},
					SourceWeights: map[string]float64{
						"docs": 0.35,
					},
				},
			},
		},
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Research Docs", URL: "https://docs.example.com/research"},
				{Title: "Spam Summary", URL: "https://spam.example.com/summary"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/research": {
					URL:          "https://docs.example.com/research",
					CanonicalURL: "https://docs.example.com/research",
					Title:        "Research Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("deep research architecture evidence citations verification source policy ", 16),
					Snippet:      "deep research architecture evidence",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				},
				"https://spam.example.com/summary": {
					URL:          "https://spam.example.com/summary",
					CanonicalURL: "https://spam.example.com/summary",
					Title:        "Spam Summary",
					Domain:       "spam.example.com",
					Content:      strings.Repeat("deep research architecture evidence citations verification spam summary ", 16),
					Snippet:      "deep research architecture spam summary",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research architecture"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "deep research architecture",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 2,
			MaxFetches:       2,
			MaxRunSeconds:    5,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted {
		t.Fatalf("status=%s summary=%s", got.Status, got.Summary)
	}
	events, _ := store.Events(run.ID)
	foundAccepted := false
	foundRejected := false
	for _, event := range events {
		switch event.Type {
		case "research.evidence.accepted":
			if event.Payload["url"] == "https://docs.example.com/research" {
				foundAccepted = true
				if event.Payload["source_weight"] != 0.35 {
					t.Fatalf("accepted event should expose configured source weight, got %#v", event.Payload)
				}
				item, ok := event.Payload["evidence_item"].(ResearchEvidence)
				if !ok || item.SourceWeight != 0.35 {
					t.Fatalf("evidence item should carry configured source weight, got %#v", event.Payload["evidence_item"])
				}
			}
		case "research.evidence.rejected":
			if event.Payload["url"] == "https://spam.example.com/summary" {
				foundRejected = true
				if event.Payload["reason"] != "source policy deny domain" {
					t.Fatalf("policy rejection should expose reason, got %#v", event.Payload)
				}
			}
		}
	}
	if !foundAccepted || !foundRejected {
		t.Fatalf("missing policy accepted/rejected events: accepted=%v rejected=%v types=%#v", foundAccepted, foundRejected, eventTypes(events))
	}
}

func TestResearchEvidenceScoreUsesSourceWeightAndDepth(t *testing.T) {
	content := strings.Repeat("deep research citation verification architecture ", 45)
	doc := fetchedDocument{
		Title:        "Deep Research Architecture",
		Domain:       "example.com",
		CanonicalURL: "https://example.com/docs/research",
		Content:      content,
	}

	docsScore := scoreResearchEvidence("deep research architecture", doc, "docs")
	communityScore := scoreResearchEvidence("deep research architecture", doc, "community")
	if docsScore <= communityScore {
		t.Fatalf("docs score should exceed community score: docs=%f community=%f", docsScore, communityScore)
	}

	thinSocial := doc
	thinSocial.Content = "short"
	socialScore := scoreResearchEvidence("deep research architecture", thinSocial, "social")
	if socialScore >= communityScore {
		t.Fatalf("thin social source should be lower than deep community evidence: social=%f community=%f", socialScore, communityScore)
	}

	maxed := scoreResearchEvidence("deep research architecture verification citations", doc, "official")
	if maxed < 0 || maxed > 1 {
		t.Fatalf("score must be clamped to [0,1], got %f", maxed)
	}
}

func TestResearchQueryTokensMatchChinesePhrases(t *testing.T) {
	tokens := researchQueryTokens("联网搜索方案")
	if !stringSliceContains(tokens, "联网") || !stringSliceContains(tokens, "搜索") || !stringSliceContains(tokens, "方案") {
		t.Fatalf("Chinese query should expose phrase tokens, got %#v", tokens)
	}
	doc := fetchedDocument{
		Title:   "联网研究流程",
		Domain:  "example.com",
		Content: strings.Repeat("搜索 摘要 引用 方案 证据 ", 20),
	}
	if got := countResearchQueryMatches("联网搜索方案", doc); got < 3 {
		t.Fatalf("Chinese query should match partial phrase evidence, got %d tokens=%#v", got, tokens)
	}
}

func TestDetectResearchLanguageClassifiesCommonContent(t *testing.T) {
	tests := []struct {
		name string
		text string
		want string
	}{
		{
			name: "Chinese",
			text: strings.Repeat("联网研究系统需要规划搜索抓取摘要引用校验过程可见。", 8),
			want: "zh",
		},
		{
			name: "English",
			text: strings.Repeat("Network research systems need planning search fetching citation verification and visible progress. ", 8),
			want: "en",
		},
		{
			name: "Mixed",
			text: strings.Repeat("联网 research pipeline 需要 citation verification 和过程可见。", 8),
			want: "mixed",
		},
		{
			name: "Unknown",
			text: "12345 !!!",
			want: "unknown",
		},
	}
	for _, tt := range tests {
		if got := detectResearchLanguage(tt.text); got != tt.want {
			t.Fatalf("%s language=%q want %q", tt.name, got, tt.want)
		}
	}
}

func TestResearchEvidenceQualityRejectsWeakSourcesAndDomainOverconcentration(t *testing.T) {
	irrelevant := fetchedDocument{
		Title:   "Unrelated Article",
		Domain:  "blog.example.com",
		Content: strings.Repeat("generic implementation notes without the target topic ", 8),
	}
	lowRelevance := assessResearchEvidenceQuality("deep research architecture", irrelevant, "article", 0.5, 0)
	if lowRelevance.Reason != "low query relevance" {
		t.Fatalf("low relevance reason=%q quality=%#v", lowRelevance.Reason, lowRelevance)
	}
	if lowRelevance.ContentLength == 0 {
		t.Fatalf("quality should expose content length: %#v", lowRelevance)
	}

	weak := fetchedDocument{
		Title:   "Deep thread",
		Domain:  "reddit.com",
		Content: strings.Repeat("personal impressions and scattered comments ", 10),
	}
	weakSource := assessResearchEvidenceQuality("deep architecture", weak, "social", 0.4, 0)
	if weakSource.Reason != "weak source with low relevance" {
		t.Fatalf("weak source reason=%q quality=%#v", weakSource.Reason, weakSource)
	}
	if weakSource.MatchedQueryTerms != 1 {
		t.Fatalf("weak source should report matched query terms, got %#v", weakSource)
	}

	overconcentrated := fetchedDocument{
		Title:   "Deep Research Architecture",
		Domain:  "blog.example.com",
		Content: strings.Repeat("deep research architecture evidence and implementation details ", 8),
	}
	domainLimit := assessResearchEvidenceQuality("deep research architecture", overconcentrated, "article", 0.8, 2)
	if domainLimit.Reason != "domain diversity limit" {
		t.Fatalf("domain diversity reason=%q quality=%#v", domainLimit.Reason, domainLimit)
	}
}

func TestRunResearchPrioritizesRelevantAgentLandingEvidenceBeforeFetchBudget(t *testing.T) {
	store := NewResearchRunStore()
	var fetched []string
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{
					Title:   "GitHub - fighting41love/funNLP: 中文文本敏感词、语言检测、数据集列表",
					URL:     "https://github.com/fighting41love/funNLP",
					Snippet: "NLP tools, dictionaries, datasets, and phone attribution lookup.",
				},
				{
					Title:   "GitHub - jingyaogong/minimind: 从 0 训练 64M 小参数 LLM",
					URL:     "https://github.com/jingyaogong/minimind",
					Snippet: "Train a 64M-parameter LLM from scratch.",
				},
				{
					Title:   "AI Agent Production Implementation Architecture",
					URL:     "https://docs.example.com/ai-agent-production-implementation",
					Snippet: "Practical deployment architecture, guardrails, tools, workflows, and evaluation for AI agents in production.",
				},
			}, nil
		}),
		researchFetcher: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			fetched = append(fetched, rawURL)
			return fetchedDocument{
				URL:          rawURL,
				CanonicalURL: rawURL,
				Title:        "AI Agent Production Implementation Architecture",
				Domain:       "docs.example.com",
				Content:      strings.Repeat("AI agent production implementation deployment architecture guardrails tools workflow evaluation landing practice. ", 12),
				Snippet:      "AI agent production implementation deployment architecture",
				StatusCode:   http.StatusOK,
				ContentType:  "text/html",
			}, nil
		}),
	}
	run := store.Create(researchrun.CreateRequest{Query: "agent 如何落地"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "agent 如何落地",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 3,
			MaxFetches:       1,
			MaxRunSeconds:    5,
		},
	})

	if got, want := fetched, []string{"https://docs.example.com/ai-agent-production-implementation"}; !equalStringSlicesForTest(got, want) {
		t.Fatalf("fetch budget should be spent on relevant evidence, got %#v want %#v", got, want)
	}
	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted || got.Stats.AcceptedEvidenceCount != 1 {
		t.Fatalf("relevant agent landing evidence should complete run, got %#v", got)
	}
	events, _ := store.Events(run.ID)
	if !hasResearchEventPayload(events, "research.query.skipped", "reason", "low search result relevance") {
		t.Fatalf("irrelevant search results should be skipped before fetch: %#v", eventTypes(events))
	}
	for _, event := range events {
		if event.Type == "research.evidence.accepted" && event.Payload["url"] != "https://docs.example.com/ai-agent-production-implementation" {
			t.Fatalf("unexpected accepted evidence: %#v", event.Payload)
		}
	}
}

func TestRunResearchFallbackReadsLowRelevanceSearchCandidatesForVerification(t *testing.T) {
	store := NewResearchRunStore()
	var fetched []string
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{
					Title:   "Untitled technical note",
					URL:     "https://docs.example.com/agent-landing",
					Snippet: "generic result summary without useful terms",
				},
				{
					Title:   "Unrelated health management article",
					URL:     "https://medical.example.com/health",
					Snippet: "clinical diagnosis and treatment management",
				},
			}, nil
		}),
		researchFetcher: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			fetched = append(fetched, rawURL)
			if rawURL == "https://docs.example.com/agent-landing" {
				return fetchedDocument{
					URL:          rawURL,
					CanonicalURL: rawURL,
					Title:        "AI Agent Landing Architecture",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("AI agent production implementation deployment architecture guardrails workflow evaluation landing practice. ", 12),
					Snippet:      "AI agent production implementation deployment architecture",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				}, nil
			}
			return fetchedDocument{
				URL:          rawURL,
				CanonicalURL: rawURL,
				Title:        "Clinical Management",
				Domain:       "medical.example.com",
				Content:      strings.Repeat("clinical diagnosis treatment patient medical health disease therapy ", 12),
				Snippet:      "clinical diagnosis treatment",
				StatusCode:   http.StatusOK,
				ContentType:  "text/html",
			}, nil
		}),
	}
	run := store.Create(researchrun.CreateRequest{Query: "agent 如何落地"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "agent 如何落地",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 2,
			MaxFetches:       2,
			MaxRunSeconds:    5,
		},
	})

	if len(fetched) == 0 {
		t.Fatal("low-relevance search candidates should be fetched for verification when no strong candidates pass")
	}
	if slices.Contains(fetched, "https://medical.example.com/health") {
		t.Fatalf("zero-relevance unrelated candidate should not be fetched: %#v", fetched)
	}
	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted || got.Stats.AcceptedEvidenceCount != 1 {
		t.Fatalf("relevant fetched page body should be accepted, got %#v", got)
	}
	events, _ := store.Events(run.ID)
	// 放宽抓取门槛后，URL/标题里命中概念词的弱候选会直接通过主门槛被抓取，
	// 不一定再走 fallback 路径；只要相关候选被读取、且没有“相关性不足未读取”失败即可。
	if !slices.Contains(fetched, "https://docs.example.com/agent-landing") {
		t.Fatalf("relevant low-relevance candidate should still be fetched: %#v", fetched)
	}
	if hasResearchEventPayload(events, "research.error", "error", "搜索候选与问题相关性不足，未读取网页") {
		t.Fatalf("fallback should avoid no-read failure: %#v", events)
	}
}

func TestRunResearchRejectsLowQualityEvidenceWithVisibleQualityFields(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Research Docs", URL: "https://docs.example.com/research"},
				{Title: "Thin Post", URL: "https://blog.example.com/thin"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/research": {
					URL:          "https://docs.example.com/research",
					CanonicalURL: "https://docs.example.com/research",
					Title:        "Research Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("deep research architecture evidence ", 20),
					Snippet:      "deep research architecture evidence",
					StatusCode:   http.StatusOK,
				},
				"https://blog.example.com/thin": {
					URL:          "https://blog.example.com/thin",
					CanonicalURL: "https://blog.example.com/thin",
					Title:        "Thin Post",
					Domain:       "blog.example.com",
					Content:      "thin note",
					Snippet:      "thin note",
					StatusCode:   http.StatusOK,
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research architecture"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "deep research architecture",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 2,
			MaxFetches:       2,
			MaxRunSeconds:    5,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Status != researchrun.StatusCompleted {
		t.Fatalf("status=%s summary=%s", got.Status, got.Summary)
	}
	events, _ := store.Events(run.ID)
	foundRejected := false
	for _, event := range events {
		if event.Type != "research.evidence.rejected" || event.Payload["url"] != "https://blog.example.com/thin" {
			continue
		}
		foundRejected = true
		if event.Payload["reason"] != "content too short after extraction" {
			t.Fatalf("quality rejection should expose reason, got %#v", event.Payload)
		}
		if event.Payload["source_type"] != "article" {
			t.Fatalf("quality rejection should expose source type, got %#v", event.Payload)
		}
		if _, ok := event.Payload["score"].(float64); !ok {
			t.Fatalf("quality rejection should expose score, got %#v", event.Payload)
		}
		if event.Payload["content_length"] != 9 {
			t.Fatalf("quality rejection should expose content length, got %#v", event.Payload)
		}
		if event.Payload["matched_query_terms"] != 0 {
			t.Fatalf("quality rejection should expose matched query terms, got %#v", event.Payload)
		}
	}
	if !foundRejected {
		t.Fatalf("missing quality rejection event: %#v", eventTypes(events))
	}
}

func TestRunResearchRejectsNearDuplicateEvidenceWithVisibleSimilarity(t *testing.T) {
	baseContent := strings.Repeat("deep research architecture evidence citation verification planning fetching synthesis source ranking answer verifier ", 18)
	store := NewResearchRunStore()
	server := &Server{
		researchRuns: store,
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Research Docs", URL: "https://docs.example.com/research"},
				{Title: "Research Mirror", URL: "https://mirror.example.com/research-copy"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/research": {
					URL:          "https://docs.example.com/research",
					CanonicalURL: "https://docs.example.com/research",
					Title:        "Research Docs",
					Domain:       "docs.example.com",
					Content:      baseContent,
					Snippet:      "deep research architecture evidence",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				},
				"https://mirror.example.com/research-copy": {
					URL:          "https://mirror.example.com/research-copy",
					CanonicalURL: "https://mirror.example.com/research-copy",
					Title:        "Research Mirror",
					Domain:       "mirror.example.com",
					Content:      baseContent + "minor rewrite",
					Snippet:      "deep research architecture evidence mirror",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "deep research architecture"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "deep research architecture",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 2,
			MaxFetches:       2,
			MaxRunSeconds:    5,
		},
	})

	got, ok := store.Get(run.ID)
	if !ok {
		t.Fatal("run missing")
	}
	if got.Stats.AcceptedEvidenceCount != 1 || got.Stats.RejectedEvidenceCount != 1 {
		t.Fatalf("near duplicate should leave one accepted and one rejected source: %#v", got.Stats)
	}
	events, _ := store.Events(run.ID)
	for _, event := range events {
		if event.Type != "research.evidence.rejected" || event.Payload["url"] != "https://mirror.example.com/research-copy" {
			continue
		}
		if event.Payload["reason"] != "near duplicate content" {
			t.Fatalf("near duplicate rejection should expose reason, got %#v", event.Payload)
		}
		similarity, ok := event.Payload["duplicate_similarity"].(float64)
		if !ok || similarity < 0.86 {
			t.Fatalf("near duplicate rejection should expose similarity, got %#v", event.Payload)
		}
		return
	}
	t.Fatalf("missing near duplicate rejection event: %#v", eventTypes(events))
}

func TestResearchAnswerVerifierScoresLongMultiCitationLinePerSentence(t *testing.T) {
	evidence := []ResearchEvidence{
		{
			CitationID: 1,
			Title:      "Hermes Agent 持久记忆与技能",
			Domain:     "hermes.example.com",
			SourceType: "docs",
			Content:    strings.Repeat("Hermes Agent 支持持久记忆，能自动创建可复用技能，并通过 Telegram Discord Slack 等多平台消息网关挂载 cron 定时任务执行无人值守操作。", 4),
		},
		{
			CitationID: 2,
			Title:      "Agent 框架 GitHub Star 统计",
			Domain:     "github.example.com",
			SourceType: "article",
			Content:    strings.Repeat("2026 年主流 Agent 框架在 GitHub 上的总 Star 数已超过 13.5 万，开源项目和商业平台均提供可复用的落地模板。", 4),
		},
	}
	// 一行里塞多个有据事实 + 尾部多引用，旧的整行校验会把它整体压成 unsupported。
	answer := "Hermes Agent 定位为随你成长的 AI 智能体，支持持久记忆、自动技能创建、多平台消息网关，可挂载 cron 定时任务执行无人值守操作[1]。2026 年主流框架 GitHub 总 Star 数超 13.5 万，开源项目和商业平台均已提供可复用的落地模板[2]。"

	verification := verifyResearchAnswer(answer, evidence)
	if verification.UnsupportedClaims != 0 {
		t.Fatalf("evidence-backed sentences should not be flagged unsupported: %#v", verification)
	}
	if verification.SupportedClaims < 2 {
		t.Fatalf("both cited sentences should count as supported: %#v", verification)
	}
	if verification.Status != "supported" {
		t.Fatalf("status should be supported, got %s: %#v", verification.Status, verification)
	}
}

func TestResearchAnswerVerifierStillFlagsUnrelatedSentenceInMixedLine(t *testing.T) {
	evidence := []ResearchEvidence{
		{
			CitationID: 1,
			Title:      "Hermes Agent 记忆",
			Domain:     "hermes.example.com",
			SourceType: "docs",
			Content:    strings.Repeat("Hermes Agent 支持持久记忆，能自动创建可复用技能。", 6),
		},
	}
	// 第一句有据，第二句引用了无关来源（臆测），逐句校验必须只放行第一句、拦下第二句。
	answer := "Hermes Agent 支持持久记忆并能自动创建技能[1]。该系统还能完全自主完成量子计算芯片的物理制造[1]。"

	verification := verifyResearchAnswer(answer, evidence)
	if verification.SupportedClaims < 1 {
		t.Fatalf("the grounded sentence should be supported: %#v", verification)
	}
	if verification.UnsupportedClaims < 1 {
		t.Fatalf("the unrelated cited sentence must still be flagged unsupported: %#v", verification)
	}
}

func TestResearchConflictAndVerificationReportsAreStructured(t *testing.T) {
	evidence := []ResearchEvidence{
		{
			CitationID: 1,
			Domain:     "docs.example.com",
			SourceType: "docs",
			Content:    "当前方案可行，联网研究管线可以通过 planning search fetching evidence verification synthesis 形成闭环。",
		},
		{CitationID: 2, Domain: "github.com", SourceType: "github"},
		{CitationID: 3, Domain: "reddit.com", SourceType: "community"},
	}

	conflicts := checkResearchConflicts(evidence)
	if conflicts.Status != "agreement_limited" || conflicts.SourceCount != 3 || conflicts.DomainCount != 3 || conflicts.WeakCount != 1 {
		t.Fatalf("bad conflict report: %#v", conflicts)
	}
	if len(conflicts.SourceTypes) != 3 || conflicts.SourceTypes[0] != "community" || conflicts.SourceTypes[1] != "docs" || conflicts.SourceTypes[2] != "github" {
		t.Fatalf("source types should be sorted and complete: %#v", conflicts.SourceTypes)
	}

	answer := "结论：当前方案可行。[1]\n风险：仍有一条结论没有引用。"
	verification := verifyResearchAnswer(answer, evidence)
	if verification.Status != "unsupported_claims" {
		t.Fatalf("status=%s report=%#v", verification.Status, verification)
	}
	if verification.SupportedClaims != 1 || verification.UnsupportedClaims != 1 || verification.CitationCount != 1 || verification.EvidenceCount != 3 {
		t.Fatalf("bad verification report: %#v", verification)
	}
	if verification.CoverageRatio != 0.5 {
		t.Fatalf("coverage ratio=%f", verification.CoverageRatio)
	}
}

func TestResearchAnswerVerifierRejectsUnrelatedCitedClaim(t *testing.T) {
	evidence := []ResearchEvidence{
		{
			CitationID: 1,
			Title:      "Source Policy Docs",
			Domain:     "docs.example.com",
			SourceType: "docs",
			Content:    strings.Repeat("Source policy filters allowed domains and blocks weak UGC evidence before synthesis. ", 8),
		},
	}
	answer := "结论：浏览器渲染能够处理所有动态页面并自动解决验证码。[1]"

	verification := verifyResearchAnswer(answer, evidence)
	if verification.Status != "unsupported_claims" {
		t.Fatalf("status=%s report=%#v", verification.Status, verification)
	}
	if verification.SupportedClaims != 0 || verification.UnsupportedClaims != 1 || verification.CitationCount != 1 {
		t.Fatalf("unrelated citation should not support the claim: %#v", verification)
	}
	if len(verification.UnsupportedClaimTexts) != 1 || !strings.Contains(verification.UnsupportedClaimTexts[0], "浏览器渲染") {
		t.Fatalf("unsupported claim text should be exposed: %#v", verification.UnsupportedClaimTexts)
	}
}

func TestResearchCitationPolicyRemovesInvalidAndReportsUnusedCitations(t *testing.T) {
	evidence := []ResearchEvidence{
		{CitationID: 1, Title: "Docs"},
		{CitationID: 2, Title: "Paper"},
	}
	cleaned, report := applyResearchCitationPolicy("结论：研究管线可行。[1][9]\n补充：未引用第二个来源。", evidence)

	if strings.Contains(cleaned, "[9]") {
		t.Fatalf("invalid citation should be removed, got %q", cleaned)
	}
	if !strings.Contains(cleaned, "[1]") {
		t.Fatalf("valid citation should remain, got %q", cleaned)
	}
	if len(report.InvalidCitations) != 1 || report.InvalidCitations[0] != 9 {
		t.Fatalf("invalid citations not reported: %#v", report)
	}
	if len(report.UnusedCitations) != 1 || report.UnusedCitations[0] != 2 {
		t.Fatalf("unused citations not reported: %#v", report)
	}
}

func TestResearchConflictCheckerDetectsOpposingClaimPolarity(t *testing.T) {
	evidence := []ResearchEvidence{
		{
			CitationID: 1,
			Title:      "Renderer Docs",
			Domain:     "docs.example.com",
			SourceType: "docs",
			Content:    "Browser rendering is supported for dynamic research pages. The extractor keeps citations stable.",
		},
		{
			CitationID: 2,
			Title:      "Renderer Issue",
			Domain:     "github.com",
			SourceType: "github",
			Content:    "Browser rendering is not supported for dynamic research pages. Teams must fetch static HTML only.",
		},
	}

	conflicts := checkResearchConflicts(evidence)
	if conflicts.Status != "conflicting_evidence" {
		t.Fatalf("status=%s report=%#v", conflicts.Status, conflicts)
	}
	if conflicts.ConflictCount != 1 || len(conflicts.ConflictingClaims) != 1 {
		t.Fatalf("expected one conflicting claim, got %#v", conflicts)
	}
	if !strings.Contains(conflicts.ConflictingClaims[0], "Renderer Docs") || !strings.Contains(conflicts.ConflictingClaims[0], "Renderer Issue") {
		t.Fatalf("conflicting claim should name both sources: %#v", conflicts.ConflictingClaims)
	}
}

func TestResearchSynthesisPromptAdaptsStructureToLearningQuestion(t *testing.T) {
	llm := &discussionMockLLM{
		responses: []string{"结论：学习 AI Agent 应先按基础、实践、项目三段推进。[1]"},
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
	evidence := []ResearchEvidence{
		{
			CitationID: 1,
			Title:      "AI Agent Learning Guide",
			URL:        "https://docs.example.com/agent-learning",
			SourceType: "docs",
			Content:    strings.Repeat("学习 AI Agent 应该先理解 LLM、工具调用、记忆、规划和评估，再用 LangChain 或 LangGraph 做一个能搜索和总结的项目。", 8),
		},
	}

	_ = server.synthesizeResearchAnswer(context.Background(), "怎么学习 AI Agent", evidence, "deepseek", "deepseek-chat", 4000)

	calls := llm.lastCalls()
	if len(calls) != 1 {
		t.Fatalf("expected one synthesis call, got %#v", calls)
	}
	for _, banned := range []string{"产品方案、技术方案、学术/论文调研、风险和下一步", "产品方案", "学术/论文调研"} {
		if strings.Contains(calls[0].system, banned) {
			t.Fatalf("synthesis system prompt should not force fixed research sections %q: %s", banned, calls[0].system)
		}
	}
	if !strings.Contains(calls[0].system, "根据用户问题选择结构") || !strings.Contains(calls[0].system, "学习路径") {
		t.Fatalf("synthesis system prompt should ask for query-shaped structure, got: %s", calls[0].system)
	}
}

func TestResearchSynthesisTokenBudgetAdaptsToQuestionAndEvidence(t *testing.T) {
	shortLLM := &discussionMockLLM{responses: []string{"短答。[1]"}}
	shortServer := &Server{
		llmClient: shortLLM,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	shortEvidence := []ResearchEvidence{{
		CitationID: 1,
		Title:      "Agent overview",
		URL:        "https://docs.example.com/agent",
		Content:    "AI Agent 是能结合模型、工具和记忆完成任务的软件系统。",
	}}

	_ = shortServer.synthesizeResearchAnswer(context.Background(), "AI Agent 是什么", shortEvidence, "deepseek", "deepseek-chat", 12000)
	shortCalls := shortLLM.lastCalls()
	if len(shortCalls) != 1 {
		t.Fatalf("expected one short synthesis call, got %#v", shortCalls)
	}

	longLLM := &discussionMockLLM{responses: []string{"长答。[1]"}}
	longServer := &Server{
		llmClient: longLLM,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
	longEvidence := []ResearchEvidence{}
	for i := 1; i <= 8; i++ {
		longEvidence = append(longEvidence, ResearchEvidence{
			CitationID: i,
			Title:      "Agent learning source " + strconv.Itoa(i),
			URL:        "https://docs.example.com/agent/" + strconv.Itoa(i),
			Content:    strings.Repeat("学习 AI Agent 需要模型基础、工具调用、规划、记忆、评估、项目实践和部署监控。", 80),
		})
	}

	_ = longServer.synthesizeResearchAnswer(
		context.Background(),
		"请详细、系统、完整地给出学习 AI Agent 的路线、实践项目、资源选择、风险和下一步计划",
		longEvidence,
		"deepseek",
		"deepseek-chat",
		128000,
	)
	longCalls := longLLM.lastCalls()
	if len(longCalls) != 1 {
		t.Fatalf("expected one long synthesis call, got %#v", longCalls)
	}
	if shortCalls[0].maxTokens > 5000 {
		t.Fatalf("simple research should not spend a large answer budget, got %d", shortCalls[0].maxTokens)
	}
	if shortCalls[0].maxTokens >= longCalls[0].maxTokens {
		t.Fatalf("complex research should receive more response tokens, short=%d long=%d", shortCalls[0].maxTokens, longCalls[0].maxTokens)
	}
	if longCalls[0].maxTokens <= 20000 {
		t.Fatalf("complex research should scale beyond the old token ceiling, got %d", longCalls[0].maxTokens)
	}
	if longCalls[0].maxTokens > 128000 {
		t.Fatalf("dynamic answer budget must not exceed configured cap, got %d", longCalls[0].maxTokens)
	}
}

func TestResearchVerificationNoticeIsUserReadable(t *testing.T) {
	report := ResearchVerificationReport{
		UnsupportedClaims:     17,
		WeaklySupportedClaims: 13,
		UnsupportedClaimTexts: []string{"AutoGPT 开发效率可提升 4-6 倍。", "扣子封装感知规划行动能力。"},
		WeakClaimTexts:        []string{"LangChain 30 行代码即可完成完整 Agent。"},
		CitationCoverageRatio: 0.3,
		CoverageRatio:         0.2,
		SupportedClaims:       2,
		CitationCount:         4,
		EvidenceCount:         4,
	}

	answer := appendResearchVerificationNotice("结论：先按基础、实践、项目推进。", report)

	if strings.Contains(answer, "17 条结论") || strings.Contains(answer, "13 条结论") || strings.Contains(answer, "已在过程校验中标记") {
		t.Fatalf("verification notice should not expose noisy internal counts: %q", answer)
	}
	if !strings.Contains(answer, "证据复核提示") || !strings.Contains(answer, "部分结论的证据支撑偏弱") {
		t.Fatalf("verification notice should be concise and user-readable: %q", answer)
	}
}

func TestRunResearchForcesConflictNoticeIntoFinalAnswer(t *testing.T) {
	store := NewResearchRunStore()
	llm := &discussionMockLLM{
		responses: []string{
			`{"goal":"验证冲突提示","questions":["冲突如何呈现"],"queries":[]}`,
			"结论：Browser rendering is supported for dynamic research pages.[1]",
		},
	}
	server := &Server{
		researchRuns: store,
		llmClient:    llm,
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			return []webSearchResult{
				{Title: "Renderer Docs", URL: "https://docs.example.com/renderer"},
				{Title: "Renderer Issue", URL: "https://github.com/example/renderer/issues/1"},
			}, nil
		}),
		researchFetcher: fakeResearchFetcher{
			docs: map[string]fetchedDocument{
				"https://docs.example.com/renderer": {
					URL:          "https://docs.example.com/renderer",
					CanonicalURL: "https://docs.example.com/renderer",
					Title:        "Renderer Docs",
					Domain:       "docs.example.com",
					Content:      strings.Repeat("Browser rendering is supported for dynamic research pages. The extractor keeps citations stable. ", 8),
					Snippet:      "Browser rendering is supported for dynamic research pages.",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				},
				"https://github.com/example/renderer/issues/1": {
					URL:          "https://github.com/example/renderer/issues/1",
					CanonicalURL: "https://github.com/example/renderer/issues/1",
					Title:        "Renderer Issue",
					Domain:       "github.com",
					Content:      strings.Repeat("Browser rendering is not supported for dynamic research pages. Teams must fetch static HTML only. ", 8),
					Snippet:      "Browser rendering is not supported for dynamic research pages.",
					StatusCode:   http.StatusOK,
					ContentType:  "text/html",
				},
			},
		},
	}
	run := store.Create(researchrun.CreateRequest{Query: "browser rendering dynamic research pages"})

	server.runResearch(context.Background(), run.ID, researchrun.CreateRequest{
		Query: "browser rendering dynamic research pages",
		BudgetHint: &researchrun.Budget{
			MaxQueries:       1,
			MaxSearchResults: 2,
			MaxFetches:       2,
			MaxRunSeconds:    5,
		},
	})

	events, _ := store.Events(run.ID)
	var sawConflict, sawDone bool
	for _, event := range events {
		switch event.Type {
		case "research.conflict.checked":
			sawConflict = true
			if event.Payload["status"] != "conflicting_evidence" || event.Payload["conflict_count"] != 1 {
				t.Fatalf("expected conflicting evidence report, got %#v", event.Payload)
			}
		case "research.done":
			sawDone = true
			answer, _ := event.Payload["answer"].(string)
			if !strings.Contains(answer, "证据冲突提示") || !strings.Contains(answer, "最终结论需要按不确定处理") {
				t.Fatalf("final answer should force conflict uncertainty, got %q", answer)
			}
		}
	}
	if !sawConflict || !sawDone {
		t.Fatalf("missing conflict/done events: %#v", eventTypes(events))
	}
}

func TestRetryResearchSynthesisReusesAcceptedEvidenceWithoutFetching(t *testing.T) {
	store := NewResearchRunStore()
	run := store.Create(researchrun.CreateRequest{Query: "retry synthesis research"})
	evidence := []ResearchEvidence{
		{
			ID:           "ev-1",
			URL:          "https://docs.example.com/retry",
			CanonicalURL: "https://docs.example.com/retry",
			Title:        "Retry Synthesis Docs",
			Domain:       "docs.example.com",
			SourceType:   "docs",
			Status:       "accepted",
			Snippet:      "retry synthesis research evidence citations verification",
			Score:        0.92,
			CitationID:   1,
			Content:      strings.Repeat("retry synthesis research evidence citations verification ", 10),
		},
	}
	store.Update(run.ID, func(run *researchrun.Run) {
		run.Status = researchrun.StatusError
		run.Stats = researchrun.Stats{
			QueryCount:            1,
			SearchResultCount:     1,
			FetchCount:            1,
			AcceptedEvidenceCount: 1,
			RejectedEvidenceCount: 0,
		}
	})
	store.Append(run.ID, "research.done", map[string]any{
		"answer":   "旧答案",
		"summary":  "旧 summary",
		"evidence": evidence,
		"stats":    researchStatsPayload(researchrun.Stats{QueryCount: 1, SearchResultCount: 1, FetchCount: 1, AcceptedEvidenceCount: 1}),
	})
	server := &Server{
		researchRuns: store,
		llmClient: &discussionMockLLM{
			responses: []string{"结论：retry synthesis research evidence citations verification 可复用已有证据重新综合。[1]"},
		},
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
		researchProvider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			t.Fatal("retry synthesis must not search")
			return nil, nil
		}),
		researchFetcher: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			t.Fatal("retry synthesis must not fetch")
			return fetchedDocument{}, nil
		}),
	}
	router := server.Router()

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/research/runs/"+run.ID+"/retry-synthesis", bytes.NewReader([]byte(`{}`))))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response researchrun.SynthesisRetryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.RunID != run.ID || response.Status != researchrun.StatusCompleted {
		t.Fatalf("bad retry response: %#v", response)
	}
	if got := eventTypes(response.Events); !equalStringSlicesForTest(got, []string{"research.synthesis.started", "research.answer.delta", "research.verification.done", "research.done"}) {
		t.Fatalf("retry should append synthesis-only events, got %#v", got)
	}
	for _, event := range response.Events {
		if event.Payload["retry"] != true {
			t.Fatalf("retry event should be marked retry: %#v", event)
		}
		if event.Type == "research.done" {
			answer, _ := event.Payload["answer"].(string)
			if !strings.Contains(answer, "重新综合") || !strings.Contains(answer, "[1]") {
				t.Fatalf("retry answer should come from synthesis retry: %q", answer)
			}
		}
	}
	got, ok := store.Get(run.ID)
	if !ok || got.Status != researchrun.StatusCompleted || got.Stats.FetchCount != 1 || got.Stats.QueryCount != 1 {
		t.Fatalf("retry should preserve existing run stats and complete run: ok=%v run=%#v", ok, got)
	}
}

func TestResearchRunEventsEndpointStreamsExistingEvents(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{researchRuns: store}
	router := server.Router()
	run := store.Create(researchrun.CreateRequest{Query: "test"})
	store.Append(run.ID, "research.started", map[string]any{"query": "test"})
	store.Append(run.ID, "research.done", map[string]any{"summary": "done"})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/research/runs/"+run.ID+"/events", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var types []string
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		var event researchrun.Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			t.Fatalf("invalid event line %q: %v", scanner.Text(), err)
		}
		types = append(types, event.Type)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if len(types) != 2 || types[0] != "research.started" || types[1] != "research.done" {
		t.Fatalf("types=%v", types)
	}
}

func TestResearchRunEventsEndpointKeepsTerminalEvents(t *testing.T) {
	for _, terminal := range []string{"research.error", "research.cancelled"} {
		t.Run(terminal, func(t *testing.T) {
			store := NewResearchRunStore()
			server := &Server{researchRuns: store}
			router := server.Router()
			run := store.Create(researchrun.CreateRequest{Query: "test"})
			store.Append(run.ID, "research.started", map[string]any{"query": "test"})
			store.Append(run.ID, terminal, map[string]any{"summary": terminal})

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/research/runs/"+run.ID+"/events", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
			}
			var types []string
			scanner := bufio.NewScanner(rec.Body)
			for scanner.Scan() {
				var event researchrun.Event
				if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
					t.Fatalf("invalid event line %q: %v", scanner.Text(), err)
				}
				types = append(types, event.Type)
			}
			if err := scanner.Err(); err != nil {
				t.Fatal(err)
			}
			if len(types) != 2 || types[0] != "research.started" || types[1] != terminal {
				t.Fatalf("types=%v", types)
			}
		})
	}
}

func TestCancelResearchRunEndpointCallsCancel(t *testing.T) {
	store := NewResearchRunStore()
	server := &Server{researchRuns: store}
	router := server.Router()
	run := store.Create(researchrun.CreateRequest{Query: "test"})
	var called atomic.Bool
	store.SetCancel(run.ID, func() { called.Store(true) })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/research/runs/"+run.ID+"/cancel", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !called.Load() {
		t.Fatal("cancel func was not called")
	}
}

func TestResearchTTLCacheCachesSearchAndFetchWithinTTL(t *testing.T) {
	currentTime := time.Date(2026, 6, 2, 10, 0, 0, 0, time.UTC)
	cache := NewResearchTTLCache(time.Minute)
	cache.now = func() time.Time { return currentTime }

	var searchCalls int32
	provider := cachedResearchProvider{
		cache: cache,
		inner: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			atomic.AddInt32(&searchCalls, 1)
			return []webSearchResult{{Title: "Docs", URL: "https://example.com/docs", Snippet: query}}, nil
		}),
	}
	firstSearch, err := provider.Search(context.Background(), " Deep   Research ", 2)
	if err != nil {
		t.Fatal(err)
	}
	firstSearch[0].Title = "mutated"
	secondSearch, err := provider.Search(context.Background(), "deep research", 2)
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&searchCalls) != 1 {
		t.Fatalf("expected cached search call count 1, got %d", searchCalls)
	}
	if secondSearch[0].Title != "Docs" {
		t.Fatalf("cached search result should be cloned, got %#v", secondSearch)
	}
	currentTime = currentTime.Add(2 * time.Minute)
	if _, err := provider.Search(context.Background(), "deep research", 2); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&searchCalls) != 2 {
		t.Fatalf("expected expired search to call inner again, got %d", searchCalls)
	}

	var fetchCalls int32
	fetcher := cachedResearchFetcher{
		cache: cache,
		inner: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			atomic.AddInt32(&fetchCalls, 1)
			return fetchedDocument{URL: rawURL, CanonicalURL: "https://example.com/research", Title: "Research", Content: "cached fetch content"}, nil
		}),
	}
	currentTime = time.Date(2026, 6, 2, 11, 0, 0, 0, time.UTC)
	firstDoc, err := fetcher.Fetch(context.Background(), "https://example.com/research#intro")
	if err != nil {
		t.Fatal(err)
	}
	secondDoc, err := fetcher.Fetch(context.Background(), "https://example.com/research")
	if err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&fetchCalls) != 1 {
		t.Fatalf("expected cached fetch call count 1, got %d", fetchCalls)
	}
	if firstDoc.Title != secondDoc.Title {
		t.Fatalf("expected cached document, got first=%#v second=%#v", firstDoc, secondDoc)
	}
	currentTime = currentTime.Add(2 * time.Minute)
	if _, err := fetcher.Fetch(context.Background(), "https://example.com/research"); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(&fetchCalls) != 2 {
		t.Fatalf("expected expired fetch to call inner again, got %d", fetchCalls)
	}
}

func TestResearchTTLCacheDoesNotCacheErrors(t *testing.T) {
	cache := NewResearchTTLCache(time.Minute)

	var searchCalls int32
	provider := cachedResearchProvider{
		cache: cache,
		inner: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
			if atomic.AddInt32(&searchCalls, 1) == 1 {
				return nil, errors.New("search failed")
			}
			return []webSearchResult{{Title: "Docs", URL: "https://example.com/docs"}}, nil
		}),
	}
	if _, err := provider.Search(context.Background(), "research", 1); err == nil {
		t.Fatal("expected first search to fail")
	}
	if _, err := provider.Search(context.Background(), "research", 1); err != nil {
		t.Fatalf("expected second search to reach inner and succeed, got %v", err)
	}
	if atomic.LoadInt32(&searchCalls) != 2 {
		t.Fatalf("expected search errors not to cache, got %d calls", searchCalls)
	}

	var fetchCalls int32
	fetcher := cachedResearchFetcher{
		cache: cache,
		inner: fakeResearchFetcherFunc(func(ctx context.Context, rawURL string) (fetchedDocument, error) {
			if atomic.AddInt32(&fetchCalls, 1) == 1 {
				return fetchedDocument{}, errors.New("fetch failed")
			}
			return fetchedDocument{URL: rawURL, Title: "Docs", Content: "content"}, nil
		}),
	}
	if _, err := fetcher.Fetch(context.Background(), "https://example.com/docs"); err == nil {
		t.Fatal("expected first fetch to fail")
	}
	if _, err := fetcher.Fetch(context.Background(), "https://example.com/docs"); err != nil {
		t.Fatalf("expected second fetch to reach inner and succeed, got %v", err)
	}
	if atomic.LoadInt32(&fetchCalls) != 2 {
		t.Fatalf("expected fetch errors not to cache, got %d calls", fetchCalls)
	}
}

func TestWebFetcherExtractsReadableHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<head><title>Example Research Page</title><style>.hidden{display:none}</style></head>
				<body>
					<script>window.noise = true</script>
					<h1>Deep Research</h1>
					<p>` + strings.Repeat("This page explains deep research systems with planning, search, fetching, evidence ranking, citations, and verification. ", 4) + `</p>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	doc, err := webFetcher{}.Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Example Research Page" {
		t.Fatalf("title=%q", doc.Title)
	}
	if !strings.Contains(doc.Content, "evidence ranking") || strings.Contains(doc.Content, "window.noise") {
		t.Fatalf("bad extracted content: %q", doc.Content)
	}
	if doc.Language != "en" {
		t.Fatalf("language=%q", doc.Language)
	}
}

func TestWebFetcherDetectsChineseReadableHTMLLanguage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<head><title>中文研究页面</title></head>
				<body>
					<p>` + strings.Repeat("联网研究系统需要规划搜索抓取摘要引用校验过程可见。", 10) + `</p>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	doc, err := webFetcher{}.Fetch(context.Background(), server.URL+"/zh")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Language != "zh" {
		t.Fatalf("language=%q doc=%#v", doc.Language, doc)
	}
}

func TestWebFetcherUsesHTMLCanonicalURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<head>
					<title>Canonical Research Page</title>
					<link rel="canonical" href="/canonical/research-page">
				</head>
				<body>
					<h1>Canonical Research</h1>
					<p>` + strings.Repeat("This canonical page explains research systems, evidence extraction, source ranking, citation assignment, conflict checking, and answer verification. ", 4) + `</p>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	doc, err := webFetcher{}.Fetch(context.Background(), server.URL+"/tracking?utm_source=test")
	if err != nil {
		t.Fatal(err)
	}
	if doc.CanonicalURL != server.URL+"/canonical/research-page" {
		t.Fatalf("canonical url=%q", doc.CanonicalURL)
	}
}

func TestWebFetcherRejectsHTMLNoIndexMeta(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<head>
					<title>NoIndex Research Page</title>
					<meta name="robots" content="noindex,nofollow">
				</head>
				<body>
					<p>` + strings.Repeat("This page should not be used as research evidence because the publisher marks it noindex. ", 5) + `</p>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	_, err := webFetcher{}.Fetch(context.Background(), server.URL)
	if err == nil || err.Error() != "noindex content" {
		t.Fatalf("expected noindex rejection, got %v", err)
	}
}

func TestWebFetcherRejectsXRobotsNoIndex(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		_, _ = w.Write([]byte(`
			<html>
				<head><title>X Robots Research Page</title></head>
				<body>
					<p>` + strings.Repeat("This page should not be used as research evidence because X-Robots-Tag marks it noindex. ", 5) + `</p>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	_, err := webFetcher{}.Fetch(context.Background(), server.URL)
	if err == nil || err.Error() != "noindex content" {
		t.Fatalf("expected noindex rejection, got %v", err)
	}
}

func TestWebFetcherRejectsRobotsDisallow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /private\n"))
		case "/private/research":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`
				<html><head><title>Private Research</title></head><body>
				<p>` + strings.Repeat("This page is disallowed by robots.txt and should not be fetched for research evidence. ", 5) + `</p>
				</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	_, err := webFetcher{}.Fetch(context.Background(), server.URL+"/private/research")
	if err == nil || err.Error() != "robots disallow" {
		t.Fatalf("expected robots disallow, got %v", err)
	}
}

func TestWebFetcherAllowsRobotsSpecificAllow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("User-agent: *\nDisallow: /research\nAllow: /research/allowed\n"))
		case "/research/allowed/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`
				<html><head><title>Allowed Research</title></head><body>
				<p>` + strings.Repeat("This allowed page explains research retrieval, evidence extraction, citation assignment, conflict checking, and answer verification. ", 4) + `</p>
				</body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	doc, err := webFetcher{}.Fetch(context.Background(), server.URL+"/research/allowed/page")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Allowed Research" {
		t.Fatalf("title=%q", doc.Title)
	}
}

func TestWebFetcherRetriesTransientServerError(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		if attempts.Add(1) == 1 {
			http.Error(w, "temporary", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html><head><title>Retry Research</title></head><body>
			<p>` + strings.Repeat("This retryable page eventually explains research retrieval, evidence extraction, citation assignment, conflict checking, and answer verification. ", 4) + `</p>
			</body></html>`))
	}))
	defer server.Close()

	doc, err := webFetcher{retryDelay: time.Millisecond}.Fetch(context.Background(), server.URL+"/retry")
	if err != nil {
		t.Fatal(err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("fetch attempts=%d", attempts.Load())
	}
	if doc.Title != "Retry Research" {
		t.Fatalf("title=%q", doc.Title)
	}
}

func TestWebFetcherReportsRetryExhaustionForRateLimit(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		attempts.Add(1)
		http.Error(w, "rate limited", http.StatusTooManyRequests)
	}))
	defer server.Close()

	_, err := webFetcher{retryDelay: time.Millisecond}.Fetch(context.Background(), server.URL+"/limited")
	if err == nil || err.Error() != "status 429 after 3 attempts" {
		t.Fatalf("expected retry exhaustion diagnostic, got %v", err)
	}
	if attempts.Load() != 3 {
		t.Fatalf("fetch attempts=%d", attempts.Load())
	}
}

func TestWebFetcherReportsBrowserRenderingRequiredForDynamicPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<head><title>Dynamic Research App</title></head>
				<body>
					<div id="root"></div>
					<p>You need to enable JavaScript to run this app.</p>
					<script type="module" src="/assets/app.js"></script>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	_, err := webFetcher{}.Fetch(context.Background(), server.URL)
	if err == nil || err.Error() != "browser rendering required" {
		t.Fatalf("expected browser rendering diagnostic, got %v", err)
	}
}

func TestWebFetcherUsesBrowserRendererForDynamicPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`
			<html>
				<head><title>Dynamic Research App</title></head>
				<body>
					<div id="root"></div>
					<p>You need to enable JavaScript to run this app.</p>
					<script type="module" src="/assets/app.js"></script>
				</body>
			</html>
		`))
	}))
	defer server.Close()

	var called atomic.Bool
	var requestedURL string
	renderedText := strings.Repeat("Rendered research page explains browser assisted fetching, planning, search, evidence ranking, citations, verification, and synthesis. ", 3)
	doc, err := webFetcher{
		renderer: fakeBrowserRenderer{
			called:       &called,
			requestedURL: &requestedURL,
			page: renderedPage{
				URL:     server.URL + "/rendered",
				Title:   "Rendered Research App",
				Text:    renderedText,
				Snippet: "Rendered research page explains browser assisted fetching.",
			},
		},
	}.Fetch(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !called.Load() || requestedURL != server.URL {
		t.Fatalf("renderer was not called with final URL: called=%v url=%q", called.Load(), requestedURL)
	}
	if !doc.Rendered {
		t.Fatalf("document should be marked rendered: %#v", doc)
	}
	if doc.CanonicalURL != server.URL+"/rendered" || doc.Title != "Rendered Research App" {
		t.Fatalf("rendered metadata not used: %#v", doc)
	}
	if doc.ContentType != "text/html" || doc.StatusCode != http.StatusOK {
		t.Fatalf("bad rendered transport metadata: %#v", doc)
	}
	if !strings.Contains(doc.Content, "browser assisted fetching") || !strings.Contains(doc.Snippet, "browser assisted fetching") {
		t.Fatalf("rendered content not used: %#v", doc)
	}
}

func TestChromeHeadlessRendererRendersDOMWithDumpDOM(t *testing.T) {
	dir := t.TempDir()
	argsPath := filepath.Join(dir, "args.txt")
	browserPath := filepath.Join(dir, "fake-browser")
	renderedText := strings.Repeat("Rendered browser output explains dynamic research pages, JavaScript rendering, evidence extraction, canonical handling, citation verification, and synthesis. ", 3)
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > " + strconv.Quote(argsPath) + "\n" +
		"cat <<'HTML'\n" +
		"<html><head><title>Rendered Browser Page</title></head><body><main><p>" + renderedText + "</p></main></body></html>\n" +
		"HTML\n"
	if err := os.WriteFile(browserPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	page, err := chromeHeadlessRenderer{executable: browserPath, timeout: 2 * time.Second}.Render(context.Background(), "https://example.com/dynamic")
	if err != nil {
		t.Fatal(err)
	}
	if page.Title != "Rendered Browser Page" {
		t.Fatalf("title=%q", page.Title)
	}
	if !strings.Contains(page.Text, "JavaScript rendering") || !strings.Contains(page.Snippet, "JavaScript rendering") {
		t.Fatalf("rendered text not extracted: %#v", page)
	}
	data, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatal(err)
	}
	args := string(data)
	if !strings.Contains(args, "--dump-dom") || !strings.Contains(args, "https://example.com/dynamic") || !strings.Contains(args, "--headless") {
		t.Fatalf("browser renderer did not pass expected args: %s", args)
	}
}

func TestDefaultBrowserRendererUsesEnvironmentExecutable(t *testing.T) {
	dir := t.TempDir()
	browserPath := filepath.Join(dir, "fake-browser")
	if err := os.WriteFile(browserPath, []byte("#!/bin/sh\ncat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LAZYTOOL_BROWSER_RENDERER_PATH", browserPath)

	renderer := defaultBrowserRenderer()
	if renderer == nil {
		t.Fatal("expected default renderer from environment executable")
	}
	chrome, ok := renderer.(chromeHeadlessRenderer)
	if !ok {
		t.Fatalf("renderer type=%T", renderer)
	}
	if chrome.executable != browserPath {
		t.Fatalf("executable=%q", chrome.executable)
	}
}

func TestWebFetcherExtractsReadablePDFText(t *testing.T) {
	pdfBody := `%PDF-1.4
1 0 obj
<< /Title (Example Research PDF) >>
endobj
2 0 obj
<< /Length 400 >>
stream
BT
(This PDF explains autonomous network research systems with planning search retrieval fetching evidence ranking citations verification and synthesis for product and technical decisions.) Tj
(It also discusses source quality budgets conflict checking answer verification and visible process events for a deep research user experience.) Tj
ET
endstream
endobj
%%EOF`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte(pdfBody))
	}))
	defer server.Close()

	doc, err := webFetcher{}.Fetch(context.Background(), server.URL+"/paper.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Example Research PDF" {
		t.Fatalf("title=%q", doc.Title)
	}
	if doc.ContentType != "application/pdf" {
		t.Fatalf("content type=%q", doc.ContentType)
	}
	if !strings.Contains(doc.Content, "visible process events") || strings.Contains(doc.Content, "%PDF") {
		t.Fatalf("bad extracted content: %q", doc.Content)
	}
}

func TestArxivAtomProviderSearchParsesResults(t *testing.T) {
	var requestedQuery string
	var requestedLimit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedQuery = r.URL.Query().Get("search_query")
		requestedLimit = r.URL.Query().Get("max_results")
		w.Header().Set("Content-Type", "application/atom+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
	<entry>
		<id>https://arxiv.org/abs/2501.00001</id>
		<title>Deep Research Agent Architecture</title>
		<summary>
			This paper studies planning, retrieval, citation verification, and source synthesis for deep research agents.
		</summary>
		<link href="https://arxiv.org/abs/2501.00001" type="text/html" />
	</entry>
</feed>`))
	}))
	defer server.Close()

	results, err := arxivAtomProvider{endpoint: server.URL}.Search(context.Background(), "deep research agents site:arxiv.org arxiv", 3)
	if err != nil {
		t.Fatal(err)
	}
	if requestedQuery != "all:deep research agents" {
		t.Fatalf("query should be cleaned for arxiv API, got %q", requestedQuery)
	}
	if requestedLimit != "3" {
		t.Fatalf("max_results=%q", requestedLimit)
	}
	if len(results) != 1 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].Title != "Deep Research Agent Architecture" || results[0].URL != "https://arxiv.org/abs/2501.00001" {
		t.Fatalf("bad parsed arxiv result: %#v", results[0])
	}
	if !strings.Contains(results[0].Snippet, "citation verification") {
		t.Fatalf("summary should become snippet: %#v", results[0])
	}
}

func TestGitHubRepositoryProviderSearchParsesResults(t *testing.T) {
	var requestedQuery string
	var requestedLimit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestedQuery = r.URL.Query().Get("q")
		requestedLimit = r.URL.Query().Get("per_page")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"items":[{
				"full_name":"example/deep-research-agent",
				"html_url":"https://github.com/example/deep-research-agent",
				"description":"Autonomous research agent with search, retrieval, citations, and verification.",
				"language":"Go",
				"stargazers_count":321
			}]
		}`))
	}))
	defer server.Close()

	results, err := githubRepositoryProvider{endpoint: server.URL}.Search(context.Background(), "deep research agent github repo site:github.com", 4)
	if err != nil {
		t.Fatal(err)
	}
	if requestedQuery != "deep research agent in:name,description,readme" {
		t.Fatalf("query should be cleaned for github API, got %q", requestedQuery)
	}
	if requestedLimit != "4" {
		t.Fatalf("per_page=%q", requestedLimit)
	}
	if len(results) != 1 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].Title != "example/deep-research-agent" || results[0].URL != "https://github.com/example/deep-research-agent" {
		t.Fatalf("bad parsed github result: %#v", results[0])
	}
	if !strings.Contains(results[0].Snippet, "Language: Go") || !strings.Contains(results[0].Snippet, "Stars: 321") {
		t.Fatalf("repo metadata should be included in snippet: %#v", results[0])
	}
}

func TestParseBingHTMLResultsExtractsLinksAndSnippets(t *testing.T) {
	htmlBody := `<html><body><ol id="b_results">
		<li class="b_algo"><h2><a href="https://docs.example.com/research">Deep Research Docs</a></h2><div class="b_caption"><p>Search, retrieval, citations, and verification.</p></div></li>
		<li class="b_algo"><h2><a href="https://github.com/example/agent">Agent Repository</a></h2><div class="b_caption"><p>Open source implementation.</p></div></li>
	</ol></body></html>`

	results := parseBingHTMLResults(htmlBody, 1)

	if len(results) != 1 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].Title != "Deep Research Docs" || results[0].URL != "https://docs.example.com/research" {
		t.Fatalf("bad bing result: %#v", results[0])
	}
	if !strings.Contains(results[0].Snippet, "citations") {
		t.Fatalf("snippet should be parsed: %#v", results[0])
	}
}

func TestParseWikipediaAndStackExchangeResults(t *testing.T) {
	wiki, err := parseWikipediaResults([]byte(`{
		"query":{"search":[{"title":"Retrieval-augmented generation","snippet":"Combines <span>retrieval</span> with generation."}]}
	}`), "en", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(wiki) != 1 || wiki[0].URL != "https://en.wikipedia.org/wiki/Retrieval-augmented_generation" || !strings.Contains(wiki[0].Snippet, "retrieval") {
		t.Fatalf("bad wikipedia parse: %#v", wiki)
	}

	stack, err := parseStackExchangeResults([]byte(`{
		"items":[{
			"title":"How to build a RAG agent?",
			"link":"https://stackoverflow.com/questions/1/rag-agent",
			"tags":["rag","agents"],
			"score":12,
			"answer_count":3,
			"is_answered":true
		}]
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(stack) != 1 || stack[0].URL != "https://stackoverflow.com/questions/1/rag-agent" || !strings.Contains(stack[0].Snippet, "Answers: 3") {
		t.Fatalf("bad stackexchange parse: %#v", stack)
	}
}

func TestParseHackerNewsAndSemanticScholarResults(t *testing.T) {
	hn, err := parseHackerNewsAlgoliaResults([]byte(`{
		"hits":[{
			"title":"AI agents in production",
			"url":"https://example.com/ai-agents-production",
			"objectID":"123",
			"author":"pg",
			"points":42,
			"num_comments":9
		}]
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(hn) != 1 || hn[0].URL != "https://example.com/ai-agents-production" || !strings.Contains(hn[0].Snippet, "Comments: 9") {
		t.Fatalf("bad hackernews parse: %#v", hn)
	}

	papers, err := parseSemanticScholarResults([]byte(`{
		"data":[{
			"title":"Agent Workflow Deployment",
			"url":"https://www.semanticscholar.org/paper/abc",
			"abstract":"Evaluation and deployment of agent workflows.",
			"year":2026,
			"venue":"ICML",
			"citationCount":17,
			"authors":[{"name":"Ada"},{"name":"Grace"}]
		}]
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(papers) != 1 || papers[0].URL != "https://www.semanticscholar.org/paper/abc" || !strings.Contains(papers[0].Snippet, "Citations: 17") {
		t.Fatalf("bad semantic scholar parse: %#v", papers)
	}
}

func TestParseOpenAlexCrossrefAndPubMedResults(t *testing.T) {
	openAlex, err := parseOpenAlexResults([]byte(`{
		"results":[{
			"display_name":"Agent Deployment Patterns",
			"doi":"https://doi.org/10.1000/agent",
			"publication_year":2026,
			"cited_by_count":9,
			"primary_location":{"source":{"display_name":"Journal of Agents"}},
			"authorships":[{"author":{"display_name":"Ada Lovelace"}}],
			"abstract_inverted_index":{"Production":[0],"agent":[1],"deployment":[2]}
		}]
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(openAlex) != 1 || openAlex[0].URL != "https://doi.org/10.1000/agent" || !strings.Contains(openAlex[0].Snippet, "Production agent deployment") {
		t.Fatalf("bad openalex parse: %#v", openAlex)
	}

	crossref, err := parseCrossrefResults([]byte(`{
		"message":{"items":[{
			"title":["Agent Workflow Evaluation"],
			"URL":"https://doi.org/10.1000/workflow",
			"container-title":["Proceedings"],
			"is-referenced-by-count":4,
			"published-online":{"date-parts":[[2025,1,2]]},
			"author":[{"given":"Grace","family":"Hopper"}]
		}]}
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(crossref) != 1 || crossref[0].URL != "https://doi.org/10.1000/workflow" || !strings.Contains(crossref[0].Snippet, "Grace Hopper") {
		t.Fatalf("bad crossref parse: %#v", crossref)
	}

	pubmed, err := parseEuropePMCResults([]byte(`{
		"resultList":{"result":[{
			"title":"Clinical AI Agent Evaluation",
			"doi":"10.1000/clinical-agent",
			"journalTitle":"Medical AI",
			"pubYear":"2026",
			"authorString":"Curie M",
			"abstractText":"Evaluation of AI agent deployment.",
			"citedByCount":3
		}]}
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(pubmed) != 1 || pubmed[0].URL != "https://doi.org/10.1000/clinical-agent" || !strings.Contains(pubmed[0].Snippet, "Medical AI") {
		t.Fatalf("bad pubmed parse: %#v", pubmed)
	}
}

func TestParsePackageAndGitLabProviderResults(t *testing.T) {
	gitlab, err := parseGitLabProjectResults([]byte(`[{
		"name_with_namespace":"group / agent-runtime",
		"web_url":"https://gitlab.com/group/agent-runtime",
		"description":"Agent runtime implementation",
		"star_count":12,
		"last_activity_at":"2026-01-02T00:00:00Z"
	}]`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(gitlab) != 1 || gitlab[0].URL != "https://gitlab.com/group/agent-runtime" || !strings.Contains(gitlab[0].Snippet, "Stars: 12") {
		t.Fatalf("bad gitlab parse: %#v", gitlab)
	}

	npm, err := parseNPMPackageResults([]byte(`{
		"objects":[{
			"package":{
				"name":"agent-runtime",
				"description":"Agent runtime tools",
				"version":"1.2.3",
				"links":{"npm":"https://www.npmjs.com/package/agent-runtime","repository":"https://github.com/example/agent-runtime"}
			},
			"score":{"final":0.93}
		}]
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(npm) != 1 || npm[0].URL != "https://www.npmjs.com/package/agent-runtime" || !strings.Contains(npm[0].Snippet, "Version: 1.2.3") {
		t.Fatalf("bad npm parse: %#v", npm)
	}

	crates, err := parseCratesPackageResults([]byte(`{
		"crates":[{
			"id":"agent-runtime",
			"name":"agent-runtime",
			"description":"Agent runtime crate",
			"max_version":"0.4.0",
			"downloads":1000,
			"repository":"https://github.com/example/agent-runtime"
		}]
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(crates) != 1 || crates[0].URL != "https://crates.io/crates/agent-runtime" || !strings.Contains(crates[0].Snippet, "Downloads: 1000") {
		t.Fatalf("bad crates parse: %#v", crates)
	}

	maven, err := parseMavenCentralResults([]byte(`{
		"response":{"docs":[{
			"id":"com.example:agent-runtime",
			"g":"com.example",
			"a":"agent-runtime",
			"latestVersion":"2.0.0",
			"p":"jar",
			"timestamp":1767225600000
		}]}
	}`), 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(maven) != 1 || maven[0].URL != "https://central.sonatype.com/artifact/com.example/agent-runtime" || !strings.Contains(maven[0].Snippet, "Version: 2.0.0") {
		t.Fatalf("bad maven parse: %#v", maven)
	}
}

func TestConfiguredResearchProviderBuildsAvailableSourcesAndSkipsMissingKeys(t *testing.T) {
	provider := defaultResearchProviderFromWebSearchConfig(config.ResearchWebSearchConfig{
		Providers:        []string{" DDG ", "wikipedia", "stack-overflow", "hn", "semantic", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "searxng", "brave", "serpapi", "google"},
		SearxNGEndpoints: []string{" ", "https://searx.example/search", "https://searx.example/search"},
		BraveAPIKey:      " brave-key ",
		GoogleAPIKey:     " google-key ",
		GoogleCX:         " cx ",
		SerpAPIKey:       "",
		ProxyURL:         "http://127.0.0.1:7890",
	})

	providers := provider.providers
	names := make([]string, 0, len(providers))
	for _, item := range providers {
		names = append(names, item.name)
	}
	want := []string{"duckduckgo", "wikipedia_en", "wikipedia_zh", "stackoverflow", "hackernews", "semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "searxng", "brave", "google_cse"}
	if !equalStringSlicesForTest(names, want) {
		t.Fatalf("provider names=%#v want %#v", names, want)
	}
	if len(provider.searxng) != 1 {
		t.Fatalf("searxng endpoints should be normalized, got %#v", provider.searxng)
	}
	transport, ok := provider.duckDuckGo.client.Transport.(*http.Transport)
	if !ok || transport.Proxy == nil {
		t.Fatalf("configured provider should use proxy-capable transport: %#v", provider.duckDuckGo.client.Transport)
	}
	req := httptest.NewRequest(http.MethodGet, "https://example.com", nil)
	proxy, err := transport.Proxy(req)
	if err != nil {
		t.Fatal(err)
	}
	if proxy == nil || proxy.String() != "http://127.0.0.1:7890" {
		t.Fatalf("proxy=%v", proxy)
	}
}

func TestServerWebSearchProviderAddsOpenAIWebSearchForGPTModel(t *testing.T) {
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"relay": {
					APIKey:       "sk-test",
					BaseURL:      "https://relay.example.com/v1",
					DefaultModel: "gpt-5",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "relay", Model: "gpt-5"},
			Research: config.ResearchConfig{
				WebSearch: config.ResearchWebSearchConfig{Providers: []string{"bing", "duckduckgo"}},
			},
		},
		research: researchCaches{fetch: NewResearchTTLCache(time.Minute)},
	}

	provider := server.webSearchProvider()
	cached, ok := provider.(cachedResearchProvider)
	if !ok {
		t.Fatalf("provider=%T, want cachedResearchProvider", provider)
	}
	defaultProvider, ok := cached.inner.(defaultResearchProvider)
	if !ok {
		t.Fatalf("inner provider=%T, want defaultResearchProvider", cached.inner)
	}
	names := researchProviderNamesForTest(defaultProvider.searchProviders("agent 如何落地"))
	if !slices.Contains(names, "openai_web_search") {
		t.Fatalf("GPT model should add openai_web_search, got %#v", names)
	}
}

func TestServerWebSearchProviderKeepsDefaultProvidersWhenAddingOpenAIWebSearch(t *testing.T) {
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"relay": {
					APIKey:       "sk-test",
					BaseURL:      "https://relay.example.com/v1",
					DefaultModel: "gpt-5",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "relay", Model: "gpt-5"},
		},
		research: researchCaches{fetch: NewResearchTTLCache(time.Minute)},
	}

	provider := server.webSearchProvider()
	cached, ok := provider.(cachedResearchProvider)
	if !ok {
		t.Fatalf("provider=%T, want cachedResearchProvider", provider)
	}
	defaultProvider, ok := cached.inner.(defaultResearchProvider)
	if !ok {
		t.Fatalf("inner provider=%T, want defaultResearchProvider", cached.inner)
	}
	names := researchProviderNamesForTest(defaultProvider.providers)
	for _, want := range []string{"openai_web_search", "bing", "duckduckgo", "wikipedia_en", "wikipedia_zh"} {
		if !slices.Contains(names, want) {
			t.Fatalf("default provider list should keep %q when adding OpenAI web search, got %#v", want, names)
		}
	}
	if names[0] != "openai_web_search" {
		t.Fatalf("openai_web_search should be prepended, got %#v", names)
	}
}

func TestServerWebSearchProviderSkipsOpenAIWebSearchForNonGPTModel(t *testing.T) {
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
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Research: config.ResearchConfig{
				WebSearch: config.ResearchWebSearchConfig{Providers: []string{"bing", "duckduckgo"}},
			},
		},
		research: researchCaches{fetch: NewResearchTTLCache(time.Minute)},
	}

	provider := server.webSearchProvider()
	cached, ok := provider.(cachedResearchProvider)
	if !ok {
		t.Fatalf("provider=%T, want cachedResearchProvider", provider)
	}
	defaultProvider, ok := cached.inner.(defaultResearchProvider)
	if !ok {
		t.Fatalf("inner provider=%T, want defaultResearchProvider", cached.inner)
	}
	names := researchProviderNamesForTest(defaultProvider.searchProviders("agent 如何落地"))
	if slices.Contains(names, "openai_web_search") {
		t.Fatalf("non-GPT model should not add openai_web_search, got %#v", names)
	}
}

func TestServerWebSearchProviderAddsDeepSeekWebSearchForDeepSeekOpenAIConfig(t *testing.T) {
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {
					APIKey:       "sk-test",
					BaseURL:      "https://api.deepseek.com/v1",
					DefaultModel: "deepseek-chat",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
			Research: config.ResearchConfig{
				WebSearch: config.ResearchWebSearchConfig{Providers: []string{"bing", "duckduckgo"}},
			},
		},
		research: researchCaches{fetch: NewResearchTTLCache(time.Minute)},
	}

	provider := server.webSearchProvider()
	cached, ok := provider.(cachedResearchProvider)
	if !ok {
		t.Fatalf("provider=%T, want cachedResearchProvider", provider)
	}
	defaultProvider, ok := cached.inner.(defaultResearchProvider)
	if !ok {
		t.Fatalf("inner provider=%T, want defaultResearchProvider", cached.inner)
	}
	names := researchProviderNamesForTest(defaultProvider.searchProviders("agent 如何落地"))
	if !slices.Contains(names, "deepseek_web_search") {
		t.Fatalf("DeepSeek OpenAI config should add deepseek_web_search, got %#v", names)
	}
	if slices.Contains(names, "openai_web_search") {
		t.Fatalf("DeepSeek OpenAI config should not add openai_web_search, got %#v", names)
	}
	if defaultProvider.deepSeekWeb.baseURL != "https://api.deepseek.com/anthropic" {
		t.Fatalf("deepseek search baseURL=%q", defaultProvider.deepSeekWeb.baseURL)
	}
	if defaultProvider.deepSeekWeb.model != "deepseek-v4-pro" {
		t.Fatalf("deepseek search model=%q", defaultProvider.deepSeekWeb.model)
	}
	if timeout := defaultProvider.deepSeekWeb.httpClient().Timeout; timeout < 90*time.Second {
		t.Fatalf("deepseek search timeout=%s, want at least 90s", timeout)
	}
}

func TestServerWebSearchProviderSkipsOpenAIWebSearchWithoutKey(t *testing.T) {
	server := &Server{
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"openai": {
					BaseURL:      "https://api.openai.com/v1",
					DefaultModel: "gpt-5",
					Protocol:     "openai_chat_completions",
				},
			},
			Agent: config.AgentConfig{Provider: "openai", Model: "gpt-5"},
			Research: config.ResearchConfig{
				WebSearch: config.ResearchWebSearchConfig{Providers: []string{"bing", "duckduckgo"}},
			},
		},
		research: researchCaches{fetch: NewResearchTTLCache(time.Minute)},
	}

	provider := server.webSearchProvider()
	cached, ok := provider.(cachedResearchProvider)
	if !ok {
		t.Fatalf("provider=%T, want cachedResearchProvider", provider)
	}
	defaultProvider, ok := cached.inner.(defaultResearchProvider)
	if !ok {
		t.Fatalf("inner provider=%T, want defaultResearchProvider", cached.inner)
	}
	names := researchProviderNamesForTest(defaultProvider.searchProviders("agent 如何落地"))
	if slices.Contains(names, "openai_web_search") {
		t.Fatalf("missing API key should not add openai_web_search, got %#v", names)
	}
}

func TestResearchProvidersForQueryAvoidsNoisyVerticalSourcesForGeneralQueries(t *testing.T) {
	provider := defaultResearchProviderFromWebSearchConfig(config.ResearchWebSearchConfig{
		Providers: []string{"bing", "duckduckgo", "wikipedia", "stackexchange", "hackernews", "semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "arxiv"},
	})

	providers := provider.searchProviders("agent 如何落地")
	names := make([]string, 0, len(providers))
	for _, item := range providers {
		names = append(names, item.name)
	}
	for _, noisy := range []string{"semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "arxiv"} {
		if slices.Contains(names, noisy) {
			t.Fatalf("general agent query should not fan out to noisy vertical source %q: %#v", noisy, names)
		}
	}
	for _, want := range []string{"bing", "duckduckgo", "wikipedia_en", "wikipedia_zh", "stackoverflow", "hackernews"} {
		if !slices.Contains(names, want) {
			t.Fatalf("missing expected provider %q in %#v", want, names)
		}
	}
}

func TestResearchProvidersForQueryEnablesVerticalSourcesWhenAsked(t *testing.T) {
	provider := defaultResearchProviderFromWebSearchConfig(config.ResearchWebSearchConfig{
		Providers: []string{"bing", "semantic_scholar", "openalex", "crossref", "pubmed", "github", "gitlab", "npm", "crates", "maven", "arxiv"},
	})

	academic := provider.searchProviders("AI agent paper survey arxiv")
	academicNames := researchProviderNamesForTest(academic)
	for _, want := range []string{"semantic_scholar", "openalex", "crossref", "arxiv"} {
		if !slices.Contains(academicNames, want) {
			t.Fatalf("academic query missing %q in %#v", want, academicNames)
		}
	}

	medical := researchProviderNamesForTest(provider.searchProviders("clinical AI agent treatment PubMed"))
	if !slices.Contains(medical, "pubmed") {
		t.Fatalf("medical query should include pubmed: %#v", medical)
	}

	packages := researchProviderNamesForTest(provider.searchProviders("langchain npm package rust crate maven"))
	for _, want := range []string{"github", "gitlab", "npm", "crates", "maven"} {
		if !slices.Contains(packages, want) {
			t.Fatalf("package/code query missing %q in %#v", want, packages)
		}
	}
}

func researchProviderNamesForTest(providers []namedWebSearchProvider) []string {
	names := make([]string, 0, len(providers))
	for _, item := range providers {
		names = append(names, item.name)
	}
	return names
}

func TestCrossValidatedSearchResultsRanksDuplicateAndSharedDomains(t *testing.T) {
	results := crossValidatedSearchResults([]providerSearchResponse{
		{
			name: "bing",
			results: []webSearchResult{
				{Title: "Solo Result", URL: "https://solo.example/a"},
				{Title: "Docs Guide", URL: "https://docs.example.com/guide#intro"},
				{Title: "Docs Other", URL: "https://docs.example.com/other"},
			},
		},
		{
			name: "duckduckgo",
			results: []webSearchResult{
				{Title: "Docs Guide Duplicate", URL: "https://docs.example.com/guide"},
			},
		},
		{
			name: "wikipedia",
			results: []webSearchResult{
				{Title: "Docs Wiki", URL: "https://docs.example.com/wiki"},
			},
		},
	}, 3)

	if len(results) != 3 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].URL != "https://docs.example.com/guide#intro" {
		t.Fatalf("duplicate cross-provider URL should rank first: %#v", results)
	}
	if got, want := results[0].Providers, []string{"bing", "duckduckgo"}; !equalStringSlicesForTest(got, want) {
		t.Fatalf("providers=%#v want %#v", got, want)
	}
	if normalizedResearchResultDomain(results[1].URL) != "docs.example.com" {
		t.Fatalf("same-domain multi-provider results should outrank solo domains: %#v", results)
	}
}

func TestDefaultResearchProviderFallsBackMergesAndDedupesProviders(t *testing.T) {
	calls := make(chan string, 3)
	provider := defaultResearchProvider{
		providers: []namedWebSearchProvider{
			{
				name: "primary",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					calls <- "primary:" + strconv.Itoa(limit)
					return nil, errors.New("primary unavailable")
				}),
			},
			{
				name: "secondary",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					calls <- "secondary:" + strconv.Itoa(limit)
					return []webSearchResult{
						{Title: "Source A", URL: "https://example.com/a"},
						{Title: "Source A duplicate", URL: "https://example.com/a#section"},
					}, nil
				}),
			},
			{
				name: "tertiary",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					calls <- "tertiary:" + strconv.Itoa(limit)
					return []webSearchResult{
						{Title: "Source A duplicate again", URL: "https://example.com/a"},
						{Title: "Source B", URL: "https://example.com/b"},
						{Title: "Source C", URL: "https://example.com/c"},
					}, nil
				}),
			},
		},
	}

	results, err := provider.Search(context.Background(), "deep research providers", 3)
	if err != nil {
		t.Fatal(err)
	}
	gotCalls := map[string]bool{}
	for i := 0; i < 3; i++ {
		gotCalls[<-calls] = true
	}
	for _, want := range []string{"primary:5", "secondary:5", "tertiary:5"} {
		if !gotCalls[want] {
			t.Fatalf("missing provider call %q in %#v", want, gotCalls)
		}
	}
	if len(results) != 3 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].URL != "https://example.com/a" || results[1].URL != "https://example.com/b" || results[2].URL != "https://example.com/c" {
		t.Fatalf("results should be merged, deduped, and cross-validated: %#v", results)
	}
	if got, want := results[0].Providers, []string{"secondary", "tertiary"}; !equalStringSlicesForTest(got, want) {
		t.Fatalf("cross-validated provider list=%#v want %#v", got, want)
	}
}

func TestDefaultResearchProviderReportsLastProviderFailureWhenAllFail(t *testing.T) {
	provider := defaultResearchProvider{
		providers: []namedWebSearchProvider{
			{
				name: "first",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					return nil, errors.New("first failed")
				}),
			},
			{
				name: "second",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					return nil, errors.New("second failed")
				}),
			},
		},
	}

	_, err := provider.Search(context.Background(), "deep research providers", 3)
	if err == nil || !strings.Contains(err.Error(), "second: second failed") {
		t.Fatalf("expected last provider failure diagnostic, got %v", err)
	}
}

func TestOpenAIWebSearchProviderPostsResponsesRequestAndParsesSources(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/responses" {
			t.Fatalf("path=%q want /v1/responses", r.URL.Path)
		}
		if got, want := r.Header.Get("Authorization"), "Bearer sk-test"; got != want {
			t.Fatalf("authorization=%q want %q", got, want)
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"output": [
				{
					"type": "web_search_call",
					"action": {
						"type": "search",
						"sources": [
							{"type": "url", "url": "https://docs.example.com/guide", "title": "Docs Guide"}
						]
					}
				},
				{
					"type": "message",
					"content": [
						{
							"type": "output_text",
							"text": "The docs describe the integration pattern.",
							"annotations": [
								{
									"type": "url_citation",
									"url": "https://blog.example.com/case-study",
									"title": "Case Study",
									"start_index": 0,
									"end_index": 8
								}
							]
						}
					]
				}
			],
			"output_text": "The docs describe the integration pattern."
		}`))
	}))
	defer server.Close()

	provider := openAIWebSearchProvider{
		client:          server.Client(),
		baseURL:         server.URL + "/v1",
		apiKey:          "sk-test",
		model:           "gpt-5",
		capabilityCache: newOpenAIWebSearchCapabilityCache(time.Hour, time.Minute),
	}
	results, err := provider.Search(context.Background(), "agent search route", 5)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := requestBody["model"], "gpt-5"; got != want {
		t.Fatalf("model=%#v want %q", got, want)
	}
	if include, ok := requestBody["include"].([]any); !ok || len(include) != 1 || include[0] != "web_search_call.action.sources" {
		t.Fatalf("include=%#v", requestBody["include"])
	}
	tools, ok := requestBody["tools"].([]any)
	if !ok || len(tools) != 1 {
		t.Fatalf("tools=%#v", requestBody["tools"])
	}
	tool, ok := tools[0].(map[string]any)
	if !ok || tool["type"] != "web_search" {
		t.Fatalf("tool=%#v", tools[0])
	}
	if len(results) != 2 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].URL != "https://docs.example.com/guide" || results[0].Title != "Docs Guide" {
		t.Fatalf("bad source result: %#v", results[0])
	}
	if results[1].URL != "https://blog.example.com/case-study" || results[1].Title != "Case Study" {
		t.Fatalf("bad citation result: %#v", results[1])
	}
}

func TestOpenAIWebSearchProviderUnavailableDoesNotBlockFallback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"message":"not found"}}`))
	}))
	defer server.Close()

	provider := defaultResearchProvider{
		providers: []namedWebSearchProvider{
			{
				name: "openai_web_search",
				provider: openAIWebSearchProvider{
					client:          server.Client(),
					baseURL:         server.URL + "/v1",
					apiKey:          "sk-test",
					model:           "gpt-5",
					capabilityCache: newOpenAIWebSearchCapabilityCache(time.Hour, time.Minute),
				},
			},
			{
				name: "fallback",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					return []webSearchResult{{Title: "Fallback Source", URL: "https://fallback.example.com/source"}}, nil
				}),
			},
		},
	}

	results, err := provider.Search(context.Background(), "agent search route", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].URL != "https://fallback.example.com/source" {
		t.Fatalf("fallback result not returned: %#v", results)
	}
	if got, want := results[0].Providers, []string{"fallback"}; !equalStringSlicesForTest(got, want) {
		t.Fatalf("providers=%#v want %#v", got, want)
	}
}

func TestOpenAIWebSearchProviderUnsupportedToolCachesUnavailableAndFallsBack(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"unsupported tool: web_search"}}`))
	}))
	defer server.Close()

	capabilities := newOpenAIWebSearchCapabilityCache(time.Hour, time.Minute)
	provider := defaultResearchProvider{
		providers: []namedWebSearchProvider{
			{
				name: "openai_web_search",
				provider: openAIWebSearchProvider{
					client:          server.Client(),
					baseURL:         server.URL + "/v1",
					apiKey:          "sk-test",
					model:           "gpt-5",
					capabilityCache: capabilities,
				},
			},
			{
				name: "fallback",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					return []webSearchResult{{Title: "Fallback Source", URL: "https://fallback.example.com/source"}}, nil
				}),
			},
		},
	}

	for i := 0; i < 2; i++ {
		results, err := provider.Search(context.Background(), "agent search route", 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].URL != "https://fallback.example.com/source" {
			t.Fatalf("fallback result not returned on call %d: %#v", i+1, results)
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("unsupported openai web search should be cached after first failure, got %d HTTP calls", got)
	}
}

func TestOpenAIWebSearchProviderDuplicateURLMergesWithFallbackProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"output": [
				{
					"type": "web_search_call",
					"action": {
						"type": "search",
						"sources": [
							{"type": "url", "url": "https://shared.example.com/source", "title": "OpenAI Source"}
						]
					}
				}
			],
			"output_text": "Shared source context."
		}`))
	}))
	defer server.Close()

	provider := defaultResearchProvider{
		providers: []namedWebSearchProvider{
			{
				name: "openai_web_search",
				provider: openAIWebSearchProvider{
					client:          server.Client(),
					baseURL:         server.URL + "/v1",
					apiKey:          "sk-test",
					model:           "gpt-5",
					capabilityCache: newOpenAIWebSearchCapabilityCache(time.Hour, time.Minute),
				},
			},
			{
				name: "fallback",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					return []webSearchResult{{Title: "Fallback Source", URL: "https://shared.example.com/source#section"}}, nil
				}),
			},
		},
	}

	results, err := provider.Search(context.Background(), "agent search route", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || normalizeURLForDedup(results[0].URL) != "https://shared.example.com/source" {
		t.Fatalf("duplicate URL should merge to one result: %#v", results)
	}
	if got, want := results[0].Providers, []string{"fallback", "openai_web_search"}; !equalStringSlicesForTest(got, want) {
		t.Fatalf("providers=%#v want %#v", got, want)
	}
}

func TestDeepSeekWebSearchProviderPostsAnthropicRequestAndParsesResults(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/anthropic/v1/messages" {
			t.Fatalf("path=%q want /anthropic/v1/messages", r.URL.Path)
		}
		if got, want := r.Header.Get("x-api-key"), "sk-test"; got != want {
			t.Fatalf("x-api-key=%q want %q", got, want)
		}
		if got := r.Header.Get("anthropic-version"); got == "" {
			t.Fatalf("missing anthropic-version header")
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"type": "message",
			"role": "assistant",
			"model": "deepseek-v4-pro",
			"content": [
				{
					"type": "server_tool_use",
					"id": "call_1",
					"name": "web_search",
					"input": {"query": "agent search route"}
				},
				{
					"type": "web_search_tool_result",
					"tool_use_id": "call_1",
					"content": [
						{"type": "web_search_result", "title": "DeepSeek Docs", "url": "https://api-docs.deepseek.com/guides/anthropic_api", "encrypted_content": "opaque"},
						{"type": "web_search_result", "title": "Claude Code Integration", "url": "https://api-docs.deepseek.com/quick_start/agent_integrations/claude_code", "encrypted_content": "opaque"}
					]
				},
				{
					"type": "text",
					"text": "DeepSeek search returned official docs."
				}
			],
			"usage": {"server_tool_use": {"web_search_requests": 1}}
		}`))
	}))
	defer server.Close()

	provider := deepSeekWebSearchProvider{
		client:          server.Client(),
		baseURL:         server.URL + "/anthropic",
		apiKey:          "sk-test",
		model:           "deepseek-v4-pro",
		capabilityCache: newOpenAIWebSearchCapabilityCache(time.Hour, time.Minute),
	}
	results, err := provider.Search(context.Background(), "agent search route", 5)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := requestBody["model"], "deepseek-v4-pro"; got != want {
		t.Fatalf("model=%#v want %q", got, want)
	}
	tools, ok := requestBody["tools"].([]any)
	if !ok || len(tools) != 1 {
		t.Fatalf("tools=%#v", requestBody["tools"])
	}
	tool, ok := tools[0].(map[string]any)
	if !ok || tool["type"] != "web_search_20250305" || tool["name"] != "web_search" {
		t.Fatalf("tool=%#v", tools[0])
	}
	if choice, ok := requestBody["tool_choice"].(map[string]any); !ok || choice["type"] != "tool" || choice["name"] != "web_search" {
		t.Fatalf("tool_choice=%#v", requestBody["tool_choice"])
	}
	if len(results) != 2 {
		t.Fatalf("results=%#v", results)
	}
	if results[0].URL != "https://api-docs.deepseek.com/guides/anthropic_api" || results[0].Title != "DeepSeek Docs" {
		t.Fatalf("bad first result: %#v", results[0])
	}
	if got, want := results[0].Providers, []string{"deepseek_web_search"}; !equalStringSlicesForTest(got, want) {
		t.Fatalf("providers=%#v want %#v", got, want)
	}
}

func TestDeepSeekWebSearchProviderDefaultTimeoutAllowsHostedSearch(t *testing.T) {
	provider := deepSeekWebSearchProvider{}

	if timeout := provider.httpClient().Timeout; timeout < 90*time.Second {
		t.Fatalf("DeepSeek hosted web search timeout=%s, want at least 90s", timeout)
	}
}

func TestDeepSeekWebSearchProviderUnsupportedCachesUnavailableAndFallsBack(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"unsupported tool: web_search_20250305"}}`))
	}))
	defer server.Close()

	capabilities := newOpenAIWebSearchCapabilityCache(time.Hour, time.Minute)
	provider := defaultResearchProvider{
		providers: []namedWebSearchProvider{
			{
				name: "deepseek_web_search",
				provider: deepSeekWebSearchProvider{
					client:          server.Client(),
					baseURL:         server.URL + "/anthropic",
					apiKey:          "sk-test",
					model:           "deepseek-v4-pro",
					capabilityCache: capabilities,
				},
			},
			{
				name: "fallback",
				provider: fakeResearchProviderFunc(func(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
					return []webSearchResult{{Title: "Fallback Source", URL: "https://fallback.example.com/source"}}, nil
				}),
			},
		},
	}

	for i := 0; i < 2; i++ {
		results, err := provider.Search(context.Background(), "agent search route", 5)
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].URL != "https://fallback.example.com/source" {
			t.Fatalf("fallback result not returned on call %d: %#v", i+1, results)
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("unsupported DeepSeek web search should be cached after first failure, got %d HTTP calls", got)
	}
}

type fakeResearchProvider struct{}

func (fakeResearchProvider) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	return []webSearchResult{
		{Title: "Research Docs", URL: "https://docs.example.com/research"},
		{Title: "Thin Post", URL: "https://thin.example.com/post"},
	}, nil
}

type fakeResearchProviderFunc func(context.Context, string, int) ([]webSearchResult, error)

func (f fakeResearchProviderFunc) Search(ctx context.Context, query string, limit int) ([]webSearchResult, error) {
	return f(ctx, query, limit)
}

func equalStringSlicesForTest(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

type fakeResearchFetcher struct {
	docs map[string]fetchedDocument
	errs map[string]error
}

func (f fakeResearchFetcher) Fetch(ctx context.Context, rawURL string) (fetchedDocument, error) {
	if err := f.errs[rawURL]; err != nil {
		return fetchedDocument{}, err
	}
	doc, ok := f.docs[rawURL]
	if !ok {
		return fetchedDocument{}, errors.New("missing fake document")
	}
	return doc, nil
}

type fakeResearchFetcherFunc func(context.Context, string) (fetchedDocument, error)

func (f fakeResearchFetcherFunc) Fetch(ctx context.Context, rawURL string) (fetchedDocument, error) {
	return f(ctx, rawURL)
}

type fakeBrowserRenderer struct {
	page         renderedPage
	err          error
	called       *atomic.Bool
	requestedURL *string
}

func (f fakeBrowserRenderer) Render(ctx context.Context, rawURL string) (renderedPage, error) {
	if f.called != nil {
		f.called.Store(true)
	}
	if f.requestedURL != nil {
		*f.requestedURL = rawURL
	}
	if f.err != nil {
		return renderedPage{}, f.err
	}
	return f.page, nil
}

func hasResearchEvent(events []researchrun.Event, eventType string) bool {
	for _, event := range events {
		if event.Type == eventType {
			return true
		}
	}
	return false
}

func hasResearchEventPayload(events []researchrun.Event, eventType, key string, value any) bool {
	for _, event := range events {
		if event.Type == eventType && event.Payload[key] == value {
			return true
		}
	}
	return false
}

func hasResearchPlanQuery(queries []ResearchPlanQuery, textPart, sourceHint string) bool {
	for _, query := range queries {
		if strings.Contains(query.Text, textPart) && query.SourceHint == sourceHint {
			return true
		}
	}
	return false
}

func eventTypes(events []researchrun.Event) []string {
	types := make([]string, 0, len(events))
	for _, event := range events {
		types = append(types, event.Type)
	}
	return types
}

func requireResearchEventsInOrder(t *testing.T, events []researchrun.Event, expected ...string) {
	t.Helper()
	next := 0
	for _, event := range events {
		if next < len(expected) && event.Type == expected[next] {
			next++
		}
	}
	if next != len(expected) {
		t.Fatalf("missing ordered event %q at position %d; got %#v", expected[next], next, eventTypes(events))
	}
}

func stringSliceContains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func TestBridgeChineseResearchQueryToEnglish(t *testing.T) {
	got := bridgeChineseResearchQueryToEnglish("智能体如何落地架构方案")
	if got == "" {
		t.Fatalf("expected an english bridge query for a Chinese query, got empty")
	}
	lower := strings.ToLower(got)
	for _, want := range []string{"ai agent", "implementation"} {
		if !strings.Contains(lower, want) {
			t.Fatalf("bridge query %q should contain %q", got, want)
		}
	}
	// 纯英文查询不需要桥接。
	if bridged := bridgeChineseResearchQueryToEnglish("how to deploy an AI agent"); bridged != "" {
		t.Fatalf("pure english query should not be bridged, got %q", bridged)
	}
}

func TestResearchWeakClaimQueries(t *testing.T) {
	report := ResearchVerificationReport{
		UnsupportedClaimTexts: []string{"浏览器渲染能够处理所有动态页面 [1]", "短"},
		WeakClaimTexts:        []string{"联网搜索的重试策略需要进一步验证", "浏览器渲染能够处理所有动态页面"},
	}
	queries := researchWeakClaimQueries(report)
	if len(queries) == 0 {
		t.Fatalf("expected follow-up queries from weak/unsupported claims")
	}
	if len(queries) > 3 {
		t.Fatalf("follow-up queries should be capped at 3, got %d", len(queries))
	}
	for _, q := range queries {
		if strings.Contains(q, "[1]") {
			t.Fatalf("citation markers should be stripped from follow-up query %q", q)
		}
		if len([]rune(q)) < 6 {
			t.Fatalf("too-short claim should be skipped, got %q", q)
		}
	}
	// 去重：相同文本（去引用后）只保留一条。
	seen := map[string]bool{}
	for _, q := range queries {
		if seen[q] {
			t.Fatalf("duplicate follow-up query: %q", q)
		}
		seen[q] = true
	}
}
