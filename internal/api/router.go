package api

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agentcatalog"
	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/agentruntime"
	"github.com/ruzenie/lazy-tool/internal/appserver/httpapi"
	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/executors"
	"github.com/ruzenie/lazy-tool/internal/outputcapture"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
	"github.com/ruzenie/lazy-tool/internal/results"
	"github.com/ruzenie/lazy-tool/internal/search"
	"github.com/ruzenie/lazy-tool/internal/skills"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type Server struct {
	store                        *core.Store
	bus                          *core.EventBus
	execMgr                      *executors.Manager
	hub                          *WSHub
	discussionCfg                DiscussionCfg
	discussionSessions           *discussion.SessionStore
	llmClient                    discussion.LLMClient
	cfg                          *config.Config
	cfgPath                      string
	cfgMu                        sync.RWMutex
	automationBridge             *automation.Bridge
	screenCaptureAdapter         *automation.ScreenCaptureAdapter
	outputCapture                *outputcapture.Service
	toolService                  *tools.Service
	agentSessions                *agenthost.Manager
	agentCatalog                 *agentcatalog.Store
	assetStore                   *assets.Store
	assetService                 *assets.Service
	resultsStore                 *results.Store
	searchStore                  *search.Store
	researchRuns                 *ResearchRunStore
	research                     researchCaches
	researchRunner               func(context.Context, string, researchrun.CreateRequest)
	researchProvider             webSearchProvider
	researchFetcher              webFetcherClient
	researchRenderer             browserRenderClient
	localFileSearchProvider      search.LocalFileSearchProvider
	workflowRun                  workflowRunState
	disableWorkflowRunAsync      bool
	disableWorkflowCronScheduler bool
	cancel                       context.CancelFunc

	// runCancels maps an active discussion runID to its cancel func so pause can
	// actually stop the in-flight background run (and its LLM calls).
	runCancelMu sync.Mutex
	runCancels  map[string]context.CancelFunc

	device deviceCache

	// agentRuntimeOnce guards lazy construction of the unified agent runtime so the
	// router, pipeline registry, and handlers are built once and reused across
	// turns instead of being rebuilt on every RunAgentTurn call.
	agentRuntimeOnce sync.Once
	agentRuntime     *agentruntime.Runtime

	// skillStore is the layered skill registry, initialised in NewServer.
	skillStore *skills.Store
}

type DiscussionCfg struct {
	MaxRounds        int
	MaxTokensPerTurn int
	ConsensusThresh  float64
}

var testAutomationDirectoryCounter uint64

// Deps groups the cross-cutting dependencies needed to construct a Server.
// New code should prefer NewServerWithDeps(Deps{...}) over the positional
// NewServer shim so that adding a future dependency does not churn every caller.
type Deps struct {
	Store      *core.Store
	Bus        *core.EventBus
	ExecMgr    *executors.Manager
	Discussion DiscussionCfg
	Cfg        *config.Config
	CfgPath    string
	LLMClient  discussion.LLMClient
}

// NewServer is the backward-compatible positional constructor. It delegates to
// NewServerWithDeps; prefer the latter for new call sites.
func NewServer(store *core.Store, bus *core.EventBus, execMgr *executors.Manager, dcfg DiscussionCfg, cfg *config.Config, cfgPath string, llm discussion.LLMClient) *Server {
	return NewServerWithDeps(Deps{
		Store:      store,
		Bus:        bus,
		ExecMgr:    execMgr,
		Discussion: dcfg,
		Cfg:        cfg,
		CfgPath:    cfgPath,
		LLMClient:  llm,
	})
}

