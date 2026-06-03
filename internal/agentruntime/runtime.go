package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"sync"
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

func defaultIDFunc(prefix string) string {
	return prefix + "-" + uuid.NewString()
}

func defaultNow() time.Time {
	return time.Now().UTC()
}

func New(opts RuntimeOptions) Runtime {
	idFunc := opts.IDFunc
	if idFunc == nil {
		idFunc = defaultIDFunc
	}
	now := opts.Now
	if now == nil {
		now = defaultNow
	}
	return Runtime{router: opts.Router, registry: opts.Registry, idFunc: idFunc, now: now}
}

func (r Runtime) Run(ctx context.Context, req contract.AgentTurnRequest, emit func(contract.AgentTurnEvent)) (contract.AgentTurnResult, error) {
	idFunc := r.idFunc
	if idFunc == nil {
		idFunc = defaultIDFunc
	}
	now := r.now
	if now == nil {
		now = defaultNow
	}
	if req.ProtocolVersion == "" {
		req.ProtocolVersion = contract.ProtocolVersionV2
	}
	if req.TurnID == "" {
		req.TurnID = idFunc("turn")
	}
	events := newRuntimeEventEmitter(req.TurnID, now, emit)
	emitEvent := events.emit

	if err := ctx.Err(); err != nil {
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": err.Error()})
		return cancelledResult(req, contract.AgentRoute{}, err), err
	}
	emitEvent(contract.EventRouteStarted, map[string]any{"message_length": len([]rune(req.Message))})
	if err := ctx.Err(); err != nil {
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": err.Error()})
		return cancelledResult(req, contract.AgentRoute{}, err), err
	}
	if r.router == nil {
		err := fmt.Errorf("agent runtime router is nil")
		emitEvent(contract.EventTurnError, map[string]any{"error": err.Error()})
		return contract.AgentTurnResult{ProtocolVersion: contract.ProtocolVersionV2, TurnID: req.TurnID, Error: &contract.AgentError{Code: "runtime_router_missing", Message: err.Error()}}, err
	}
	route := r.router.Route(ctx, req)
	if err := ctx.Err(); err != nil {
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": err.Error(), "route": route})
		return cancelledResult(req, route, err), err
	}
	emitEvent(contract.EventRouteDecided, map[string]any{"route": route})
	if err := ctx.Err(); err != nil {
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": err.Error(), "route": route})
		return cancelledResult(req, route, err), err
	}

	handler, handlerKind, fallback, err := r.registry.Resolve(route.Kind)
	if err != nil {
		emitEvent(contract.EventTurnError, map[string]any{"error": err.Error()})
		return contract.AgentTurnResult{ProtocolVersion: contract.ProtocolVersionV2, TurnID: req.TurnID, Route: route, Error: &contract.AgentError{Code: "pipeline_missing", Message: err.Error()}}, err
	}
	if err := ctx.Err(); err != nil {
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": err.Error(), "route": route})
		return cancelledResult(req, route, err), err
	}

	result, err := handler.Handle(ctx, pipeline.Turn{Request: req, Route: route}, handlerEventSink(emitEvent))
	result.ProtocolVersion = contract.ProtocolVersionV2
	result.TurnID = req.TurnID
	result.Route = route
	if fallback {
		result.Trace = append(result.Trace, contract.TraceItem{
			Component: "pipeline",
			Message:   "fallback handler used",
			Data: map[string]any{
				"route_kind":   string(route.Kind),
				"handler_kind": string(handlerKind),
				"fallback":     true,
			},
		})
	}
	if isCancellation(err) {
		result.Error = &contract.AgentError{Code: "turn_cancelled", Message: err.Error()}
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": err.Error(), "route": route})
		return result, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		result.Error = &contract.AgentError{Code: "turn_cancelled", Message: ctxErr.Error()}
		emitEvent(contract.EventTurnCancelled, map[string]any{"error": ctxErr.Error(), "route": route})
		return result, ctxErr
	}
	if err != nil {
		result.Error = &contract.AgentError{Code: "pipeline_error", Message: err.Error()}
		emitEvent(contract.EventTurnError, map[string]any{"error": err.Error()})
		return result, err
	}
	emitEvent(contract.EventPipelineCompleted, map[string]any{"kind": string(route.Kind), "handler_kind": string(handlerKind), "fallback": fallback})
	emitEvent(contract.EventTurnCompleted, map[string]any{"result": result})
	return result, nil
}

type runtimeEventEmitter struct {
	turnID string
	now    func() time.Time
	emitFn func(contract.AgentTurnEvent)

	sequenceMu sync.Mutex
	sequence   uint64
	terminal   bool

	orderMu sync.Mutex
	order   *sync.Cond
	next    uint64
}

func newRuntimeEventEmitter(turnID string, now func() time.Time, emit func(contract.AgentTurnEvent)) *runtimeEventEmitter {
	emitter := &runtimeEventEmitter{turnID: turnID, now: now, emitFn: emit, next: 1}
	emitter.order = sync.NewCond(&emitter.orderMu)
	return emitter
}

func (e *runtimeEventEmitter) emit(eventType string, payload map[string]any) {
	e.sequenceMu.Lock()
	if e.terminal {
		e.sequenceMu.Unlock()
		return
	}
	e.sequence++
	sequence := e.sequence
	event := contract.NewEvent(e.turnID, sequence, eventType, payload, e.now())
	if isTerminalEvent(eventType) {
		e.terminal = true
	}
	e.sequenceMu.Unlock()

	e.orderMu.Lock()
	for sequence != e.next {
		e.order.Wait()
	}
	e.orderMu.Unlock()

	if e.emitFn != nil {
		e.emitFn(event)
	}

	e.orderMu.Lock()
	e.next++
	e.order.Broadcast()
	e.orderMu.Unlock()
}

func isTerminalEvent(eventType string) bool {
	return eventType == contract.EventTurnCompleted || eventType == contract.EventTurnError || eventType == contract.EventTurnCancelled
}

func handlerEventSink(emit pipeline.EventSink) pipeline.EventSink {
	return func(eventType string, payload map[string]any) {
		if isTerminalEvent(eventType) {
			return
		}
		emit(eventType, payload)
	}
}

func isCancellation(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func cancelledResult(req contract.AgentTurnRequest, route contract.AgentRoute, err error) contract.AgentTurnResult {
	return contract.AgentTurnResult{
		ProtocolVersion: contract.ProtocolVersionV2,
		TurnID:          req.TurnID,
		Route:           route,
		Error:           &contract.AgentError{Code: "turn_cancelled", Message: err.Error()},
	}
}
