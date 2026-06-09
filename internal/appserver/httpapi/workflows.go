package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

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
