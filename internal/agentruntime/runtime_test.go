package agentruntime

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

type staticRouter struct {
	route contract.AgentRoute
}

func (r staticRouter) Route(context.Context, contract.AgentTurnRequest) contract.AgentRoute {
	return r.route
}

type staticHandler struct {
	result contract.AgentTurnResult
}

func (h staticHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	emit(contract.EventPipelineStarted, map[string]any{"kind": string(turn.Route.Kind)})
	h.result.Route = turn.Route
	h.result.Message = "ok"
	return h.result, nil
}

func TestRuntimeEmitsOrderedEvents(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, staticHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.ProtocolVersion != contract.ProtocolVersionV2 || result.TurnID == "" {
		t.Fatalf("bad result = %#v", result)
	}
	if len(events) < 4 {
		t.Fatalf("expected multiple events, got %#v", events)
	}
	for i := 1; i < len(events); i++ {
		if events[i].Sequence <= events[i-1].Sequence {
			t.Fatalf("events not ordered: %#v", events)
		}
	}
	if events[len(events)-1].Type != contract.EventTurnCompleted {
		t.Fatalf("last event = %s", events[len(events)-1].Type)
	}
}
