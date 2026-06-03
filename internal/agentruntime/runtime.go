package agentruntime

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

type Router interface {
	Route(context.Context, contract.AgentTurnRequest) contract.AgentRoute
}

type RuntimeOptions struct {
	Router   Router
	Registry *pipeline.Registry
	IDFunc   func(prefix string) string
	Now      func() time.Time
}

type Runtime struct {
	router   Router
	registry *pipeline.Registry
	idFunc   func(prefix string) string
	now      func() time.Time
}

func New(opts RuntimeOptions) Runtime {
	idFunc := opts.IDFunc
	if idFunc == nil {
		idFunc = func(prefix string) string { return prefix + "-" + uuid.NewString() }
	}
	now := opts.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return Runtime{router: opts.Router, registry: opts.Registry, idFunc: idFunc, now: now}
}

func (r Runtime) Run(ctx context.Context, req contract.AgentTurnRequest, emit func(contract.AgentTurnEvent)) (contract.AgentTurnResult, error) {
	if req.ProtocolVersion == "" {
		req.ProtocolVersion = contract.ProtocolVersionV2
	}
	if req.TurnID == "" {
		req.TurnID = r.idFunc("turn")
	}
	sequence := uint64(0)
	emitEvent := func(eventType string, payload map[string]any) {
		sequence++
		if emit != nil {
			emit(contract.NewEvent(req.TurnID, sequence, eventType, payload, r.now()))
		}
	}

	emitEvent(contract.EventRouteStarted, map[string]any{"message_length": len([]rune(req.Message))})
	if r.router == nil {
		err := fmt.Errorf("agent runtime router is nil")
		emitEvent(contract.EventTurnError, map[string]any{"error": err.Error()})
		return contract.AgentTurnResult{ProtocolVersion: contract.ProtocolVersionV2, TurnID: req.TurnID, Error: &contract.AgentError{Code: "runtime_router_missing", Message: err.Error()}}, err
	}
	route := r.router.Route(ctx, req)
	emitEvent(contract.EventRouteDecided, map[string]any{"route": route})

	handler, err := r.registry.Handler(route.Kind)
	if err != nil {
		emitEvent(contract.EventTurnError, map[string]any{"error": err.Error()})
		return contract.AgentTurnResult{ProtocolVersion: contract.ProtocolVersionV2, TurnID: req.TurnID, Route: route, Error: &contract.AgentError{Code: "pipeline_missing", Message: err.Error()}}, err
	}

	result, err := handler.Handle(ctx, pipeline.Turn{Request: req, Route: route}, emitEvent)
	result.ProtocolVersion = contract.ProtocolVersionV2
	result.TurnID = req.TurnID
	result.Route = route
	if err != nil {
		result.Error = &contract.AgentError{Code: "pipeline_error", Message: err.Error()}
		emitEvent(contract.EventTurnError, map[string]any{"error": err.Error()})
		return result, err
	}
	emitEvent(contract.EventPipelineCompleted, map[string]any{"kind": string(route.Kind)})
	emitEvent(contract.EventTurnCompleted, map[string]any{"result": result})
	return result, nil
}
