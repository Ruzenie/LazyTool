package api

import (
	"context"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

// AnswerQA adapts the Server's legacy QA producer (llmAgentQAResponse) onto the
// v2 handlers.QAResponder interface so the agentruntime QA pipeline can produce
// a real answer without agentruntime importing this package.
func (s *Server) AnswerQA(ctx context.Context, query string, turn pipeline.Turn) (handlers.QAResult, error) {
	knowledge := s.safeAgentKnowledge()
	req := agentapi.ChatRequest{Message: strings.TrimSpace(query), Images: turn.Request.Images}
	if req.Message == "" {
		req.Message = strings.TrimSpace(turn.Request.Message)
	}
	response, ok := s.llmAgentQAResponse(ctx, req, knowledge)
	if !ok {
		return handlers.QAResult{}, nil
	}
	return handlers.QAResult{Answer: strings.TrimSpace(response.Message)}, nil
}
