package handlers

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type fakeDiscussionStarter struct {
	request DiscussionSessionStartRequest
	session discussion.DiscussionSession
	err     error
	calls   int
}

func (s *fakeDiscussionStarter) StartDiscussionSession(_ context.Context, req DiscussionSessionStartRequest) (discussion.DiscussionSession, error) {
	s.calls++
	s.request = req
	return s.session, s.err
}

func TestDiscussionHandlerInitialRouteReturnsProposal(t *testing.T) {
	handler := NewDiscussionHandler(nil)
	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-1", Message: "讨论 agent 如何落地"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindDiscussion, Query: "讨论 agent 如何落地"},
	}, nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if len(result.Proposals) != 1 || result.Proposals[0].Type != "discussion.start" {
		t.Fatalf("proposals = %#v", result.Proposals)
	}
	if result.Proposals[0].Payload["topic"] != "讨论 agent 如何落地" {
		t.Fatalf("proposal payload = %#v", result.Proposals[0].Payload)
	}
}

func TestDiscussionHandlerStartUsesStarter(t *testing.T) {
	starter := &fakeDiscussionStarter{session: discussion.DiscussionSession{
		ID:        "discussion-1",
		Topic:     "Agent 落地方案",
		Stage:     discussion.StageDiscussion,
		Status:    discussion.StatusIdle,
		StreamURL: "/api/discussions/discussion-1/stream",
	}}
	handler := NewDiscussionHandler(starter)

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{
			TurnID:        "turn-1",
			ControlAction: contract.ControlStartDiscussion,
			Context: &contract.AgentTurnContext{Params: map[string]any{
				"proposal_id": "proposal-1",
				"topic":       "Agent 落地方案",
				"preset_id":   "implementation_plan",
				"max_rounds":  "4",
			}},
		},
		Route: contract.AgentRoute{Kind: contract.IntentKindDiscussion},
	}, nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if starter.calls != 1 {
		t.Fatalf("starter calls=%d", starter.calls)
	}
	if starter.request.Topic != "Agent 落地方案" || starter.request.PresetID != "implementation_plan" || starter.request.MaxRounds != 4 {
		t.Fatalf("starter request = %#v", starter.request)
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0].Payload["session_id"] != "discussion-1" {
		t.Fatalf("artifacts = %#v", result.Artifacts)
	}
}
