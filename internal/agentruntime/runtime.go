package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"reflect"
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
	if ctx == nil {
		ctx = context.Background()
	}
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
		result := cancelledResult(req, contract.AgentRoute{}, err)
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, err
	}
	emitEvent(contract.EventRouteStarted, map[string]any{"message_length": len([]rune(req.Message))})
	if err := ctx.Err(); err != nil {
		result := cancelledResult(req, contract.AgentRoute{}, err)
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, err
	}
	if r.router == nil {
		err := fmt.Errorf("agent runtime router is nil")
		result := contract.AgentTurnResult{ProtocolVersion: contract.ProtocolVersionV2, TurnID: req.TurnID, Error: &contract.AgentError{Code: "runtime_router_missing", Message: err.Error()}}
		emitEvent(contract.EventTurnError, terminalPayload(result))
		return result, err
	}
	route := r.router.Route(ctx, req)
	if err := ctx.Err(); err != nil {
		result := cancelledResult(req, route, err)
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, err
	}
	emitEvent(contract.EventRouteDecided, map[string]any{"route": route})
	if err := ctx.Err(); err != nil {
		result := cancelledResult(req, route, err)
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, err
	}

	handler, handlerKind, fallback, err := r.registry.Resolve(route.Kind)
	if err != nil {
		result := contract.AgentTurnResult{ProtocolVersion: contract.ProtocolVersionV2, TurnID: req.TurnID, Route: route, Error: &contract.AgentError{Code: "pipeline_missing", Message: err.Error()}}
		emitEvent(contract.EventTurnError, terminalPayload(result))
		return result, err
	}
	if err := ctx.Err(); err != nil {
		result := cancelledResult(req, route, err)
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, err
	}

	result, err := handler.Handle(ctx, pipeline.Turn{Request: req, Route: copyAgentRoute(route)}, handlerEventSink(emitEvent))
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
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, err
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		result.Error = &contract.AgentError{Code: "turn_cancelled", Message: ctxErr.Error()}
		emitEvent(contract.EventTurnCancelled, terminalPayload(result))
		return result, ctxErr
	}
	if err != nil {
		result.Error = &contract.AgentError{Code: "pipeline_error", Message: err.Error()}
		emitEvent(contract.EventTurnError, terminalPayload(result))
		return result, err
	}
	result.Error = nil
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
	event := contract.NewEvent(e.turnID, sequence, eventType, copyPayload(payload), e.now())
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

func copyPayload(payload map[string]any) map[string]any {
	if payload == nil {
		return nil
	}
	copied := make(map[string]any, len(payload))
	for key, value := range payload {
		copied[key] = deepCopyEventValue(value)
	}
	return copied
}

func deepCopyEventValue(value any) any {
	if value == nil {
		return nil
	}
	switch typed := value.(type) {
	case contract.AgentTurnResult:
		return copyAgentTurnResult(typed)
	case contract.AgentRoute:
		return copyAgentRoute(typed)
	case contract.TraceItem:
		return copyTraceItem(typed)
	case []contract.TraceItem:
		return copyTraceItems(typed)
	case []contract.AgentArtifact:
		return copyArtifacts(typed)
	case []contract.AgentProposal:
		return copyProposals(typed)
	case []contract.AgentEvidence:
		return append([]contract.AgentEvidence(nil), typed...)
	case []contract.AgentMessage:
		return append([]contract.AgentMessage(nil), typed...)
	default:
		copied := deepCopyReflect(reflect.ValueOf(value))
		if !copied.IsValid() {
			return nil
		}
		return copied.Interface()
	}
}

func deepCopyReflect(value reflect.Value) reflect.Value {
	if !value.IsValid() {
		return value
	}
	switch value.Kind() {
	case reflect.Interface:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		return deepCopyReflect(value.Elem())
	case reflect.Map:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		copied := reflect.MakeMapWithSize(value.Type(), value.Len())
		for _, key := range value.MapKeys() {
			copiedValue := valueForType(deepCopyReflect(value.MapIndex(key)), value.Type().Elem())
			copied.SetMapIndex(key, copiedValue)
		}
		return copied
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		copied := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := 0; i < value.Len(); i++ {
			copied.Index(i).Set(valueForType(deepCopyReflect(value.Index(i)), value.Type().Elem()))
		}
		return copied
	case reflect.Array:
		copied := reflect.New(value.Type()).Elem()
		for i := 0; i < value.Len(); i++ {
			copied.Index(i).Set(valueForType(deepCopyReflect(value.Index(i)), value.Type().Elem()))
		}
		return copied
	case reflect.Pointer:
		if value.IsNil() {
			return reflect.Zero(value.Type())
		}
		copied := reflect.New(value.Type().Elem())
		copied.Elem().Set(valueForType(deepCopyReflect(value.Elem()), value.Type().Elem()))
		return copied
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).PkgPath != "" {
				return value
			}
		}
		copied := reflect.New(value.Type()).Elem()
		for i := 0; i < value.NumField(); i++ {
			copied.Field(i).Set(valueForType(deepCopyReflect(value.Field(i)), value.Type().Field(i).Type))
		}
		return copied
	default:
		return value
	}
}

func valueForType(value reflect.Value, target reflect.Type) reflect.Value {
	if !value.IsValid() {
		return reflect.Zero(target)
	}
	if value.Type().AssignableTo(target) {
		return value
	}
	if value.Type().ConvertibleTo(target) {
		return value.Convert(target)
	}
	return reflect.Zero(target)
}

func copyAgentTurnResult(result contract.AgentTurnResult) contract.AgentTurnResult {
	result.Route = copyAgentRoute(result.Route)
	result.Artifacts = copyArtifacts(result.Artifacts)
	result.Proposals = copyProposals(result.Proposals)
	result.Evidence = append([]contract.AgentEvidence(nil), result.Evidence...)
	result.Trace = copyTraceItems(result.Trace)
	if result.Error != nil {
		errorCopy := *result.Error
		result.Error = &errorCopy
	}
	return result
}

func copyAgentRoute(route contract.AgentRoute) contract.AgentRoute {
	route.Tags = append([]string(nil), route.Tags...)
	route.Params = copyPayload(route.Params)
	return route
}

func copyTraceItems(items []contract.TraceItem) []contract.TraceItem {
	if items == nil {
		return nil
	}
	copied := make([]contract.TraceItem, len(items))
	for i, item := range items {
		copied[i] = copyTraceItem(item)
	}
	return copied
}

func copyTraceItem(item contract.TraceItem) contract.TraceItem {
	item.Data = copyPayload(item.Data)
	return item
}

func copyArtifacts(artifacts []contract.AgentArtifact) []contract.AgentArtifact {
	if artifacts == nil {
		return nil
	}
	copied := make([]contract.AgentArtifact, len(artifacts))
	for i, artifact := range artifacts {
		copied[i] = artifact
		copied[i].Payload = copyPayload(artifact.Payload)
	}
	return copied
}

func copyProposals(proposals []contract.AgentProposal) []contract.AgentProposal {
	if proposals == nil {
		return nil
	}
	copied := make([]contract.AgentProposal, len(proposals))
	for i, proposal := range proposals {
		copied[i] = proposal
		copied[i].Payload = copyPayload(proposal.Payload)
	}
	return copied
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

func terminalPayload(result contract.AgentTurnResult) map[string]any {
	payload := map[string]any{"result": result}
	if result.Error != nil {
		payload["error"] = result.Error.Message
	}
	return payload
}
