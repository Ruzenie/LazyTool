package httpapi

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Handlers interface {
	AgentTurnRunner
	AutomationBackend
	DevicesBackend
	ProcessBackend
	TasksBackend
	ToolsBackend

	GetAgentConfig(http.ResponseWriter, *http.Request)
	UpdateAgentConfig(http.ResponseWriter, *http.Request)
	AgentChat(http.ResponseWriter, *http.Request)
	AgentSearchStream(http.ResponseWriter, *http.Request)
	CreateResearchRun(http.ResponseWriter, *http.Request)
	GetResearchRun(http.ResponseWriter, *http.Request)
	StreamResearchRunEvents(http.ResponseWriter, *http.Request)
	CancelResearchRun(http.ResponseWriter, *http.Request)
	RetryResearchSynthesis(http.ResponseWriter, *http.Request)
	ListSearchSources(http.ResponseWriter, *http.Request)
	GetSearchConfig(http.ResponseWriter, *http.Request)
	UpdateSearchConfig(http.ResponseWriter, *http.Request)
	CreateSearchSource(http.ResponseWriter, *http.Request)
	UpdateSearchSource(http.ResponseWriter, *http.Request)
	DeleteSearchSource(http.ResponseWriter, *http.Request)
	IndexSearchSource(http.ResponseWriter, *http.Request)
	SearchStatus(http.ResponseWriter, *http.Request)
	SearchQuery(http.ResponseWriter, *http.Request)
	SearchAnswer(http.ResponseWriter, *http.Request)
	SearchFeedback(http.ResponseWriter, *http.Request)
	AgentSessionsBackend
	ProvidersBackend
	HandleWebSocket(http.ResponseWriter, *http.Request)
	AgentCatalogBackend
	ListDiscussionSessions(http.ResponseWriter, *http.Request)
	StartDiscussion(http.ResponseWriter, *http.Request)
	StreamDiscussion(http.ResponseWriter, *http.Request)
	CreateDiscussionArtifact(http.ResponseWriter, *http.Request)
	GetDiscussionSession(http.ResponseWriter, *http.Request)
	DeleteDiscussionSession(http.ResponseWriter, *http.Request)
	PostDiscussionMessage(http.ResponseWriter, *http.Request)
	PostDiscussionStageAction(http.ResponseWriter, *http.Request)
	StreamDiscussionSession(http.ResponseWriter, *http.Request)
}

func NewRouter(h Handlers) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/api/devices", ListDevicesHandler(h))
	r.Get("/api/devices/{id}", GetDeviceHandler(h))
	r.Get("/api/agent/config", h.GetAgentConfig)
	r.Put("/api/agent/config", h.UpdateAgentConfig)
	r.Post("/api/agent/chat", h.AgentChat)
	r.Post("/api/agent/search-stream", h.AgentSearchStream)
	r.Post("/api/agent/turns/stream", AgentTurnStreamHandler(h))
	r.Post("/api/research/runs", h.CreateResearchRun)
	r.Get("/api/research/runs/{id}", h.GetResearchRun)
	r.Get("/api/research/runs/{id}/events", h.StreamResearchRunEvents)
	r.Post("/api/research/runs/{id}/cancel", h.CancelResearchRun)
	r.Post("/api/research/runs/{id}/retry-synthesis", h.RetryResearchSynthesis)
	r.Get("/api/search/sources", h.ListSearchSources)
	r.Get("/api/search/config", h.GetSearchConfig)
	r.Put("/api/search/config", h.UpdateSearchConfig)
	r.Post("/api/search/sources", h.CreateSearchSource)
	r.Patch("/api/search/sources/{id}", h.UpdateSearchSource)
	r.Delete("/api/search/sources/{id}", h.DeleteSearchSource)
	r.Post("/api/search/index", h.IndexSearchSource)
	r.Get("/api/search/status", h.SearchStatus)
	r.Post("/api/search/query", h.SearchQuery)
	r.Post("/api/search/answer", h.SearchAnswer)
	r.Post("/api/search/feedback", h.SearchFeedback)
	r.Get("/api/agent-commands", ListAgentCommandsHandler())
	r.Get("/api/agent-sessions", ListAgentSessionsHandler(h))
	r.Post("/api/agent-sessions", StartAgentSessionHandler(h))
	r.Post("/api/agent-sessions/stop-all", StopAllAgentSessionsHandler(h))
	r.Post("/api/agent-sessions/clear-ended", ClearEndedAgentSessionsHandler(h))
	r.Get("/api/agent-sessions/{id}", GetAgentSessionHandler(h))
	r.Delete("/api/agent-sessions/{id}", RemoveAgentSessionHandler(h))
	r.Post("/api/agent-sessions/{id}/input", SendAgentSessionInputHandler(h))
	r.Post("/api/agent-sessions/{id}/stop", StopAgentSessionHandler(h))
	r.Get("/api/tasks", ListTasksHandler(h))
	r.Post("/api/tasks", CreateTaskHandler(h))
	r.Delete("/api/tasks/{id}", DeleteTaskHandler(h))
	r.Post("/api/automation/preview", CreateAutomationPreviewHandler(h))
	r.Post("/api/automation/execute", ExecuteAutomationHandler(h))
	r.Get("/api/automation/permissions", ListAutomationPermissionsHandler(h))
	r.Get("/api/automation/audit", ListAutomationAuditHandler(h))
	r.Get("/api/tools", ListToolsHandler(h))
	r.Get("/api/tools/audit", ListToolAuditHandler(h))
	r.Get("/api/tools/{name}", GetToolHandler(h))
	r.Post("/api/tools/preview", PreviewToolHandler(h))
	r.Post("/api/tools/execute", ExecuteToolHandler(h))
	r.Post("/api/process/{pid}/kill", KillProcessHandler(h))
	r.Get("/api/provider-protocols", ListProviderProtocolsHandler())
	r.Get("/api/providers", ListProvidersHandler(h))
	r.Post("/api/providers", CreateProviderHandler(h))
	r.Post("/api/providers/probe-models", ProbeProviderModelsHandler(h))
	r.Put("/api/providers/{name}", UpsertProviderHandler(h))
	r.Delete("/api/providers/{name}", DeleteProviderHandler(h))
	r.Get("/api/providers/{name}/models", ListModelsHandler(h))
	r.Get("/ws", h.HandleWebSocket)
	r.Get("/api/system-agents", ListSystemAgentsHandler())
	r.Get("/api/agents", ListAgentsHandler(h))
	r.Patch("/api/agents/{id}/enabled", SetAgentEnabledHandler(h))
	r.Post("/api/custom-agents", CreateCustomAgentHandler(h))
	r.Put("/api/custom-agents/{id}", UpdateCustomAgentHandler(h))
	r.Delete("/api/custom-agents/{id}", DeleteCustomAgentHandler(h))
	r.Get("/api/discussion-presets", ListDiscussionPresetsHandler())
	r.Get("/api/discussions", h.ListDiscussionSessions)
	r.Post("/api/discussions", h.StartDiscussion)
	r.Post("/api/discussions/stream", h.StreamDiscussion)
	r.Post("/api/discussions/artifacts", h.CreateDiscussionArtifact)
	r.Get("/api/discussions/{id}", h.GetDiscussionSession)
	r.Delete("/api/discussions/{id}", h.DeleteDiscussionSession)
	r.Post("/api/discussions/{id}/messages", h.PostDiscussionMessage)
	r.Post("/api/discussions/{id}/stage-actions", h.PostDiscussionStageAction)
	r.Post("/api/discussions/{id}/stream", h.StreamDiscussionSession)

	return r
}
