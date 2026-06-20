package httpapi

import (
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
	WorkflowBackend

	AgentConfigBackend
	AgentBackend
	LogsBackend
	ResearchBackend
	ResearchAdminBackend
	SearchAdminBackend
	MediaConfigBackend
	SearchBackend
	AgentSessionsBackend
	ProvidersBackend
	WebSocketBackend
	AgentCatalogBackend
	DiscussionSessionsBackend
	DiscussionBackend
	EventStreamBackend
}

func NewRouter(h Handlers) *chi.Mux {
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.Get("/api/devices", ListDevicesHandler(h))
	r.Get("/api/devices/{id}", GetDeviceHandler(h))
	r.Get("/api/agent/config", GetAgentConfigHandler(h))
	r.Put("/api/agent/config", UpdateAgentConfigHandler(h))
	r.Post("/api/agent/chat", AgentChatHandler(h))
	r.Post("/api/agent/search-stream", AgentSearchStreamHandler(h))
	r.Post("/api/agent/turns/stream", AgentTurnStreamHandler(h))
	r.Post("/api/research/runs", CreateResearchRunHandler(h))
	r.Get("/api/research/runs/{id}", GetResearchRunHandler(h))
	r.Get("/api/research/runs/{id}/events", StreamResearchRunEventsHandler(h))
	r.Post("/api/research/runs/{id}/cancel", CancelResearchRunHandler(h))
	r.Post("/api/research/runs/{id}/retry-synthesis", RetryResearchSynthesisHandler(h))
	r.Get("/api/logs", GetLogsHandler(h))
	r.Get("/api/research/config", GetResearchConfigHandler(h))
	r.Put("/api/research/config", UpdateResearchConfigHandler(h))
	r.Get("/api/search/sources", ListSearchSourcesHandler(h))
	r.Get("/api/search/config", GetSearchConfigHandler(h))
	r.Put("/api/search/config", UpdateSearchConfigHandler(h))
	r.Get("/api/media/config", GetMediaConfigHandler(h))
	r.Put("/api/media/config", UpdateMediaConfigHandler(h))
	r.Post("/api/search/sources", CreateSearchSourceHandler(h))
	r.Patch("/api/search/sources/{id}", UpdateSearchSourceHandler(h))
	r.Delete("/api/search/sources/{id}", DeleteSearchSourceHandler(h))
	r.Post("/api/search/index", IndexSearchSourceHandler(h))
	r.Get("/api/search/status", SearchStatusHandler(h))
	r.Post("/api/search/query", SearchQueryHandler(h))
	r.Post("/api/search/answer", SearchAnswerHandler(h))
	r.Post("/api/search/feedback", SearchFeedbackHandler(h))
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
	r.Get("/api/workflows", ListWorkflowsHandler(h))
	r.Post("/api/workflows", CreateWorkflowHandler(h))
	r.Post("/api/workflows/{id}/runs", CreateWorkflowRunHandler(h))
	r.Post("/api/workflows/{id}/webhook", CreateWorkflowWebhookRunHandler(h))
	r.Post("/api/workflows/{id}/cron", CreateWorkflowCronRunHandler(h))
	r.Get("/api/workflows/{id}/runs", ListWorkflowRunsHandler(h))
	r.Get("/api/workflows/{id}", GetWorkflowHandler(h))
	r.Put("/api/workflows/{id}", UpdateWorkflowHandler(h))
	r.Delete("/api/workflows/{id}", DeleteWorkflowHandler(h))
	r.Post("/api/workflows/{id}/preview", PreviewWorkflowHandler(h))
	r.Get("/api/workflow-runs/{runID}", GetWorkflowRunHandler(h))
	r.Get("/api/workflow-runs/{runID}/events", StreamWorkflowRunEventsHandler(h))
	r.Post("/api/workflow-runs/{runID}/cancel", CancelWorkflowRunHandler(h))
	r.Post("/api/workflow-runs/{runID}/nodes/{nodeID}/resume", ResumeWorkflowRunNodeHandler(h))
	r.Post("/api/workflow-runs/{runID}/nodes/{nodeID}/retry", RetryWorkflowRunNodeHandler(h))
	r.Post("/api/automation/preview", CreateAutomationPreviewHandler(h))
	r.Post("/api/automation/execute", ExecuteAutomationHandler(h))
	r.Get("/api/automation/permissions", ListAutomationPermissionsHandler(h))
	r.Get("/api/automation/audit", ListAutomationAuditHandler(h))
	r.Post("/api/automation/ocr-callback", CreateOCRCallbackHandler(h))
	r.Get("/api/tools", ListToolsHandler(h))
	r.Get("/api/tools/audit", ListToolAuditHandler(h))
	r.Get("/api/tools/{name}", GetToolHandler(h))
	r.Post("/api/tools/preview", PreviewToolHandler(h))
	r.Post("/api/tools/execute", ExecuteToolHandler(h))
	if assetsBackend, ok := h.(AssetBackend); ok {
		r.Get("/api/assets", ListAssetsHandler(assetsBackend))
		r.Get("/api/assets/{id}", GetAssetHandler(assetsBackend))
		r.Delete("/api/assets/{id}", DeleteAssetHandler(assetsBackend))
		r.Get("/api/asset-sources", ListAssetSourcesHandler(assetsBackend))
		r.Post("/api/asset-sources", CreateAssetSourceHandler(assetsBackend))
		r.Delete("/api/asset-sources/{id}", DeleteAssetSourceHandler(assetsBackend))
		r.Post("/api/asset-sources/{id}/scan", ScanAssetSourceHandler(assetsBackend))
		r.Post("/api/assets/operation-plans", CreateAssetOperationPlanHandler(assetsBackend))
		r.Post("/api/assets/operation-plans/{id}/confirm", ConfirmAssetOperationPlanHandler(assetsBackend))
		r.Post("/api/assets/operation-plans/{id}/execute", ExecuteAssetOperationPlanHandler(assetsBackend))
	}
	if resultsBackend, ok := h.(ResultsBackend); ok {
		r.Get("/api/results", ListResultsHandler(resultsBackend))
		r.Post("/api/results", CreateResultHandler(resultsBackend))
		r.Get("/api/results/{id}", GetResultHandler(resultsBackend))
	}
	r.Post("/api/process/{pid}/kill", KillProcessHandler(h))
	r.Get("/api/provider-protocols", ListProviderProtocolsHandler())
	r.Get("/api/providers", ListProvidersHandler(h))
	r.Post("/api/providers", CreateProviderHandler(h))
	r.Post("/api/providers/probe-models", ProbeProviderModelsHandler(h))
	r.Put("/api/providers/{name}", UpsertProviderHandler(h))
	r.Delete("/api/providers/{name}", DeleteProviderHandler(h))
	r.Get("/api/providers/{name}/models", ListModelsHandler(h))
	r.Get("/ws", WebSocketHandler(h))
	r.Get("/api/events", EventStreamHandler(h))
	r.Get("/api/system-agents", ListSystemAgentsHandler())
	r.Get("/api/agents", ListAgentsHandler(h))
	r.Patch("/api/agents/{id}/enabled", SetAgentEnabledHandler(h))
	r.Post("/api/custom-agents", CreateCustomAgentHandler(h))
	r.Put("/api/custom-agents/{id}", UpdateCustomAgentHandler(h))
	r.Delete("/api/custom-agents/{id}", DeleteCustomAgentHandler(h))
	r.Get("/api/discussion-presets", ListDiscussionPresetsHandler())
	r.Get("/api/discussions", ListDiscussionSessionsHandler(h))
	r.Post("/api/discussions", StartDiscussionHandler(h))
	r.Post("/api/discussions/stream", StreamDiscussionHandler(h))
	r.Post("/api/discussions/artifacts", CreateDiscussionArtifactHandler(h))
	r.Get("/api/discussions/{id}", GetDiscussionSessionHandler(h))
	r.Delete("/api/discussions/{id}", DeleteDiscussionSessionHandler(h))
	r.Post("/api/discussions/{id}/messages", PostDiscussionMessageHandler(h))
	r.Post("/api/discussions/{id}/stage-actions", PostDiscussionStageActionHandler(h))
	r.Post("/api/discussions/{id}/stream", StreamDiscussionSessionHandler(h))

	return r
}
