package pipeline

import (
	"context"
	"fmt"
	"sync"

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
	mu       sync.RWMutex
	handlers map[contract.IntentKind]Handler
}

func NewRegistry() *Registry {
	return &Registry{handlers: map[contract.IntentKind]Handler{}}
}

func (r *Registry) Register(kind contract.IntentKind, handler Handler) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.handlers == nil {
		r.handlers = map[contract.IntentKind]Handler{}
	}
	r.handlers[kind] = handler
}

func (r *Registry) Handler(kind contract.IntentKind) (Handler, error) {
	handler, _, _, err := r.Resolve(kind)
	return handler, err
}

func (r *Registry) Resolve(kind contract.IntentKind) (Handler, contract.IntentKind, bool, error) {
	if r == nil {
		return nil, "", false, fmt.Errorf("pipeline registry is nil")
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if handler, ok := r.handlers[kind]; ok && handler != nil {
		return handler, kind, false, nil
	}
	if handler, ok := r.handlers[contract.IntentKindQA]; ok && handler != nil {
		return handler, contract.IntentKindQA, kind != contract.IntentKindQA, nil
	}
	return nil, "", false, fmt.Errorf("no handler for kind=%s", kind)
}
