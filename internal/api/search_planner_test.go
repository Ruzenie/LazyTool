package api

import (
	"context"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"strings"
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
	if err := searchStore.ReplaceDocument(context.Background(), document, []search.Chunk{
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

func TestExecuteAgentSearchPlanStopsOnChoices(t *testing.T) {
	calls := []search.QueryRequest{}
	plan := planAgentSearch(agentSearchPlanInput{Query: "实验一", Limit: 5, DeepSearchEnabled: true})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			calls = append(calls, req)
			return search.QueryResponse{
				NeedsSelection: true,
				Choices: []search.SearchChoice{{
					ID:           "choice-a",
					Kind:         "file",
					SourceID:     "docs",
					SourceTitle:  "Docs",
					DocumentID:   "doc-a",
					Title:        "实验一.md",
					RelativePath: "课程A/实验一.md",
					Snippet:      "实验一",
				}},
			}, nil
		},
	}

	execution := executor.Execute(context.Background(), plan, nil)

	if execution.Response == nil || !execution.Response.NeedsSelection {
		t.Fatalf("expected choice response, got %#v", execution)
	}
	if len(execution.Response.SearchChoices) != 1 || execution.Response.SearchChoices[0].ID != "choice-a" {
		t.Fatalf("choice response should preserve choices, got %#v", execution.Response.SearchChoices)
	}
	if len(execution.Response.Knowledge) != 1 || execution.Response.Knowledge[0].Title != "课程A/实验一.md" {
		t.Fatalf("choice response should expose knowledge title, got %#v", execution.Response.Knowledge)
	}
	if len(calls) != 1 || calls[0].BodyContent {
		t.Fatalf("choices should stop before body search, calls=%#v", calls)
	}
}

func TestExecuteAgentSearchPlanChoiceKnowledgeFallsBackToTitle(t *testing.T) {
	plan := planAgentSearch(agentSearchPlanInput{Query: "实验一", Limit: 5, DeepSearchEnabled: true})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			return search.QueryResponse{
				NeedsSelection: true,
				Choices: []search.SearchChoice{{
					ID:          "choice-a",
					Kind:        "file",
					SourceID:    "docs",
					SourceTitle: "Docs",
					DocumentID:  "doc-a",
					Title:       "实验一.md",
					Snippet:     "实验一",
				}},
			}, nil
		},
	}

	execution := executor.Execute(context.Background(), plan, nil)

	if execution.Response == nil || len(execution.Response.Knowledge) != 1 {
		t.Fatalf("expected choice knowledge, got %#v", execution)
	}
	if execution.Response.Knowledge[0].Title != "实验一.md" {
		t.Fatalf("knowledge title should fall back to choice title, got %#v", execution.Response.Knowledge)
	}
}

func TestExecuteAgentSearchPlanRunsBodyStageWhenPathIsEmpty(t *testing.T) {
	calls := []search.QueryRequest{}
	plan := planAgentSearch(agentSearchPlanInput{Query: "body-token", Limit: 5, DeepSearchEnabled: true})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			calls = append(calls, req)
			if !req.BodyContent {
				return search.QueryResponse{}, nil
			}
			return search.QueryResponse{Hits: []search.Hit{{
				CitationID: "c-body",
				SourceID:   "docs",
				SourceType: string(search.SourceFolder),
				DocumentID: "doc-body",
				ChunkID:    "chunk-body",
				Title:      "body.md",
				URI:        "file:///tmp/body.md",
				Snippet:    "body-token in content",
				Ordinal:    1,
			}}}, nil
		},
	}

	execution := executor.Execute(context.Background(), plan, nil)

	if execution.Response != nil {
		t.Fatalf("body hit should return result for synthesis, got response %#v", execution.Response)
	}
	if len(execution.Result.Hits) != 1 || execution.Result.Hits[0].CitationID != "c-body" {
		t.Fatalf("expected body result, got %#v", execution.Result)
	}
	if len(calls) != 2 || calls[0].BodyContent || !calls[1].BodyContent {
		t.Fatalf("expected path then body calls, got %#v", calls)
	}
}

