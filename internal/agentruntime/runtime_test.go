package agentruntime

import (
	"context"
	"errors"
	"sync"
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

type panicRouter struct{}

func (panicRouter) Route(context.Context, contract.AgentTurnRequest) contract.AgentRoute {
	panic("router should not be called")
}

type errorHandler struct {
	err error
}

func (h errorHandler) Handle(context.Context, pipeline.Turn, pipeline.EventSink) (contract.AgentTurnResult, error) {
	return contract.AgentTurnResult{Message: "failed"}, h.err
}

type concurrentHandler struct {
	count int
}

func (h concurrentHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	var wg sync.WaitGroup
	for i := 0; i < h.count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			emit(contract.EventSearchStep, map[string]any{"i": i})
		}(i)
	}
	wg.Wait()
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type lateEmitHandler struct {
	emit chan pipeline.EventSink
}

func (h lateEmitHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	h.emit <- emit
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type cancelContextHandler struct {
	cancel context.CancelFunc
}

func (h cancelContextHandler) Handle(context.Context, pipeline.Turn, pipeline.EventSink) (contract.AgentTurnResult, error) {
	h.cancel()
	return contract.AgentTurnResult{Message: "ignored"}, nil
}

type terminalEmittingHandler struct{}

func (terminalEmittingHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	emit(contract.EventTurnCompleted, map[string]any{"source": "handler"})
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type mutatingPayloadHandler struct{}

func (mutatingPayloadHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	payload := map[string]any{"value": "before"}
	emit(contract.EventSearchStep, payload)
	payload["value"] = "after"
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type mutatingNestedPayloadHandler struct{}

func (mutatingNestedPayloadHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	nested := map[string]any{"value": "before"}
	items := []any{"before"}
	labels := []string{"before"}
	payload := map[string]any{"nested": nested, "items": items, "labels": labels}
	emit(contract.EventSearchStep, payload)
	nested["value"] = "after"
	items[0] = "after"
	labels[0] = "after"
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type mutatingTypedContainerPayloadHandler struct{}

func (mutatingTypedContainerPayloadHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	sliceMaps := []map[string]any{{"value": "before"}}
	stringMap := map[string]string{"value": "before"}
	mapSlices := map[string][]any{"items": []any{"before"}}
	emit(contract.EventSearchStep, map[string]any{
		"slice_maps": sliceMaps,
		"string_map": stringMap,
		"map_slices": mapSlices,
	})
	sliceMaps[0]["value"] = "after"
	stringMap["value"] = "after"
	mapSlices["items"][0] = "after"
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type mutatingRouteParamsHandler struct{}

func (mutatingRouteParamsHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	turn.Route.Params["nested"].(map[string]any)["value"] = "after"
	turn.Route.Params["items"].([]any)[0] = "after"
	return contract.AgentTurnResult{Message: "ok", Route: turn.Route}, nil
}

type traceDataHandler struct {
	data map[string]any
}

func (h traceDataHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	return contract.AgentTurnResult{
		Message: "ok",
		Route:   turn.Route,
		Trace: []contract.TraceItem{
			{Component: "handler", Message: "trace", Data: h.data},
		},
	}, nil
}

type completedErrorHandler struct{}

func (completedErrorHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	return contract.AgentTurnResult{
		Message: "ok",
		Route:   turn.Route,
		Error:   &contract.AgentError{Code: "recoverable", Message: "shown on completed turn"},
	}, nil
}

func assertTerminalEventResult(t *testing.T, event contract.AgentTurnEvent, wantCode string) contract.AgentTurnResult {
	t.Helper()
	result, ok := event.Payload["result"].(contract.AgentTurnResult)
	if !ok {
		t.Fatalf("terminal event payload missing result: %#v", event.Payload)
	}
	if result.Error == nil || result.Error.Code != wantCode {
		t.Fatalf("terminal result error = %#v, want code %s", result.Error, wantCode)
	}
	return result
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
	wantTypes := []string{
		contract.EventRouteStarted,
		contract.EventRouteDecided,
		contract.EventPipelineStarted,
		contract.EventPipelineCompleted,
		contract.EventTurnCompleted,
	}
	if len(events) != len(wantTypes) {
		t.Fatalf("events = %#v", events)
	}
	for i, wantType := range wantTypes {
		if events[i].Type != wantType {
			t.Fatalf("event[%d] type = %s, want %s", i, events[i].Type, wantType)
		}
		wantID := []string{"turn-1-000001", "turn-1-000002", "turn-1-000003", "turn-1-000004", "turn-1-000005"}[i]
		if events[i].EventID != wantID {
			t.Fatalf("event[%d] id = %s, want %s", i, events[i].EventID, wantID)
		}
	}
}

func TestRuntimePreCancelledContextEmitsTurnCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rt := New(RuntimeOptions{
		Router: panicRouter{},
		IDFunc: func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	result, err := rt.Run(ctx, contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if result.Error == nil || result.Error.Code != "turn_cancelled" {
		t.Fatalf("result error = %#v", result.Error)
	}
	if len(events) != 1 || events[0].Type != contract.EventTurnCancelled {
		t.Fatalf("events = %#v", events)
	}
	assertTerminalEventResult(t, events[0], "turn_cancelled")
}

func TestRuntimeHandlerCancelledEmitsTurnCancelled(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, errorHandler{err: context.Canceled})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if result.Error == nil || result.Error.Code != "turn_cancelled" {
		t.Fatalf("result error = %#v", result.Error)
	}
	if events[len(events)-1].Type != contract.EventTurnCancelled {
		t.Fatalf("last event = %s", events[len(events)-1].Type)
	}
	assertTerminalEventResult(t, events[len(events)-1], "turn_cancelled")
	for _, event := range events {
		if event.Type == contract.EventTurnError {
			t.Fatalf("unexpected turn.error event: %#v", events)
		}
	}
}

func TestRuntimeContextCancelledDuringHandlerEmitsTurnCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, cancelContextHandler{cancel: cancel})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	result, err := rt.Run(ctx, contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if result.Error == nil || result.Error.Code != "turn_cancelled" {
		t.Fatalf("result error = %#v", result.Error)
	}
	if events[len(events)-1].Type != contract.EventTurnCancelled {
		t.Fatalf("last event = %s", events[len(events)-1].Type)
	}
	assertTerminalEventResult(t, events[len(events)-1], "turn_cancelled")
}

func TestRuntimeConcurrentHandlerEventsHaveUniqueIncreasingSequences(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, concurrentHandler{count: 25})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var mu sync.Mutex
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	seen := map[uint64]bool{}
	for i, event := range events {
		if seen[event.Sequence] {
			t.Fatalf("duplicate sequence %d in %#v", event.Sequence, events)
		}
		seen[event.Sequence] = true
		if i > 0 && event.Sequence <= events[i-1].Sequence {
			t.Fatalf("events not increasing: %#v", events)
		}
	}
}

func TestRuntimeIgnoresEventsAfterTerminalEvent(t *testing.T) {
	emitCh := make(chan pipeline.EventSink, 1)
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, lateEmitHandler{emit: emitCh})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	emit := <-emitCh
	before := len(events)
	emit(contract.EventSearchStep, map[string]any{"late": true})
	if len(events) != before {
		t.Fatalf("late event was emitted: %#v", events)
	}
}

func TestRuntimeSnapshotsEventPayload(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, mutatingPayloadHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Type == contract.EventSearchStep {
			if event.Payload["value"] != "before" {
				t.Fatalf("payload was not snapshotted: %#v", event.Payload)
			}
			return
		}
	}
	t.Fatalf("missing search step event: %#v", events)
}

func TestRuntimeDeepSnapshotsNestedEventPayload(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, mutatingNestedPayloadHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Type == contract.EventSearchStep {
			if event.Payload["nested"].(map[string]any)["value"] != "before" {
				t.Fatalf("nested map was not snapshotted: %#v", event.Payload)
			}
			if event.Payload["items"].([]any)[0] != "before" {
				t.Fatalf("nested []any was not snapshotted: %#v", event.Payload)
			}
			if event.Payload["labels"].([]string)[0] != "before" {
				t.Fatalf("nested []string was not snapshotted: %#v", event.Payload)
			}
			return
		}
	}
	t.Fatalf("missing search step event: %#v", events)
}

func TestRuntimeDeepSnapshotsTypedContainerPayload(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, mutatingTypedContainerPayloadHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Type == contract.EventSearchStep {
			if event.Payload["slice_maps"].([]map[string]any)[0]["value"] != "before" {
				t.Fatalf("[]map payload was not snapshotted: %#v", event.Payload)
			}
			if event.Payload["string_map"].(map[string]string)["value"] != "before" {
				t.Fatalf("map[string]string payload was not snapshotted: %#v", event.Payload)
			}
			if event.Payload["map_slices"].(map[string][]any)["items"][0] != "before" {
				t.Fatalf("map[string][]any payload was not snapshotted: %#v", event.Payload)
			}
			return
		}
	}
	t.Fatalf("missing search step event: %#v", events)
}

