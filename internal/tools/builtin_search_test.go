package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type fakeLocalSearch struct {
	got LocalSearchRequest
	out LocalSearchResult
}

func (f *fakeLocalSearch) SearchLocal(_ context.Context, req LocalSearchRequest) (LocalSearchResult, error) {
	f.got = req
	return f.out, nil
}

type fakeWebResearch struct {
	got WebResearchRequest
	out WebResearchResult
}

func (f *fakeWebResearch) ResearchWeb(_ context.Context, req WebResearchRequest) (WebResearchResult, error) {
	f.got = req
	return f.out, nil
}

// TestSearchBuiltinsRegister locks that both search tools register with default
// executors and surface in the catalog.
func TestSearchBuiltinsRegister(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterDefaults(reg, DefaultExecutors{}); err != nil {
		t.Fatalf("register defaults: %v", err)
	}
	for _, name := range []string{"search.local", "search.web", "assets.plan_operation"} {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("tool %s not registered", name)
		}
	}
}

// TestSearchLocalExecutorCallsProvider verifies the local search tool forwards
// query/scope/limit to the injected provider and returns its result as JSON.
func TestSearchLocalExecutorCallsProvider(t *testing.T) {
	fake := &fakeLocalSearch{out: LocalSearchResult{
		Query: "任务历史",
		Hits:  []SearchHit{{Title: "上周任务", Snippet: "结果摘要", Source: "task"}},
	}}
	def := searchLocalDefinition(fake)
	preview := automation.Preview{Input: map[string]any{"query": "任务历史", "scope": "local", "limit": float64(5)}}
	receipt, err := def.Executor.Execute(context.Background(), Context{}, preview)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if fake.got.Query != "任务历史" || fake.got.Scope != SearchScopeLocal || fake.got.Limit != 5 {
		t.Fatalf("provider got %#v", fake.got)
	}
	var decoded LocalSearchResult
	if err := json.Unmarshal([]byte(receipt.Summary), &decoded); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if len(decoded.Hits) != 1 || decoded.Hits[0].Title != "上周任务" {
		t.Fatalf("unexpected hits %#v", decoded.Hits)
	}
}

// TestSearchWebExecutorCallsProvider verifies the web tool forwards the query
// (with network allowed) and returns the answer + sources.
func TestSearchWebExecutorCallsProvider(t *testing.T) {
	fake := &fakeWebResearch{out: WebResearchResult{
		Query: "向量数据库", Answer: "综合回答", UsedNetwork: true,
		Sources: []SearchHit{{Title: "来源1", URL: "https://example.com"}},
	}}
	def := searchWebDefinition(fake)
	preview := automation.Preview{Input: map[string]any{"query": "向量数据库", "max_results": float64(3)}}
	receipt, err := def.Executor.Execute(context.Background(), Context{}, preview)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if fake.got.Query != "向量数据库" || !fake.got.AllowNetwork || fake.got.MaxResults != 3 {
		t.Fatalf("provider got %#v", fake.got)
	}
	var decoded WebResearchResult
	if err := json.Unmarshal([]byte(receipt.Summary), &decoded); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if decoded.Answer != "综合回答" || !decoded.UsedNetwork || len(decoded.Sources) != 1 {
		t.Fatalf("unexpected result %#v", decoded)
	}
}

// TestSearchToolsDegradeWithoutProvider verifies tools still register but error
// cleanly at execute time when no capability is injected.
func TestSearchToolsDegradeWithoutProvider(t *testing.T) {
	for _, def := range []ToolDefinition{searchLocalDefinition(nil), searchWebDefinition(nil)} {
		preview := automation.Preview{Input: map[string]any{"query": "x"}}
		if _, err := def.Executor.Execute(context.Background(), Context{}, preview); err == nil {
			t.Fatalf("%s should error without a provider", def.Name)
		}
	}
}
