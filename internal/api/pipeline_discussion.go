package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
)

// Discussion: the user wants a multi-role discussion room to deliberate a plan
// and reach consensus. This is now a first-class routed pipeline rather than a
// keyword bolt-on inside the action branch.
func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentDiscussion,
		Order:      40,
		RouterHint: "discussion：用户想就某个方案/问题展开多角色讨论、共识或头脑风暴（“一起讨论一下”“讨论个方案”“开个讨论”“帮我和几个角色聊聊这个思路”）。",
		Examples: []agentRouteExample{
			{Input: "我们一起讨论一个搜索优化方案", Intent: AgentIntentDiscussion, Query: "搜索优化方案", Reason: "用户想发起多角色讨论"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, _ func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentDiscussionPipeline(ctx, route, req)
		},
	})
}

// runAgentDiscussionPipeline surfaces the discussion-room launch action driven by
// the router decision. The frontend opens the discussion room and starts a
// session with the inferred topic and round budget.
func (s *Server) runAgentDiscussionPipeline(_ context.Context, route AgentRoute, req agentapi.ChatRequest) agentapi.ChatResponse {
	knowledge := s.safeAgentKnowledge()
	topicSource := route.SearchQuery()
	if topicSource == "" {
		topicSource = req.Message
	}
	actions := []agentapi.Action{
		{Type: "navigate", Target: "discussion", Payload: map[string]string{}},
		{Type: "start_discussion", Payload: map[string]string{
			"topic":      inferDiscussionTopic(topicSource),
			"max_rounds": inferDiscussionMaxRounds(req.Message),
		}},
	}
	response := agentapi.ChatResponse{
		Message: "我来帮你发起一个讨论室，多个角色会围绕这个话题展开讨论并给出方案总结。",
		Actions: actions,
	}
	response.Knowledge = knowledge
	response.SearchPerformed = false
	response.Pipeline = string(AgentIntentDiscussion)
	response.Memory = memoryForAgentResponse(req, response)
	return response
}
