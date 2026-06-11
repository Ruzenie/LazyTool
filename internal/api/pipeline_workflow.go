package api

import (
	"context"
	"encoding/json"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentWorkflow,
		Order:      35,
		RouterHint: "workflow：用户明确要求生成、创建、配置、编排工作流或自动化流程。",
		Examples: []agentRouteExample{
			{Input: "帮我生成一个每天开始工作时准备环境的工作流", Intent: AgentIntentWorkflow, Query: "每天开始工作时准备环境", Reason: "用户明确要求生成工作流"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, _ func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentWorkflowPipeline(ctx, route, req)
		},
	})
}

func (s *Server) runAgentWorkflowPipeline(ctx context.Context, route AgentRoute, req agentapi.ChatRequest) agentapi.ChatResponse {
	query := route.SearchQuery()
	if query == "" {
		query = req.Message
	}
	payload, err := s.BuildWorkflowDraft(ctx, pipeline.Turn{
		Request: contract.AgentTurnRequest{Message: req.Message},
		Route: contract.AgentRoute{
			Kind:  contract.IntentKindWorkflow,
			Name:  contract.IntentNameCreateWorkflowDraft,
			Query: query,
		},
	})
	if err != nil {
		return agentapi.ChatResponse{
			Message:         "暂时无法生成工作流草案，请稍后再试。",
			Actions:         []agentapi.Action{},
			SearchPerformed: false,
			Pipeline:        string(AgentIntentWorkflow),
		}
	}
	response := agentapi.ChatResponse{
		Message: "我生成了一份工作流草案，可以进入画布继续编辑。",
		Actions: []agentapi.Action{
			{Type: "navigate", Target: "workflows", Payload: map[string]string{}},
			{Type: "edit_workflow_draft", Payload: workflowDraftActionPayload(payload)},
		},
		SearchPerformed: false,
		Pipeline:        string(AgentIntentWorkflow),
	}
	response.Knowledge = s.safeAgentKnowledge()
	response.Memory = memoryForAgentResponse(req, response)
	return response
}

func workflowDraftActionPayload(payload map[string]any) map[string]string {
	out := map[string]string{}
	for _, key := range []string{"id", "name", "description", "status", "source"} {
		if value, ok := payload[key].(string); ok {
			out[key] = value
		}
	}
	if data, err := json.Marshal(payload); err == nil {
		out["workflow_json"] = string(data)
	}
	if out["workflow_id"] == "" {
		out["workflow_id"] = out["id"]
	}
	return out
}
