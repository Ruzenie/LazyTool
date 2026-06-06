package api

import (
	"context"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/search"
)

type agentSearchPlanStageKind string

const (
	agentSearchPlanStagePathLocal agentSearchPlanStageKind = "path_local"
	agentSearchPlanStageBodyLocal agentSearchPlanStageKind = "body_local"
)

type agentSearchPlanInput struct {
	Query             string
	SourceID          string
	PathPrefix        string
	DocumentID        string
	Limit             int
	DeepSearchEnabled bool
}

type agentSearchPlan struct {
	Query                string
	DeepSearchEnabled    bool
	AllowAgenticFallback bool
	Stages               []agentSearchPlanStage
}

type agentSearchPlanStage struct {
	Kind    agentSearchPlanStageKind
	Request search.QueryRequest
	Summary string
}

func planAgentSearch(input agentSearchPlanInput) agentSearchPlan {
	query := strings.TrimSpace(input.Query)
	limit := input.Limit
	if limit <= 0 {
		limit = 8
	}
	base := search.QueryRequest{
		Query:      query,
		Limit:      limit,
		SourceID:   strings.TrimSpace(input.SourceID),
		PathPrefix: strings.TrimSpace(input.PathPrefix),
		DocumentID: strings.TrimSpace(input.DocumentID),
	}
	plan := agentSearchPlan{
		Query:                query,
		DeepSearchEnabled:    input.DeepSearchEnabled,
		AllowAgenticFallback: true,
		Stages: []agentSearchPlanStage{{
			// BodyContent=false keeps this on the standard shallow index: folder
			// path/name chunks and app-source ordinal-0 records. PathOnly would
			// exclude app-source FTS hits, so the planner keeps this broader
			// shallow local stage.
			Kind:    agentSearchPlanStagePathLocal,
			Request: withBodyContent(base, false),
			Summary: "正在搜索浅层本地索引",
		}},
	}
	if input.DeepSearchEnabled {
		plan.Stages = append(plan.Stages, agentSearchPlanStage{
			Kind:    agentSearchPlanStageBodyLocal,
			Request: withBodyContent(base, true),
			Summary: "正在搜索文件内容",
		})
	}
	return plan
}

func withBodyContent(req search.QueryRequest, body bool) search.QueryRequest {
	req.BodyContent = body
	return req
}

type agentSearchPlanExecutor struct {
	Query                  func(context.Context, search.QueryRequest) (search.QueryResponse, error)
	Fallback               func(context.Context, agentSearchPlan, func(agentapi.SearchStep)) (agentapi.ChatResponse, bool)
	HasEnabledFolderSource func() bool
}

type agentSearchPlanExecution struct {
	Result   search.QueryResponse
	Response *agentapi.ChatResponse
}

func (e agentSearchPlanExecutor) Execute(ctx context.Context, plan agentSearchPlan, onStep func(agentapi.SearchStep)) agentSearchPlanExecution {
	emit := func(step agentapi.SearchStep) {
		if onStep != nil {
			onStep(step)
		}
	}
	var lastResult search.QueryResponse
	for _, stage := range plan.Stages {
		emit(agentapi.SearchStep{Kind: "thought", Summary: stage.Summary, OK: true})
		if e.Query == nil {
			continue
		}
		result, err := e.Query(ctx, stage.Request)
		if err != nil {
			emit(agentapi.SearchStep{Kind: "result", Summary: "搜索阶段失败：" + err.Error(), OK: false})
			continue
		}
		lastResult = result
		if result.NeedsSelection {
			response := agentSearchChoiceResponse(result)
			return agentSearchPlanExecution{Result: result, Response: &response}
		}
		if searchResultReliable(stage.Kind, result) {
			return agentSearchPlanExecution{Result: result}
		}
		if stage.Kind == agentSearchPlanStagePathLocal && !plan.DeepSearchEnabled {
			emit(agentapi.SearchStep{Kind: "result", Summary: "未启用深度搜索，跳过文件内容搜索", OK: true})
		}
	}
	if plan.AllowAgenticFallback && e.Fallback != nil {
		if response, ok := e.Fallback(ctx, plan, onStep); ok {
			return agentSearchPlanExecution{Result: lastResult, Response: &response}
		}
	}
	if e.HasEnabledFolderSource != nil && !e.HasEnabledFolderSource() && !searchPlanScoped(plan) {
		response := agentSearchNoFolderResponse()
		return agentSearchPlanExecution{Result: lastResult, Response: &response}
	}
	response := agentSearchNoEvidenceResponse()
	return agentSearchPlanExecution{Result: lastResult, Response: &response}
}