func NewServerWithDeps(d Deps) *Server {
	store, bus, execMgr, dcfg, cfg, cfgPath, llm :=
		d.Store, d.Bus, d.ExecMgr, d.Discussion, d.Cfg, d.CfgPath, d.LLMClient
	if bus == nil {
		bus = core.NewEventBus()
	}
	automationDir := userAutomationDirectory()
	discussionStore, err := discussion.NewPersistentSessionStore(filepath.Join(automationDir, "discussion_sessions.json"))
	if err != nil {
		log.Printf("[server] discussion sessions will not persist (in-memory fallback): %v", err)
		discussionStore = discussion.NewSessionStore()
	}
	var searchStore *search.Store
	var assetStore *assets.Store
	var assetService *assets.Service
	var resultsStore *results.Store
	var outputCapture *outputcapture.Service
	researchRuns := NewResearchRunStore()
	if cfg != nil && strings.TrimSpace(cfg.Server.DataDir) != "" {
		if store, err := search.NewStore(filepath.Join(cfg.Server.DataDir, "search.db")); err != nil {
			log.Printf("[server] search index unavailable (search.NewStore failed): %v", err)
		} else {
			searchStore = store
		}
		if store, err := assets.NewStore(filepath.Join(cfg.Server.DataDir, "assets.db")); err != nil {
			log.Printf("[server] asset store unavailable (assets.NewStore failed): %v", err)
		} else {
			assetStore = store
			assetService = assets.NewService(store, assets.Options{DataDir: cfg.Server.DataDir})
		}
		if store, err := results.NewStore(filepath.Join(cfg.Server.DataDir, "results.db")); err != nil {
			log.Printf("[server] result store unavailable (results.NewStore failed): %v", err)
		} else {
			resultsStore = store
		}
		outputCapture = outputcapture.NewService(outputcapture.Options{
			Assets:  assetService,
			Results: resultsStore,
		})
		if store, err := NewPersistentResearchRunStore(filepath.Join(cfg.Server.DataDir, "research_runs.json")); err == nil {
			researchRuns = store
		} else {
			log.Printf("[server] research runs will not persist (in-memory fallback): %v", err)
		}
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
		assetStore:         assetStore,
		assetService:       assetService,
		resultsStore:       resultsStore,
		searchStore:        searchStore,
		researchRuns:       researchRuns,
		outputCapture:      outputCapture,
		research: researchCaches{
			fetch:       NewResearchTTLCache(5 * time.Minute),
			openAIWeb:   newOpenAIWebSearchCapabilityCache(time.Hour, 5*time.Minute),
			deepSeekWeb: newOpenAIWebSearchCapabilityCache(time.Hour, 5*time.Minute),
		},
		researchRenderer: defaultBrowserRenderer(),
		runCancels:       map[string]context.CancelFunc{},
	}
	s.agentCatalog = agentcatalog.NewStore(automationDir)
	s.skillStore = skills.NewStore(filepath.Join(automationDir, "skills"))
	automationStore := automation.NewStore(automationDir)
	commandAdapter := automation.NewCommandAdapter(automation.OSCommandRunner{})
	devTaskAdapter := automation.NewDevTaskAdapter(s)
	processKillAdapter := automation.NewProcessKillAdapter(s)
	permissionChecker := automation.NewMacPermissionChecker()
	screenCaptureCallbacks := automation.NewScreenCaptureCallbackManager()
	serverPort := 8080
	if cfg != nil && cfg.Server.Port > 0 {
		serverPort = cfg.Server.Port
	}
	screenCaptureBaseURL := fmt.Sprintf("http://127.0.0.1:%d", serverPort)
	s.screenCaptureAdapter = automation.NewScreenCaptureAdapter(
		"",
		screenCaptureBaseURL,
		screenCaptureCallbacks,
		s.outputCapture,
	)
	uiActionAdapter := automation.NewUIActionAdapter(s)
	s.automationBridge = automation.NewBridge(
		automationStore,
		permissionChecker,
		map[string]automation.Adapter{
			"macos.open_app":               commandAdapter,
			"macos.read_frontmost_context": commandAdapter,
			"browser.open_url":             commandAdapter,
			"lark.open_search":             commandAdapter,
			"shortcut.run":                 commandAdapter,
			"process.kill":                 processKillAdapter,
			"dev.run_cli_task":             devTaskAdapter,
			"macos.ocr":                    s.screenCaptureAdapter,
			"ui.navigate_to":               uiActionAdapter,
			"ui.workflow.create":           uiActionAdapter,
			"ui.workflow.run":              uiActionAdapter,
			"ui.rule.create":               uiActionAdapter,
			"ui.rule.toggle":               uiActionAdapter,
			"ui.settings.add_provider":     uiActionAdapter,
			"ui.settings.navigate":         uiActionAdapter,
			"ui.asset.delete":              uiActionAdapter,
			"ui.asset.reindex":             uiActionAdapter,
		},
	)
	toolRegistry := tools.NewRegistry()
	if err := tools.RegisterDefaults(toolRegistry, tools.DefaultExecutors{
		Command:     tools.AutomationAdapterExecutor{Adapter: commandAdapter},
		DevTask:     tools.AutomationAdapterExecutor{Adapter: devTaskAdapter},
		LocalSearch: serverLocalSearchProvider{s: s},
		WebResearch: serverWebResearchProvider{s: s},
		AssetPlans:  serverAssetPlanProvider{s: s},
	}); err != nil {
		// Degrade rather than crash the whole server: tools that did register stay
		// usable, and the failure is surfaced in logs instead of taking down the app.
		log.Printf("[server] tool registration incomplete, continuing with partial tool set: %v", err)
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
	if !s.disableWorkflowCronScheduler {
		go s.runWorkflowCronScheduler(ctx)
	}
	return s
}

func (s *Server) Router() *chi.Mux {
	return httpapi.NewRouter(s)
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
