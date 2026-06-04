package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentruntime"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	agrouter "github.com/ruzenie/lazy-tool/internal/agentruntime/router"
)

func (s *Server) RunAgentTurn(ctx context.Context, req contract.AgentTurnRequest, emit func(contract.AgentTurnEvent)) (contract.AgentTurnResult, error) {
	reg := pipeline.NewRegistry()
	handler := agentTurnLegacyHandler{s: s}
	reg.Register(contract.IntentKindQA, handler)
	reg.Register(contract.IntentKindSearch, agentTurnSearchHandler{s: s})
	reg.Register(contract.IntentKindResearch, handlers.NewResearchHandler(s))
	reg.Register(contract.IntentKindAction, handlers.NewActionHandler(s))
	reg.Register(contract.IntentKindDiscussion, handlers.NewDiscussionHandler(s))
	rt := agentruntime.New(agentruntime.RuntimeOptions{
		Router:   agrouter.New(nil),
		Registry: reg,
	})
	return rt.Run(ctx, req, emit)
}

type agentTurnLegacyHandler struct {
	s *Server
}

func (h agentTurnLegacyHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	switch turn.Route.Kind {
	case contract.IntentKindQA:
		if h.s != nil {
			if ok, escalation := shouldEscalateToResearch(turn.Route, nil, h.s.cfg, turn.Request); ok {
				researchRoute := turn.Route
				researchRoute.Kind = contract.IntentKindResearch
				researchRoute.Name = contract.IntentNameWebResearch
				researchRoute.Scope = contract.ScopeNetwork
				researchRoute.AllowNetwork = true
				researchRoute.Reason = escalation.Reason
				return handlers.NewResearchHandler(h.s).Handle(ctx, pipeline.Turn{Request: turn.Request, Route: researchRoute}, emit)
			}
		}
		fallthrough
	default:
		if emit != nil {
			emit(contract.EventPipelineStarted, map[string]any{"kind": string(turn.Route.Kind)})
		}
		return contract.AgentTurnResult{
			Message: "v2 agent runtime foundation is active. This pipeline will be migrated in the next implementation phase.",
			Trace:   []contract.TraceItem{{Component: "pipeline", Message: "foundation handler used", Data: map[string]any{"kind": string(turn.Route.Kind)}}},
		}, nil
	}
}
