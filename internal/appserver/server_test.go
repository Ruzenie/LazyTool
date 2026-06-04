package appserver

import (
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

func TestNewCreatesRouterWithCriticalAgentRoute(t *testing.T) {
	server := New(Options{
		Bus:             core.NewEventBus(),
		ExecutorManager: executors.NewManager(),
		Config:          &config.Config{},
	})
	if server == nil {
		t.Fatal("server is nil")
	}
	router, ok := server.Router().(chi.Routes)
	if !ok {
		t.Fatalf("router does not expose chi routes: %T", server.Router())
	}
	rctx := chi.NewRouteContext()
	if !router.Match(rctx, "POST", "/api/agent/turns/stream") {
		t.Fatal("missing POST /api/agent/turns/stream")
	}
}
