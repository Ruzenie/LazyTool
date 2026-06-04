package api

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/search"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type Server struct {
	store                   *core.Store
	bus                     *core.EventBus
	execMgr                 *executors.Manager
	hub                     *WSHub
	discussionCfg           DiscussionCfg
	discussionSessions      *discussion.SessionStore
	llmClient               discussion.LLMClient
	cfg                     *config.Config
	cfgPath                 string
	cfgMu                   sync.RWMutex
	automationBridge        *automation.Bridge
	toolService             *tools.Service
	agentSessions           *agenthost.Manager
	agentCatalog            *AgentCatalogStore
	searchStore             *search.Store
	researchRuns            *ResearchRunStore
	researchCache           *ResearchTTLCache
	researchCacheMu         sync.Mutex
	researchRunner          func(context.Context, string, ResearchRunCreateRequest)
	researchProvider        webSearchProvider
	researchFetcher         webFetcherClient
	researchRenderer        browserRenderClient
	localFileSearchProvider search.LocalFileSearchProvider
	cancel                  context.CancelFunc

	// runCancels maps an active discussion runID to its cancel func so pause can
	// actually stop the in-flight background run (and its LLM calls).
	runCancelMu sync.Mutex
	runCancels  map[string]context.CancelFunc

	deviceCacheMu   sync.Mutex
	deviceCacheTime time.Time
	deviceCacheVal  string
}

type DiscussionCfg struct {
	MaxRounds        int
	MaxTokensPerTurn int
	ConsensusThresh  float64
}

var testAutomationDirectoryCounter uint64

