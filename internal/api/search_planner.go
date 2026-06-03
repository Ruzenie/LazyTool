package api

import (
	"context"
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
	Fallback               func(context.Context, agentSearchPlan, func(agentSearchStep)) (AgentChatResponse, bool)
	HasEnabledFolderSource func() bool
}

type agentSearchPlanExecution struct {
	Result   search.QueryResponse
	Response *AgentChatResponse
}
