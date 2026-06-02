package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestAgentChatRoutesResearchLikePromptToResearchRun(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore, researchRuns: NewResearchRunStore()}
	server.researchRunner = func(ctx context.Context, runID string, req ResearchRunCreateRequest) {}

	body, _ := json.Marshal(AgentChatRequest{
		SessionID: "session-1",
		Message:   "联网调研 deep research agent 架构资料",
	})
	rec := httptest.NewRecorder()
	server.AgentChat(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response AgentChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline != string(AgentIntentResearch) {
		t.Fatalf("pipeline=%q response=%#v", response.Pipeline, response)
	}
	if response.ResearchRunID == "" {
		t.Fatalf("expected research_run_id in response: %#v", response)
	}
	if run, ok := server.researchRuns.Get(response.ResearchRunID); !ok || run.Query == "" {
		t.Fatalf("research run not created: ok=%v run=%#v", ok, run)
	}
}

func TestAgentChatKeepsLocalModuleSearchOutOfResearch(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore, researchRuns: NewResearchRunStore()}

	body, _ := json.Marshal(AgentChatRequest{Message: "帮我找一下 LazyTool 的搜索模块在哪里"})
	rec := httptest.NewRecorder()
	server.AgentChat(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response AgentChatResponse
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

	body, _ := json.Marshal(AgentChatRequest{Message: "搜索最近讨论里的索引方案"})
	rec := httptest.NewRecorder()
	server.AgentChat(rec, httptest.NewRequest(http.MethodPost, "/api/agent/chat", bytes.NewReader(body)))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response AgentChatResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Pipeline == string(AgentIntentResearch) || response.ResearchRunID != "" {
		t.Fatalf("recent local discussion search should not route to research: %#v", response)
	}
}

func TestResearchRunStoreEventsAreAppendOnlyAndOrdered(t *testing.T) {
	store := NewResearchRunStore()
	run := store.Create(ResearchRunCreateRequest{SessionID: "s1", Query: "test"})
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
