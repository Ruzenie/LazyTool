package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

func (s *Server) StartDiscussionSession(ctx context.Context, req handlers.DiscussionSessionStartRequest) (discussion.DiscussionSession, error) {
	startImmediately := false
	return s.createDiscussionSession(ctx, discussion.StartRequest{
		Topic:            req.Topic,
		PresetID:         req.PresetID,
		AgentIDs:         req.AgentIDs,
		MaxRounds:        req.MaxRounds,
		StageMode:        "guided",
		StartImmediately: &startImmediately,
	})
}
