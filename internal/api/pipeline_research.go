package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

// Research: external / online / latest / third-party material (product, tech,
// papers, competitor research, GitHub, web sources).
func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentResearch,
		Order:      20,
		RouterHint: "research：需要外部、联网、最新或第三方资料（产品/技术/论文/竞品调研、GitHub、网页来源）。用户明确要求联网/上网查/网络调研时必须选 research。",
		Examples: []agentRouteExample{
			{Input: "联网搜索 agent 如何落地", Intent: AgentIntentResearch, Query: "agent 如何落地", Reason: "用户明确要求联网搜索"},
			{Input: "调研下业界主流的向量数据库", Intent: AgentIntentResearch, Query: "业界主流向量数据库", Reason: "需要联网调研外部资料"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, _ func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentResearchPipeline(ctx, route, req)
		},
	})
}

// runAgentResearchPipeline reproduces the original research branch: rewrite the
// message to the routed query and start the research response.
func (s *Server) runAgentResearchPipeline(ctx context.Context, route AgentRoute, req agentapi.ChatRequest) agentapi.ChatResponse {
	researchReq := req
	if query := route.SearchQuery(); query != "" {
		researchReq.Message = query
	}
	return s.startAgentResearchResponse(ctx, researchReq)
}
