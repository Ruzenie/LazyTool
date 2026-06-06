package api

import (
	"context"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
)

func (s *Server) StartResearchRun(ctx context.Context, req handlers.ResearchRunStartRequest) (handlers.ResearchRunRef, error) {
	if err := ctx.Err(); err != nil {
		return handlers.ResearchRunRef{}, err
	}
	runReq := researchrun.CreateRequest{
		SessionID: strings.TrimSpace(req.SessionID),
		Query:     strings.TrimSpace(req.Query),
		History:   agentTurnContractHistory(req.History),
	}
	run := s.ensureResearchStore().Create(runReq)
	runCtx, cancel := context.WithCancel(context.Background())
	s.researchRuns.SetCancel(run.ID, cancel)
	go s.runResearchAsync(runCtx, run.ID, runReq)
	return handlers.ResearchRunRef{ID: run.ID, Status: string(run.Status)}, nil
}

func agentTurnContractHistory(messages []contract.AgentMessage) []agentapi.ChatMessage {
	history := make([]agentapi.ChatMessage, 0, len(messages))
	for _, message := range messages {
		role := strings.TrimSpace(message.Role)
		content := strings.TrimSpace(message.Content)
		if role == "" || content == "" {
			continue
		}
		history = append(history, agentapi.ChatMessage{Role: role, Content: content})
	}
	return history
}
