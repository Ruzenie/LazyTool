package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

// Search: query the user's own data inside LazyTool (task history, discussion
// records, device state, in-app info) or explicitly named local files/dirs.
func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentSearch,
		Order:      10,
		RouterHint: "search：用户想查自己在 LazyTool 里的数据（历史任务、讨论记录、设备状态、应用内信息），或明确指向本机已配置的文件/目录。",
		Examples: []agentRouteExample{
			{Input: "我上周派发的任务结果", Intent: AgentIntentSearch, Query: "上周派发的任务结果", Reason: "查应用内任务历史"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, onSearchStep func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentSearchPipeline(ctx, route, req, onSearchStep)
		},
	})
}

// runAgentSearchPipeline reproduces the original search branch: run the agentic
// search loop for the route; if it produces no usable response, fall back to the
// qa pipeline (matching the original switch fall-through).
func (s *Server) runAgentSearchPipeline(ctx context.Context, route AgentRoute, req agentapi.ChatRequest, onSearchStep func(step agentapi.SearchStep)) agentapi.ChatResponse {
	if response, ok := s.agentSearchResponseForRouteWithStep(route, onSearchStep); ok {
		response.Pipeline = string(AgentIntentSearch)
		response.Memory = memoryForAgentResponse(req, response)
		return response
	}
	return s.runAgentQAPipeline(ctx, route, req)
}
