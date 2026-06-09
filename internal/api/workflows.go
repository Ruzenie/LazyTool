package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

var workflowIDCounter uint64

func (s *Server) ListWorkflows(ctx context.Context) ([]workflow.Workflow, error) {
	if err := workflowContextErr(ctx); err != nil {
		return nil, err
	}
	if s == nil || s.store == nil {
		return nil, errString("workflow store is not configured")
	}
	records, err := s.store.ListWorkflowRecords()
	if err != nil {
		return nil, err
	}
	workflows := make([]workflow.Workflow, 0, len(records))
	for _, record := range records {
		wf, err := workflowFromRecord(record)
		if err != nil {
			return nil, err
		}
		workflows = append(workflows, wf)
	}
	return workflows, nil
}

func (s *Server) CreateWorkflow(ctx context.Context, wf workflow.Workflow) (workflow.Workflow, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Workflow{}, err
	}
	if s == nil || s.store == nil {
		return workflow.Workflow{}, errString("workflow store is not configured")
	}
	now := time.Now().UTC()
	wf.ID = strings.TrimSpace(wf.ID)
	if wf.ID == "" {
		wf.ID = newWorkflowID()
	}
	wf.CreatedAt = now
	wf.UpdatedAt = now
	wf = workflow.Normalize(wf)
	if err := wf.Validate(); err != nil {
		return workflow.Workflow{}, err
	}
	if err := s.store.SaveWorkflowRecord(workflowRecordFromWorkflow(wf)); err != nil {
		return workflow.Workflow{}, err
	}
	return wf, nil
}

func (s *Server) GetWorkflow(ctx context.Context, id string) (workflow.Workflow, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Workflow{}, false, err
	}
	if s == nil || s.store == nil {
		return workflow.Workflow{}, false, errString("workflow store is not configured")
	}
	record, ok, err := s.store.GetWorkflowRecord(id)
	if err != nil || !ok {
		return workflow.Workflow{}, ok, err
	}
	wf, err := workflowFromRecord(record)
	if err != nil {
		return workflow.Workflow{}, false, err
	}
	return wf, true, nil
}

func (s *Server) UpdateWorkflow(ctx context.Context, id string, wf workflow.Workflow) (workflow.Workflow, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Workflow{}, false, err
	}
	if s == nil || s.store == nil {
		return workflow.Workflow{}, false, errString("workflow store is not configured")
	}
	existing, ok, err := s.GetWorkflow(ctx, id)
	if err != nil || !ok {
		return workflow.Workflow{}, ok, err
	}
	wf.ID = id
	wf.CreatedAt = existing.CreatedAt
	wf.UpdatedAt = time.Now().UTC()
	wf = workflow.Normalize(wf)
	if err := wf.Validate(); err != nil {
		return workflow.Workflow{}, false, err
	}
	if err := s.store.SaveWorkflowRecord(workflowRecordFromWorkflow(wf)); err != nil {
		return workflow.Workflow{}, false, err
	}
	return wf, true, nil
}

func (s *Server) DeleteWorkflow(ctx context.Context, id string) (bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return false, err
	}
	if s == nil || s.store == nil {
		return false, errString("workflow store is not configured")
	}
	return s.store.DeleteWorkflowRecord(id)
}

func (s *Server) PreviewWorkflow(ctx context.Context, id string) (workflow.PreviewPlan, bool, error) {
	wf, ok, err := s.GetWorkflow(ctx, id)
	if err != nil || !ok {
		return workflow.PreviewPlan{}, ok, err
	}
	return workflow.BuildPreviewPlan(wf), true, nil
}

func newWorkflowID() string {
	n := atomic.AddUint64(&workflowIDCounter, 1)
	return fmt.Sprintf("workflow-%s-%d", time.Now().UTC().Format("20060102150405.000000000"), n)
}

func workflowContextErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func workflowRecordFromWorkflow(wf workflow.Workflow) core.WorkflowRecord {
	payload, _ := json.Marshal(wf)
	return core.WorkflowRecord{
		ID:        wf.ID,
		Name:      wf.Name,
		Status:    string(wf.Status),
		Payload:   string(payload),
		CreatedAt: wf.CreatedAt,
		UpdatedAt: wf.UpdatedAt,
	}
}

func workflowFromRecord(record core.WorkflowRecord) (workflow.Workflow, error) {
	var wf workflow.Workflow
	if err := json.Unmarshal([]byte(record.Payload), &wf); err != nil {
		return workflow.Workflow{}, err
	}
	if wf.ID == "" {
		wf.ID = record.ID
	}
	if wf.Name == "" {
		wf.Name = record.Name
	}
	if wf.Status == "" {
		wf.Status = workflow.Status(record.Status)
	}
	if wf.CreatedAt.IsZero() {
		wf.CreatedAt = record.CreatedAt
	}
	if wf.UpdatedAt.IsZero() {
		wf.UpdatedAt = record.UpdatedAt
	}
	return workflow.Normalize(wf), nil
}