func searchResultReliable(stageKind agentSearchPlanStageKind, result search.QueryResponse) bool {
	if result.NeedsSelection {
		return true
	}
	if len(result.Hits) == 0 {
		return false
	}
	if stageKind == agentSearchPlanStagePathLocal {
		return true
	}
	if len(result.Hits) > 1 {
		allBodyOnly := true
		for _, hit := range result.Hits {
			if hit.Ordinal == 0 || hit.SourceType == string(search.SourceApp) {
				allBodyOnly = false
				break
			}
		}
		if allBodyOnly {
			return false
		}
	}
	first := result.Hits[0]
	if first.Ordinal == 0 || first.SourceType == string(search.SourceApp) {
		return true
	}
	return strings.TrimSpace(first.URI) != "" && strings.TrimSpace(first.Snippet) != ""
}

func searchPlanScoped(plan agentSearchPlan) bool {
	for _, stage := range plan.Stages {
		req := stage.Request
		if strings.TrimSpace(req.SourceID) != "" || strings.TrimSpace(req.PathPrefix) != "" || strings.TrimSpace(req.DocumentID) != "" {
			return true
		}
	}
	return false
}

func agentSearchChoiceResponse(result search.QueryResponse) agentapi.ChatResponse {
	knowledge := make([]agentapi.KnowledgeItem, 0, len(result.Choices))
	for _, choice := range result.Choices {
		title := strings.TrimSpace(choice.RelativePath)
		if title == "" {
			title = strings.TrimSpace(choice.Title)
		}
		knowledge = append(knowledge, agentapi.KnowledgeItem{
			Title:        title,
			Content:      choice.Snippet,
			SourceTitle:  choice.SourceTitle,
			SourceType:   string(search.SourceFolder),
			RelativePath: choice.RelativePath,
			ParentPath:   choice.ParentPath,
		})
	}
	return agentapi.ChatResponse{
		Message:         "找到多个可能位置，请先选择一个文件或目录。",
		Actions:         []agentapi.Action{},
		Knowledge:       knowledge,
		SearchPerformed: true,
		NeedsSelection:  true,
		SearchChoices:   result.Choices,
	}
}

func agentSearchNoFolderResponse() agentapi.ChatResponse {
	return agentapi.ChatResponse{
		Message:         "本机没有找到足够证据。当前可覆盖的本机目录受可访问范围、文件权限和系统索引状态限制，可能需要授权全磁盘访问、等待系统索引，或换一个关键词继续本机搜索。可在系统设置中添加全磁盘访问授权来扩大本机目录覆盖。",
		Actions:         []agentapi.Action{},
		Knowledge:       []agentapi.KnowledgeItem{},
		SearchPerformed: true,
	}
}

func agentSearchNoEvidenceResponse() agentapi.ChatResponse {
	return agentapi.ChatResponse{
		Message:         "本机没有找到足够证据。当前可覆盖的本机目录受可访问范围、文件权限和系统索引状态限制，可能需要授权全磁盘访问、等待系统索引，或换一个关键词继续本机搜索。可在系统设置中添加全磁盘访问授权来扩大本机目录覆盖。",
		Actions:         []agentapi.Action{},
		Knowledge:       []agentapi.KnowledgeItem{},
		SearchPerformed: true,
	}
}
