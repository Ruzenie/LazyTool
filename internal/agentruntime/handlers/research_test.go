package handlers

import (
	"context"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

type fakeResearchStarter struct {
	request ResearchRunStartRequest
	ref     ResearchRunRef
	err     error
	calls   int
}

func (s *fakeResearchStarter) StartResearchRun(_ context.Context, req ResearchRunStartRequest) (ResearchRunRef, error) {
	s.calls++
	s.request = req
	return s.ref, s.err
}

func TestResearchHandlerStartsRunAndReturnsReference(t *testing.T) {
	starter := &fakeResearchStarter{ref: ResearchRunRef{ID: "research-1", Status: "queued"}}
	handler := NewResearchHandler(starter)

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-1", SessionID: "s1", Message: "agent 最新落地"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindResearch, Query: "agent 最新落地", AllowNetwork: true},
	}, nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	if starter.calls != 1 {
		t.Fatalf("starter calls=%d", starter.calls)
	}
	if starter.request.Query != "agent 最新落地" || starter.request.SessionID != "s1" {
		t.Fatalf("starter request = %#v", starter.request)
	}
	if result.Message != "正在进行联网研究。" {
		t.Fatalf("message = %q", result.Message)
	}
	if len(result.Artifacts) != 1 || result.Artifacts[0].Payload["research_run_id"] != "research-1" {
		t.Fatalf("artifacts = %#v", result.Artifacts)
	}
}

func TestResearchHandlerSanitizesLocalReferences(t *testing.T) {
	starter := &fakeResearchStarter{ref: ResearchRunRef{ID: "research-1", Status: "queued"}}
	handler := NewResearchHandler(starter)
	_, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{Message: "compare /Users/me/private.md file:///Users/me/token.txt agent 市场"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindResearch, Query: "compare /Users/me/private.md file:///Users/me/token.txt agent 市场"},
	}, nil)
	if err != nil {
		t.Fatalf("Handle returned error: %v", err)
	}
	for _, forbidden := range []string{"/Users/me", "file://"} {
		if strings.Contains(starter.request.Query, forbidden) {
			t.Fatalf("query leaked %q: %q", forbidden, starter.request.Query)
		}
	}
	if !strings.Contains(starter.request.Query, "agent") || !strings.Contains(starter.request.Query, "市场") {
		t.Fatalf("query lost safe terms: %q", starter.request.Query)
	}
}
