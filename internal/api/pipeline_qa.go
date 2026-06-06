package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

// QA is the fallback pipeline: explain / answer from the model's own knowledge.
func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentQA,
		Order:      0,
		RouterHint: "qa：解释概念、知识问答、写作、闲聊，或仅凭模型自身知识就能回答、不需要查本地数据也不需要联网的问题。",
		Examples: []agentRouteExample{
			{Input: "什么是 RAG，agent 如何落地", Intent: AgentIntentQA, Query: "什么是 RAG，agent 如何落地", Reason: "知识性解释，无需查本地或联网"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, _ func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentQAPipeline(ctx, route, req)
		},
	})
}

// runAgentQAPipeline reproduces the original qa fallback path from
// dispatchAgentMessage: rewrite the message to the routed query, ask the agent
// LLM, strip actions, attach knowledge/memory.
func (s *Server) runAgentQAPipeline(ctx context.Context, route AgentRoute, req agentapi.ChatRequest) agentapi.ChatResponse {
	knowledge := s.safeAgentKnowledge()
	qaReq := req
	if query := route.SearchQuery(); query != "" {
		qaReq.Message = query
	}
	response, ok := s.llmAgentQAResponse(ctx, qaReq, knowledge)
	if !ok {
		response = agentapi.ChatResponse{Message: "我暂时无法生成回答，请稍后再试。", Actions: []agentapi.Action{}}
	} else {
		response.Actions = []agentapi.Action{}
	}
	response.Knowledge = knowledge
	response.SearchPerformed = false
	response.Pipeline = string(AgentIntentQA)
	response.Memory = memoryForAgentResponse(req, response)
	return response
}