func TestExecuteAgentSearchPlanFallsBackForMultipleWeakBodyOnlyHits(t *testing.T) {
	var fallbackCalled bool
	plan := planAgentSearch(agentSearchPlanInput{Query: "body-token", Limit: 5, DeepSearchEnabled: true})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			if !req.BodyContent {
				return search.QueryResponse{}, nil
			}
			return search.QueryResponse{Hits: []search.Hit{
				{
					CitationID: "c-body-a",
					SourceID:   "docs",
					SourceType: string(search.SourceFolder),
					DocumentID: "doc-a",
					ChunkID:    "chunk-a",
					Title:      "a.md",
					URI:        "file:///tmp/a.md",
					Snippet:    "body-token maybe",
					Ordinal:    1,
				},
				{
					CitationID: "c-body-b",
					SourceID:   "docs",
					SourceType: string(search.SourceFolder),
					DocumentID: "doc-b",
					ChunkID:    "chunk-b",
					Title:      "b.md",
					URI:        "file:///tmp/b.md",
					Snippet:    "body-token maybe",
					Ordinal:    1,
				},
			}}, nil
		},
		Fallback: func(ctx context.Context, plan agentSearchPlan, onStep func(agentapi.SearchStep)) (agentapi.ChatResponse, bool) {
			fallbackCalled = true
			return agentapi.ChatResponse{Message: "fallback resolved ambiguity", SearchPerformed: true}, true
		},
		HasEnabledFolderSource: func() bool { return true },
	}

	execution := executor.Execute(context.Background(), plan, nil)

	if !fallbackCalled {
		t.Fatal("multiple weak body-only hits should use fallback")
	}
	if execution.Response == nil || execution.Response.Message != "fallback resolved ambiguity" {
		t.Fatalf("expected fallback response, got %#v", execution)
	}
}

func TestExecuteAgentSearchPlanUsesFallbackAfterLocalMiss(t *testing.T) {
	var fallbackCalled bool
	plan := planAgentSearch(agentSearchPlanInput{
		Query:             "missing",
		SourceID:          "docs",
		PathPrefix:        "internal/search",
		DocumentID:        "doc-search",
		Limit:             5,
		DeepSearchEnabled: false,
	})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			return search.QueryResponse{}, nil
		},
		Fallback: func(ctx context.Context, fallbackPlan agentSearchPlan, onStep func(agentapi.SearchStep)) (agentapi.ChatResponse, bool) {
			fallbackCalled = true
			if fallbackPlan.Query != "missing" || fallbackPlan.DeepSearchEnabled {
				t.Fatalf("bad fallback plan query=%q deep=%v", fallbackPlan.Query, fallbackPlan.DeepSearchEnabled)
			}
			if len(fallbackPlan.Stages) != 1 {
				t.Fatalf("bad fallback stage count: %#v", fallbackPlan.Stages)
			}
			req := fallbackPlan.Stages[0].Request
			if req.SourceID != "docs" || req.PathPrefix != "internal/search" || req.DocumentID != "doc-search" {
				t.Fatalf("fallback lost scoped constraints: %#v", req)
			}
			return agentapi.ChatResponse{Message: "fallback answer", SearchPerformed: true}, true
		},
		HasEnabledFolderSource: func() bool { return true },
	}

	execution := executor.Execute(context.Background(), plan, nil)

	if !fallbackCalled {
		t.Fatal("expected fallback call")
	}
	if execution.Response == nil || execution.Response.Message != "fallback answer" {
		t.Fatalf("expected fallback response, got %#v", execution)
	}
}

func TestExecuteAgentSearchPlanReturnsLocalMachineCoverageMessageWhenOnlyAppSourceWasSearched(t *testing.T) {
	plan := planAgentSearch(agentSearchPlanInput{Query: "missing", Limit: 5, DeepSearchEnabled: false})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			return search.QueryResponse{}, nil
		},
		HasEnabledFolderSource: func() bool { return false },
	}

	execution := executor.Execute(context.Background(), plan, nil)

	assertLocalMachineMissMessage(t, execution.Response)
}

func TestExecuteAgentSearchPlanReturnsNoEvidenceForScopedMissWithoutFolderSource(t *testing.T) {
	plan := planAgentSearch(agentSearchPlanInput{
		Query:      "missing",
		SourceID:   "app-source",
		DocumentID: "app-doc",
		Limit:      5,
	})
	executor := agentSearchPlanExecutor{
		Query: func(ctx context.Context, req search.QueryRequest) (search.QueryResponse, error) {
			return search.QueryResponse{}, nil
		},
		HasEnabledFolderSource: func() bool { return false },
	}

	execution := executor.Execute(context.Background(), plan, nil)

	assertLocalMachineMissMessage(t, execution.Response)
}

func assertLocalMachineMissMessage(t *testing.T, response *agentapi.ChatResponse) {
	t.Helper()
	if response == nil {
		t.Fatal("expected local-machine miss response, got nil")
	}
	message := response.Message
	for _, want := range []string{
		"本机没有找到足够证据。",
		"本机目录",
		"授权全磁盘访问",
		"等待系统索引",
		"换一个关键词继续本机搜索",
		"添加全磁盘访问授权",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("local-machine miss message missing %q: %q", want, message)
		}
	}
	for _, forbidden := range []string{
		"LazyTool",
		"内部数据",
		"项目文件夹",
		"没有可检索的本机目录",
		"添加要搜索的本机目录",
	} {
		if strings.Contains(message, forbidden) {
			t.Fatalf("local-machine miss message should not contain %q: %q", forbidden, message)
		}
	}
}