func TestRuntimeDeepSnapshotsRouteParamsInEvents(t *testing.T) {
	route := contract.AgentRoute{
		Kind:  contract.IntentKindQA,
		Name:  contract.IntentNameGeneralQA,
		Query: "hi",
		Params: map[string]any{
			"nested": map[string]any{"value": "before"},
			"items":  []any{"before"},
		},
	}
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, mutatingRouteParamsHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: route},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range events {
		if event.Type == contract.EventRouteDecided {
			gotRoute := event.Payload["route"].(contract.AgentRoute)
			if gotRoute.Params["nested"].(map[string]any)["value"] != "before" || gotRoute.Params["items"].([]any)[0] != "before" {
				t.Fatalf("route params were not snapshotted: %#v", gotRoute.Params)
			}
			return
		}
	}
	t.Fatalf("missing route.decided event: %#v", events)
}

func TestRuntimeDeepSnapshotsResultTraceDataInTerminalEvent(t *testing.T) {
	traceData := map[string]any{"nested": map[string]any{"value": "before"}, "items": []any{"before"}}
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, traceDataHandler{data: traceData})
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
	result.Trace[0].Data["nested"].(map[string]any)["value"] = "after"
	result.Trace[0].Data["items"].([]any)[0] = "after"
	for _, event := range events {
		if event.Type == contract.EventTurnCompleted {
			eventResult := event.Payload["result"].(contract.AgentTurnResult)
			if eventResult.Trace[0].Data["nested"].(map[string]any)["value"] != "before" || eventResult.Trace[0].Data["items"].([]any)[0] != "before" {
				t.Fatalf("result trace data was not snapshotted: %#v", eventResult.Trace[0].Data)
			}
			return
		}
	}
	t.Fatalf("missing turn.completed event: %#v", events)
}

