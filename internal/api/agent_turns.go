package api

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentruntime"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/handlers"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	agrouter "github.com/ruzenie/lazy-tool/internal/agentruntime/router"
)

// RunAgentTurn drives the unified agent runtime. The runtime (router + classifier +
// pipeline registry + handlers) is constructed once per Server and reused
// across turns.
func (s *Server) RunAgentTurn(ctx context.Context, req contract.AgentTurnRequest, emit func(contract.AgentTurnEvent)) (contract.AgentTurnResult, error) {
	rt := s.agentTurnRuntime()
	return rt.Run(ctx, req, emit)
}

func (s *Server) agentTurnRuntime() *agentruntime.Runtime {
	s.agentRuntimeOnce.Do(func() {
		reg := pipeline.NewRegistry()
		reg.Register(contract.IntentKindQA, agentTurnQAHandler{s: s, qa: handlers.NewQAHandler(s)})
		reg.Register(contract.IntentKindSearch, handlers.NewSearchHandler(s))
		reg.Register(contract.IntentKindResearch, handlers.NewResearchHandler(s))
		reg.Register(contract.IntentKindAction, handlers.NewActionHandler(s))
		reg.Register(contract.IntentKindDiscussion, handlers.NewDiscussionHandler(s))
		reg.Register(contract.IntentKindMedia, agentTurnMediaHandler{s: s})
		reg.Register(contract.IntentKindSkill, handlers.NewSkillHandler(s))
		reg.Register(contract.IntentKindWorkflow, handlers.NewWorkflowHandler(s))
		rt := agentruntime.New(agentruntime.RuntimeOptions{
			Router:   agrouter.New(newAgentTurnClassifier(s)),
			Registry: reg,
		})
		s.agentRuntime = &rt
	})
	return s.agentRuntime
}

// agentTurnQAHandler wraps the real QA pipeline with the QA->research
// escalation gate. If the routed QA turn looks like it needs fresh/networked
// information, it is escalated to the research handler; otherwise the QA
// handler produces a direct answer.
type agentTurnQAHandler struct {
	s  *Server
	qa handlers.QAHandler
}

func (h agentTurnQAHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if h.s != nil && turn.Route.Kind == contract.IntentKindQA {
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
	return h.qa.Handle(ctx, turn, emit)
}
