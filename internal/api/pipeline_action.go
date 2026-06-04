package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

// Action: operate LazyTool or the host (open/close/switch pages, settings,
// kill process, run executors, open external apps/URLs, run shortcuts).
func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentAction,
		Order:      30,
		RouterHint: "action：用户想操作 LazyTool 或本机（打开/关闭/切换页面、改设置、终止进程、运行执行器、打开外部应用或网址、运行快捷指令）。",
		Examples: []agentRouteExample{
			{Input: "打开飞书", Intent: AgentIntentAction, Query: "打开飞书", Reason: "操作外部应用"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, _ func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentActionPipeline(ctx, route, req)
		},
	})
}

// runAgentActionPipeline reproduces the original action branch: try local
// process control first, otherwise the heuristic action response with intent
// actions filled in.
func (s *Server) runAgentActionPipeline(_ context.Context, _ AgentRoute, req agentapi.ChatRequest) agentapi.ChatResponse {
	knowledge := s.safeAgentKnowledge()
	if response, ok := s.localProcessControlResponse(req.Message); ok {
		response.Knowledge = knowledge
		response.SearchPerformed = false
		response.Pipeline = string(AgentIntentAction)
		response.Memory = memoryForAgentResponse(req, response)
		return response
	}
	response := heuristicAgentResponse(req.Message)
	response.Actions = ensureAgentIntentActions(req.Message, response.Actions)
	response.Knowledge = knowledge
	response.SearchPerformed = false
	response.Pipeline = string(AgentIntentAction)
	response.Memory = memoryForAgentResponse(req, response)
	return response
}