func TestRuntimeQAFallbackReportsHandlerMetadata(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, staticHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Query: "hi"}},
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
	if result.Route.Kind != contract.IntentKindSearch {
		t.Fatalf("route kind = %s", result.Route.Kind)
	}
	var completed contract.AgentTurnEvent
	for _, event := range events {
		if event.Type == contract.EventPipelineCompleted {
			completed = event
			break
		}
	}
	if completed.Type == "" {
		t.Fatalf("missing pipeline.completed in %#v", events)
	}
	if completed.Payload["handler_kind"] != string(contract.IntentKindQA) || completed.Payload["fallback"] != true {
		t.Fatalf("pipeline.completed payload = %#v", completed.Payload)
	}
}

func TestRuntimeQAFallbackAddsResultTrace(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, staticHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Trace) == 0 {
		t.Fatalf("missing fallback trace: %#v", result)
	}
	trace := result.Trace[len(result.Trace)-1]
	if trace.Component != "pipeline" || trace.Message != "fallback handler used" {
		t.Fatalf("trace = %#v", trace)
	}
	if trace.Data["route_kind"] != string(contract.IntentKindSearch) || trace.Data["handler_kind"] != string(contract.IntentKindQA) || trace.Data["fallback"] != true {
		t.Fatalf("trace data = %#v", trace.Data)
	}
}

func TestRuntimeIgnoresHandlerTerminalEvents(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, terminalEmittingHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	_, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err != nil {
		t.Fatal(err)
	}
	var completed, pipelineCompleted int
	for _, event := range events {
		if event.Type == contract.EventTurnCompleted {
			completed++
			if event.Payload["source"] == "handler" {
				t.Fatalf("handler terminal event was emitted: %#v", events)
			}
		}
		if event.Type == contract.EventPipelineCompleted {
			pipelineCompleted++
		}
	}
	if completed != 1 || pipelineCompleted != 1 {
		t.Fatalf("events = %#v", events)
	}
	if events[len(events)-1].Type != contract.EventTurnCompleted {
		t.Fatalf("last event = %s", events[len(events)-1].Type)
	}
}

