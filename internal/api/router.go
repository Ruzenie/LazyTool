package api

import (
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

type Server struct {
	store         *core.Store
	bus           *core.EventBus
	execMgr       *executors.Manager
	hub           *WSHub
	discussionCfg DiscussionCfg
	llmClient     discussion.LLMClient
	cfg           *config.Config
	cfgPath       string
	cfgMu         sync.RWMutex
}

type DiscussionCfg struct {
	MaxRounds        int
	MaxTokensPerTurn int
	ConsensusThresh  float64
}

func NewServer(store *core.Store, bus *core.EventBus, execMgr *executors.Manager, dcfg DiscussionCfg, cfg *config.Config, cfgPath string, llm discussion.LLMClient) *Server {
	s := &Server{
		store:         store,
		bus:           bus,
		execMgr:       execMgr,
		hub:           NewWSHub(),
		discussionCfg: dcfg,
		cfg:           cfg,
		cfgPath:       cfgPath,
		llmClient:     llm,
	}
	go s.hub.Run()
	go s.forwardEvents()
	return s
}

func (s *Server) Router() *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/api/devices", s.ListDevices)
	r.Get("/api/devices/{id}", s.GetDevice)
	r.Get("/api/agent/config", s.GetAgentConfig)
	r.Put("/api/agent/config", s.UpdateAgentConfig)
	r.Post("/api/agent/chat", s.AgentChat)
	r.Get("/api/tasks", s.ListTasks)
	r.Post("/api/tasks", s.CreateTask)
	r.Post("/api/process/{pid}/kill", s.KillProcess)
	r.Get("/api/provider-protocols", s.ListProviderProtocols)
	r.Get("/api/providers", s.ListProviders)
	r.Post("/api/providers", s.CreateProvider)
	r.Post("/api/providers/probe-models", s.ProbeProviderModels)
	r.Put("/api/providers/{name}", s.UpsertProvider)
	r.Delete("/api/providers/{name}", s.DeleteProvider)
	r.Get("/api/providers/{name}/models", s.ListModels)
	r.Get("/ws", s.HandleWebSocket)
	r.Post("/api/discussions", s.StartDiscussion)
	r.Post("/api/discussions/stream", s.StreamDiscussion)

	return r
}

func (s *Server) forwardEvents() {
	ch := s.bus.Subscribe("device.update")
	taskCh := s.bus.Subscribe("task.completed")
	for {
		select {
		case ev := <-ch:
			s.hub.Broadcast(WSMessage{Type: "device.update", Data: ev.Payload})
		case ev := <-taskCh:
			s.hub.Broadcast(WSMessage{Type: "task.completed", Data: ev.Payload})
		}
	}
}
