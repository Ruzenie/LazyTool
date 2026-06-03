package pipeline

import (
	"context"
	"fmt"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

type EventSink func(eventType string, payload map[string]any)

type Turn struct {
	Request contract.AgentTurnRequest
	Route   contract.AgentRoute
}

type Handler interface {
	Handle(context.Context, Turn, EventSink) (contract.AgentTurnResult, error)
}

type Registry struct {
	handlers map[contract.IntentKind]Handler
}

func NewRegistry() *Registry {
	return &Registry{handlers: map[contract.IntentKind]Handler{}}
}

func (r *Registry) Register(kind contract.IntentKind, handler Handler) {
	if r.handlers == nil {
		r.handlers = map[contract.IntentKind]Handler{}
	}
	r.handlers[kind] = handler
}

func (r *Registry) Handler(kind contract.IntentKind) (Handler, error) {
	if r == nil {
		return nil, fmt.Errorf("pipeline registry is nil")
	}
	if handler, ok := r.handlers[kind]; ok && handler != nil {
		return handler, nil
	}
	if handler, ok := r.handlers[contract.IntentKindQA]; ok && handler != nil {
		return handler, nil
	}
	return nil, fmt.Errorf("no handler for kind=%s", kind)
}
