package api

import (
	"context"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestQuerySearchPlannedDoesNotDeriveBodyContentFromDeepSearch(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	source := search.Source{ID: "docs", Type: search.SourceFolder, Title: "Docs", Path: "/tmp/docs", Enabled: true}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := search.Document{
		ID:          "doc-body-only",
		SourceID:    source.ID,
		URI:         "file:///tmp/docs/notes.md",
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
	if err := searchStore.ReplaceDocument(document, []search.Chunk{
		{ID: "chunk-path", DocumentID: document.ID, Ordinal: 0, Heading: "file", Text: "file\nnotes.md"},
		{ID: "chunk-body", DocumentID: document.ID, Ordinal: 1, Heading: "body", Text: "uniquedeepcontenttoken lives in file content"},
	}); err != nil {
		t.Fatal(err)
	}
	server := &Server{
		searchStore: searchStore,
		cfg:         &config.Config{Search: config.SearchConfig{DeepSearchEnabled: true}},
	}

	planned, err := server.querySearchPlanned(context.Background(), searchStore, search.QueryRequest{
		Query:       "uniquedeepcontenttoken",
		Limit:       5,
		BodyContent: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(planned.Hits) != 0 {
		t.Fatalf("planned path stage should not search body content: %#v", planned.Hits)
	}

	public, err := server.querySearch(context.Background(), searchStore, search.QueryRequest{
		Query:       "uniquedeepcontenttoken",
		Limit:       5,
		BodyContent: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(public.Hits) == 0 {
		t.Fatalf("public querySearch should preserve existing deep-search body derivation")
	}
}

func TestPlanAgentSearchBuildsPathFirstPlan(t *testing.T) {
	plan := planAgentSearch(agentSearchPlanInput{
		Query:             " 搜索模块 ",
		SourceID:          "docs",
		PathPrefix:        "internal/search",
		DocumentID:        "doc-search",
		Limit:             3,
		DeepSearchEnabled: false,
	})

	if plan.Query != "搜索模块" {
		t.Fatalf("query not trimmed: %#v", plan)
	}
	if len(plan.Stages) != 1 {
		t.Fatalf("deep-search off should only create path stage: %#v", plan.Stages)
	}
	stage := plan.Stages[0]
	if stage.Kind != agentSearchPlanStagePathLocal {
		t.Fatalf("first stage = %s, want path", stage.Kind)
	}
	if stage.Request.Query != "搜索模块" || stage.Request.SourceID != "docs" ||
		stage.Request.PathPrefix != "internal/search" || stage.Request.DocumentID != "doc-search" {
		t.Fatalf("constraints not propagated: %#v", stage.Request)
	}
	if stage.Request.BodyContent {
		t.Fatalf("path stage must not search body content: %#v", stage.Request)
	}
	if stage.Request.Limit != 3 {
		t.Fatalf("limit = %d, want 3", stage.Request.Limit)
	}
	if !plan.AllowAgenticFallback {
		t.Fatal("agentic fallback should be allowed")
	}
}

func TestPlanAgentSearchAddsBodyStageOnlyWhenDeepSearchEnabled(t *testing.T) {
	plan := planAgentSearch(agentSearchPlanInput{
		Query:             "搜索模块",
		SourceID:          "docs",
		PathPrefix:        "internal/search",
		DocumentID:        "doc-search",
		Limit:             8,
		DeepSearchEnabled: true,
	})

	if len(plan.Stages) != 2 {
		t.Fatalf("deep-search on should create path and body stages: %#v", plan.Stages)
	}
	if plan.Stages[0].Kind != agentSearchPlanStagePathLocal || plan.Stages[0].Request.BodyContent {
		t.Fatalf("bad path stage: %#v", plan.Stages[0])
	}
	if plan.Stages[1].Kind != agentSearchPlanStageBodyLocal || !plan.Stages[1].Request.BodyContent {
		t.Fatalf("bad body stage: %#v", plan.Stages[1])
	}
	if plan.Stages[1].Request.Query != "搜索模块" || plan.Stages[1].Request.SourceID != "docs" ||
		plan.Stages[1].Request.PathPrefix != "internal/search" || plan.Stages[1].Request.DocumentID != "doc-search" {
		t.Fatalf("body stage constraints not propagated: %#v", plan.Stages[1].Request)
	}
	if plan.Stages[1].Request.Limit != 8 {
		t.Fatalf("body stage limit = %d, want 8", plan.Stages[1].Request.Limit)
	}
}
