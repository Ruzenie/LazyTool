package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

type WorkflowBackend interface {
	ListWorkflows(context.Context) ([]workflow.Workflow, error)
	CreateWorkflow(context.Context, workflow.Workflow) (workflow.Workflow, error)
	GetWorkflow(context.Context, string) (workflow.Workflow, bool, error)
	UpdateWorkflow(context.Context, string, workflow.Workflow) (workflow.Workflow, bool, error)
	DeleteWorkflow(context.Context, string) (bool, error)
	PreviewWorkflow(context.Context, string) (workflow.PreviewPlan, bool, error)
	CreateWorkflowRun(context.Context, string) (workflow.Run, bool, error)
	CreateWorkflowWebhookRun(context.Context, string, map[string]any) (workflow.Run, bool, error)
	CreateWorkflowCronRun(context.Context, string, map[string]any) (workflow.Run, bool, error)
	GetWorkflowRun(context.Context, string) (workflow.Run, bool, error)
	ListWorkflowRuns(context.Context, string) ([]workflow.Run, error)
	WorkflowRunEvents(context.Context, string, uint64) ([]workflow.RunEvent, bool, error)
	CancelWorkflowRun(context.Context, string) (bool, error)
	ResumeWorkflowRunNode(context.Context, string, string, workflow.ResumeNodeRequest) (workflow.Run, bool, error)
	RetryWorkflowRunNode(context.Context, string, string) (workflow.Run, bool, error)
}

func ListWorkflowsHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		workflows, err := backend.ListWorkflows(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, workflows)
	}
}

func CreateWorkflowHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var wf workflow.Workflow
		if err := json.NewDecoder(r.Body).Decode(&wf); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		created, err := backend.CreateWorkflow(r.Context(), wf)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusCreated, created)
	}
}

func GetWorkflowHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		wf, ok, err := backend.GetWorkflow(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, wf)
	}
}

func UpdateWorkflowHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var wf workflow.Workflow
		if err := json.NewDecoder(r.Body).Decode(&wf); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		updated, ok, err := backend.UpdateWorkflow(r.Context(), chi.URLParam(r, "id"), wf)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !ok {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, updated)
	}
}

func DeleteWorkflowHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if id == "" {
			http.Error(w, "workflow id is required", http.StatusBadRequest)
			return
		}
		deleted, err := backend.DeleteWorkflow(r.Context(), id)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !deleted {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"workflow_id": id, "status": "deleted"})
	}
}

func PreviewWorkflowHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		preview, ok, err := backend.PreviewWorkflow(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, preview)
	}
}

func CreateWorkflowRunHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, ok, err := backend.CreateWorkflowRun(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusAccepted, run)
	}
}

func CreateWorkflowWebhookRunHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{}
		if r.Body != nil && r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
		}
		run, ok, err := backend.CreateWorkflowWebhookRun(r.Context(), chi.URLParam(r, "id"), payload)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusAccepted, run)
	}
}

func CreateWorkflowCronRunHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{}
		if r.Body != nil && r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				http.Error(w, "invalid request", http.StatusBadRequest)
				return
			}
		}
		run, ok, err := backend.CreateWorkflowCronRun(r.Context(), chi.URLParam(r, "id"), payload)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusAccepted, run)
	}
}

func GetWorkflowRunHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, ok, err := backend.GetWorkflowRun(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow run not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, run)
	}
}

func CancelWorkflowRunHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cancelled, err := backend.CancelWorkflowRun(r.Context(), chi.URLParam(r, "runID"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		if !cancelled {
			http.Error(w, "workflow run not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": string(workflow.RunStatusCancelled)})
	}
}

func ResumeWorkflowRunNodeHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req workflow.ResumeNodeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		run, ok, err := backend.ResumeWorkflowRunNode(r.Context(), chi.URLParam(r, "runID"), chi.URLParam(r, "nodeID"), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !ok {
			http.Error(w, "workflow run node not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, run)
	}
}

func RetryWorkflowRunNodeHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		run, ok, err := backend.RetryWorkflowRunNode(r.Context(), chi.URLParam(r, "runID"), chi.URLParam(r, "nodeID"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if !ok {
			http.Error(w, "workflow run node not found", http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, run)
	}
}

func ListWorkflowRunsHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runs, err := backend.ListWorkflowRuns(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, runs)
	}
}

func StreamWorkflowRunEventsHandler(backend WorkflowBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		runID := chi.URLParam(r, "runID")
		var after uint64
		if raw := r.URL.Query().Get("after"); raw != "" {
			if parsed, err := strconv.ParseUint(raw, 10, 64); err == nil {
				after = parsed
			}
		}

		events, ok, err := backend.WorkflowRunEvents(r.Context(), runID, after)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "workflow run not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Type", "application/x-ndjson")
		encoder := json.NewEncoder(w)
		for _, event := range events {
			if err := encoder.Encode(event); err != nil {
				return
			}
		}
	}
}