func TestRuntimeNilRouterReturnsStructuredError(t *testing.T) {
	rt := New(RuntimeOptions{
		IDFunc: func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if result.Error == nil || result.Error.Code != "runtime_router_missing" {
		t.Fatalf("result error = %#v", result.Error)
	}
	if len(events) != 2 || events[0].Type != contract.EventRouteStarted || events[1].Type != contract.EventTurnError {
		t.Fatalf("events = %#v", events)
	}
	assertTerminalEventResult(t, events[1], "runtime_router_missing")
}

func TestRuntimeNilRegistryAndMissingHandlerReturnStructuredError(t *testing.T) {
	tests := []struct {
		name     string
		registry *pipeline.Registry
		route    contract.AgentRoute
	}{
		{
			name:     "nil registry",
			registry: nil,
			route:    contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"},
		},
		{
			name:     "missing handler",
			registry: pipeline.NewRegistry(),
			route:    contract.AgentRoute{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Query: "hi"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := New(RuntimeOptions{
				Router:   staticRouter{route: tt.route},
				Registry: tt.registry,
				IDFunc:   func(prefix string) string { return prefix + "-1" },
			})
			var events []contract.AgentTurnEvent
			result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
				events = append(events, event)
			})
			if err == nil {
				t.Fatal("expected error")
			}
			if result.Error == nil || result.Error.Code != "pipeline_missing" {
				t.Fatalf("result error = %#v", result.Error)
			}
			if events[len(events)-1].Type != contract.EventTurnError {
				t.Fatalf("last event = %s", events[len(events)-1].Type)
			}
			assertTerminalEventResult(t, events[len(events)-1], "pipeline_missing")
		})
	}
}

func TestRuntimeHandlerErrorReturnsPipelineError(t *testing.T) {
	handlerErr := errors.New("boom")
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, errorHandler{err: handlerErr})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	var events []contract.AgentTurnEvent
	result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, func(event contract.AgentTurnEvent) {
		events = append(events, event)
	})
	if !errors.Is(err, handlerErr) {
		t.Fatalf("err = %v, want %v", err, handlerErr)
	}
	if result.Error == nil || result.Error.Code != "pipeline_error" {
		t.Fatalf("result error = %#v", result.Error)
	}
	if events[len(events)-1].Type != contract.EventTurnError {
		t.Fatalf("last event = %s", events[len(events)-1].Type)
	}
	assertTerminalEventResult(t, events[len(events)-1], "pipeline_error")
}

func TestRuntimeNilEmitDoesNotPanic(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, staticHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	result, err := rt.Run(context.Background(), contract.AgentTurnRequest{Message: "hi"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.ProtocolVersion != contract.ProtocolVersionV2 || result.TurnID != "turn-1" {
		t.Fatalf("result = %#v", result)
	}
}

func TestRuntimeSuccessfulHandlerPreservesStructuredCompletedError(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, completedErrorHandler{})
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
	if result.Error == nil || result.Error.Code != "recoverable" {
		t.Fatalf("result error = %#v", result.Error)
	}
	completed := events[len(events)-1]
	eventResult := completed.Payload["result"].(contract.AgentTurnResult)
	if eventResult.Error == nil || eventResult.Error.Code != "recoverable" {
		t.Fatalf("event result error = %#v", eventResult.Error)
	}
}

func TestRuntimeNilContextDefaultsToBackground(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, staticHandler{})
	rt := New(RuntimeOptions{
		Router:   staticRouter{route: contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "hi"}},
		Registry: reg,
		IDFunc:   func(prefix string) string { return prefix + "-1" },
	})
	result, err := rt.Run(nil, contract.AgentTurnRequest{Message: "hi"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.TurnID != "turn-1" || result.Error != nil {
		t.Fatalf("result = %#v", result)
	}
}

func TestRegistryRegisterNilReceiverDoesNotPanic(t *testing.T) {
	var reg *pipeline.Registry
	reg.Register(contract.IntentKindQA, staticHandler{})
}

func TestRegistryConcurrentRegisterResolve(t *testing.T) {
	reg := pipeline.NewRegistry()
	reg.Register(contract.IntentKindQA, staticHandler{})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			reg.Register(contract.IntentKindQA, staticHandler{})
		}()
		go func() {
			defer wg.Done()
			if _, _, _, err := reg.Resolve(contract.IntentKindSearch); err != nil {
				t.Errorf("resolve: %v", err)
			}
		}()
	}
	wg.Wait()
}