func NewServer(store *core.Store, bus *core.EventBus, execMgr *executors.Manager, dcfg DiscussionCfg, cfg *config.Config, cfgPath string, llm discussion.LLMClient) *Server {
	if bus == nil {
		bus = core.NewEventBus()
	}
	automationDir := userAutomationDirectory()
	discussionStore, err := discussion.NewPersistentSessionStore(filepath.Join(automationDir, "discussion_sessions.json"))
	if err != nil {
		discussionStore = discussion.NewSessionStore()
	}
	var searchStore *search.Store
	if cfg != nil && strings.TrimSpace(cfg.Server.DataDir) != "" {
		searchStore, _ = search.NewStore(filepath.Join(cfg.Server.DataDir, "search.db"))
	}
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		store:              store,
		bus:                bus,
		execMgr:            execMgr,
		hub:                NewWSHub(),
		discussionCfg:      dcfg,
		cfg:                cfg,
		cfgPath:            cfgPath,
		llmClient:          llm,
		cancel:             cancel,
		discussionSessions: discussionStore,
		searchStore:        searchStore,
		researchRuns:       NewResearchRunStore(),
		researchCache:      NewResearchTTLCache(5 * time.Minute),
		researchRenderer:   defaultBrowserRenderer(),
		runCancels:         map[string]context.CancelFunc{},
	}
	s.agentCatalog = NewAgentCatalogStore(automationDir)
	automationStore := automation.NewStore(automationDir)
	commandAdapter := automation.NewCommandAdapter(automation.OSCommandRunner{})
	devTaskAdapter := automation.NewDevTaskAdapter(s)
	permissionChecker := automation.NewMacPermissionChecker()
	s.automationBridge = automation.NewBridge(
		automationStore,
		permissionChecker,
		map[string]automation.Adapter{
			"macos.open_app":               commandAdapter,
			"macos.read_frontmost_context": commandAdapter,
			"browser.open_url":             commandAdapter,
			"lark.open_search":             commandAdapter,
			"shortcut.run":                 commandAdapter,
			"dev.run_cli_task":             devTaskAdapter,
		},
	)
	toolRegistry := tools.NewRegistry()
	if err := tools.RegisterDefaults(toolRegistry, tools.DefaultExecutors{
		Command: tools.AutomationAdapterExecutor{Adapter: commandAdapter},
		DevTask: tools.AutomationAdapterExecutor{Adapter: devTaskAdapter},
	}); err != nil {
		panic(err)
	}
	s.toolService = tools.NewService(toolRegistry, automationStore, permissionChecker)
	s.agentSessions = agenthost.NewManager(agenthost.Options{
		OnEvent: s.forwardAgentSessionEvent,
	})
	if s.cfg != nil {
		s.cfgMu.Lock()
		if changed, err := s.ensureAgentDefaultFromProvidersLocked(); err == nil && changed {
			s.rebuildLLMClientLocked()
		}
		s.cfgMu.Unlock()
	}
	go s.forwardEvents(ctx)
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
	r.Post("/api/agent/search-stream", s.AgentSearchStream)
	r.Post("/api/agent/turns/stream", s.AgentTurnStream)
	r.Post("/api/research/runs", s.CreateResearchRun)
	r.Get("/api/research/runs/{id}", s.GetResearchRun)
	r.Get("/api/research/runs/{id}/events", s.StreamResearchRunEvents)
	r.Post("/api/research/runs/{id}/cancel", s.CancelResearchRun)
	r.Post("/api/research/runs/{id}/retry-synthesis", s.RetryResearchSynthesis)
	r.Get("/api/search/sources", s.ListSearchSources)
	r.Get("/api/search/config", s.GetSearchConfig)
	r.Put("/api/search/config", s.UpdateSearchConfig)
	r.Post("/api/search/sources", s.CreateSearchSource)
	r.Patch("/api/search/sources/{id}", s.UpdateSearchSource)
	r.Delete("/api/search/sources/{id}", s.DeleteSearchSource)
	r.Post("/api/search/index", s.IndexSearchSource)
	r.Get("/api/search/status", s.SearchStatus)
	r.Post("/api/search/query", s.SearchQuery)
	r.Post("/api/search/answer", s.SearchAnswer)
	r.Post("/api/search/feedback", s.SearchFeedback)
	r.Get("/api/agent-commands", s.ListAgentCommands)
	r.Get("/api/agent-sessions", s.ListAgentSessions)
	r.Post("/api/agent-sessions", s.StartAgentSession)
	r.Post("/api/agent-sessions/stop-all", s.StopAllAgentSessions)
	r.Post("/api/agent-sessions/clear-ended", s.ClearEndedAgentSessions)
	r.Get("/api/agent-sessions/{id}", s.GetAgentSession)
	r.Delete("/api/agent-sessions/{id}", s.RemoveAgentSession)
	r.Post("/api/agent-sessions/{id}/input", s.SendAgentSessionInput)
	r.Post("/api/agent-sessions/{id}/stop", s.StopAgentSession)
	r.Get("/api/tasks", s.ListTasks)
	r.Post("/api/tasks", s.CreateTask)
	r.Delete("/api/tasks/{id}", s.DeleteTask)
	r.Post("/api/automation/preview", s.CreateAutomationPreview)
	r.Post("/api/automation/execute", s.ExecuteAutomation)
	r.Get("/api/automation/permissions", s.ListAutomationPermissions)
	r.Get("/api/automation/audit", s.ListAutomationAudit)
	r.Get("/api/tools", s.ListTools)
	r.Get("/api/tools/audit", s.ListToolAudit)
	r.Get("/api/tools/{name}", s.GetTool)
	r.Post("/api/tools/preview", s.PreviewTool)
	r.Post("/api/tools/execute", s.ExecuteTool)
	r.Post("/api/process/{pid}/kill", s.KillProcess)
	r.Get("/api/provider-protocols", s.ListProviderProtocols)
	r.Get("/api/providers", s.ListProviders)
	r.Post("/api/providers", s.CreateProvider)
	r.Post("/api/providers/probe-models", s.ProbeProviderModels)
	r.Put("/api/providers/{name}", s.UpsertProvider)
	r.Delete("/api/providers/{name}", s.DeleteProvider)
	r.Get("/api/providers/{name}/models", s.ListModels)
	r.Get("/ws", s.HandleWebSocket)
	r.Get("/api/system-agents", s.ListSystemAgents)
	r.Get("/api/agents", s.ListAgents)
	r.Patch("/api/agents/{id}/enabled", s.SetAgentEnabled)
	r.Post("/api/custom-agents", s.CreateCustomAgent)
	r.Put("/api/custom-agents/{id}", s.UpdateCustomAgent)
	r.Delete("/api/custom-agents/{id}", s.DeleteCustomAgent)
	r.Get("/api/discussion-presets", s.ListDiscussionPresets)
	r.Get("/api/discussions", s.ListDiscussionSessions)
	r.Post("/api/discussions", s.StartDiscussion)
	r.Post("/api/discussions/stream", s.StreamDiscussion)
	r.Post("/api/discussions/artifacts", s.CreateDiscussionArtifact)
	r.Get("/api/discussions/{id}", s.GetDiscussionSession)
	r.Delete("/api/discussions/{id}", s.DeleteDiscussionSession)
	r.Post("/api/discussions/{id}/messages", s.PostDiscussionMessage)
	r.Post("/api/discussions/{id}/stage-actions", s.PostDiscussionStageAction)
	r.Post("/api/discussions/{id}/stream", s.StreamDiscussionSession)

	return r
}

func userAutomationDirectory() string {
	if value := strings.TrimSpace(os.Getenv("LAZYTOOL_APP_SUPPORT_DIR")); value != "" {
		return value
	}
	if strings.HasSuffix(filepath.Base(os.Args[0]), ".test") {
		n := atomic.AddUint64(&testAutomationDirectoryCounter, 1)
		return filepath.Join(os.TempDir(), "LazyTool-tests", filepath.Base(os.Args[0]), "server-"+strconv.FormatUint(n, 10))
	}
	home, err := os.UserHomeDir()
	if err == nil {
		return filepath.Join(home, "Library", "Application Support", "LazyTool")
	}
	configDir, err := os.UserConfigDir()
	if err == nil {
		return filepath.Join(configDir, "LazyTool")
	}
	return filepath.Join(os.TempDir(), "LazyTool")
}

func (s *Server) forwardEvents(ctx context.Context) {
	ch := s.bus.Subscribe("device.update")
	taskCh := s.bus.Subscribe("task.completed")
	defer s.bus.Unsubscribe("device.update", ch)
	defer s.bus.Unsubscribe("task.completed", taskCh)
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			s.hub.Broadcast(WSMessage{Type: "device.update", Data: ev.Payload})
		case ev := <-taskCh:
			s.hub.Broadcast(WSMessage{Type: "task.completed", Data: ev.Payload})
		}
	}
}
