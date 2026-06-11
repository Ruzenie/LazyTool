package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestAgentSearchStreamEmitsStartedAndDone(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	body := bytes.NewBufferString(`{"message":"帮我找一下搜索模块"}`)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/search-stream", body))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	var types []string
	var sawDone bool
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid ndjson line %q: %v", line, err)
		}
		kind, _ := event["type"].(string)
		types = append(types, kind)
		if kind == "done" {
			sawDone = true
			if _, ok := event["response"]; !ok {
				t.Fatal("done event must carry a response")
			}
		}
	}
	if len(types) == 0 || types[0] != "started" {
		t.Fatalf("first event must be 'started', got %v", types)
	}
	if !sawDone {
		t.Fatalf("stream must end with a 'done' event, got %v", types)
	}
}

// streamDoneResponse drives the unified stream endpoint and returns the
// response carried by the terminal "done" event.
func streamDoneResponse(t *testing.T, server *Server, body string) agentapi.ChatResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/search-stream", bytes.NewBufferString(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var done struct {
		Response agentapi.ChatResponse `json:"response"`
	}
	var sawDone bool
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(line, &probe); err != nil {
			t.Fatalf("invalid ndjson line %q: %v", line, err)
		}
		var kind string
		_ = json.Unmarshal(probe["type"], &kind)
		if kind == "done" {
			sawDone = true
			if err := json.Unmarshal(line, &done); err != nil {
				t.Fatalf("decode done event: %v", err)
			}
		}
	}
	if !sawDone {
		t.Fatal("stream produced no done event")
	}
	return done.Response
}

func newRoutingTestServer(t *testing.T, routerJSON string) *Server {
	t.Helper()
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { searchStore.Close() })
	return &Server{
		searchStore:  searchStore,
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
		},
		llmClient: &discussionMockLLM{responses: []string{routerJSON}},
		cfg: &config.Config{
			Providers: map[string]config.Provider{
				"deepseek": {APIKey: "sk-test", BaseURL: "https://api.deepseek.com", DefaultModel: "deepseek-chat", Protocol: "openai_chat_completions"},
			},
			Agent: config.AgentConfig{Provider: "deepseek", Model: "deepseek-chat"},
		},
	}
}

func TestAgentSearchStreamRoutesResearchIntent(t *testing.T) {
	server := newRoutingTestServer(t, `{"intent":"research","query":"业界主流向量数据库"}`)
	response := streamDoneResponse(t, server, `{"message":"调研下业界主流的向量数据库"}`)
	if response.Pipeline != string(AgentIntentResearch) || response.ResearchRunID == "" {
		t.Fatalf("expected research route, got %#v", response)
	}
}

func TestAgentSearchStreamNetworkSearchCorrectionUsesPreviousTopic(t *testing.T) {
	server := &Server{
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
		},
	}
	response := streamDoneResponse(t, server, `{
		"message":"我是让你去联网搜索",
		"history":[
			{"role":"user","content":"agent 如何落地"},
			{"role":"assistant","content":"Agent 落地可以从工具、记忆和编排几个方面看。"}
		]
	}`)
	if response.Pipeline != string(AgentIntentResearch) || response.ResearchRunID == "" {
		t.Fatalf("expected research correction route, got %#v", response)
	}
	run, ok := server.researchRuns.Get(response.ResearchRunID)
	if !ok {
		t.Fatal("research run not created")
	}
	if run.Query != "agent 如何落地" {
		t.Fatalf("research correction should reuse previous topic, got %q", run.Query)
	}
}

func TestAgentSearchStreamRoutesQAIntent(t *testing.T) {
	server := newRoutingTestServer(t, `{"intent":"qa","query":"什么是 RAG"}`)
	response := streamDoneResponse(t, server, `{"message":"什么是 RAG"}`)
	if response.Pipeline != string(AgentIntentQA) {
		t.Fatalf("expected qa route, got pipeline=%q", response.Pipeline)
	}
	if response.SearchPerformed {
		t.Fatalf("qa intent must not perform search: %#v", response)
	}
}

func TestAgentSearchStreamSearchIntentEmitsSteps(t *testing.T) {
	server := newRoutingTestServer(t, `{"intent":"search","query":"搜索引擎任务历史"}`)
	source := search.Source{
		ID:      search.NewSourceID(search.SourceApp, "LazyTool 内部数据", ""),
		Type:    search.SourceApp,
		Title:   "LazyTool 内部数据",
		Enabled: true,
		Status:  search.SourceStatusIdle,
	}
	if err := server.searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if err := server.searchStore.ReplaceDocument(context.Background(), search.Document{
		ID:          "doc-search",
		SourceID:    source.ID,
		URI:         "lazytool://knowledge/search-engine",
		Title:       "搜索引擎",
		ContentHash: "h",
		Metadata:    `{"type":"knowledge"}`,
	}, []search.Chunk{{
		ID:         "doc-search-chunk",
		DocumentID: "doc-search",
		Heading:    "搜索引擎",
		Text:       "搜索引擎任务历史 使用 FTS5 索引",
	}}); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/search-stream", bytes.NewBufferString(`{"message":"搜索引擎任务历史"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var sawStep, sawDone bool
	var sawPlannerStep bool
	var pipeline string
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var event map[string]json.RawMessage
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid ndjson %q: %v", line, err)
		}
		var kind string
		_ = json.Unmarshal(event["type"], &kind)
		switch kind {
		case "step":
			sawStep = true
			var wrapped struct {
				Step agentapi.SearchStep `json:"step"`
			}
			if err := json.Unmarshal(line, &wrapped); err != nil {
				t.Fatalf("decode step: %v", err)
			}
			if wrapped.Step.Summary == "正在搜索浅层本地索引" {
				sawPlannerStep = true
			}
		case "done":
			sawDone = true
			var done struct {
				Response agentapi.ChatResponse `json:"response"`
			}
			if err := json.Unmarshal(line, &done); err != nil {
				t.Fatalf("decode done: %v", err)
			}
			pipeline = done.Response.Pipeline
		}
	}
	if !sawStep {
		t.Fatal("search intent must stream at least one step event")
	}
	if !sawPlannerStep {
		t.Fatal("search stream should include planner shallow local stage progress")
	}
	if !sawDone || pipeline != string(AgentIntentSearch) {
		t.Fatalf("expected search done event, sawDone=%v pipeline=%q", sawDone, pipeline)
	}
}
