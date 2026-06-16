package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/outputcapture"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

var workflowIDCounter uint64
var workflowRunCancelTokenCounter uint64

type workflowRunCancelEntry struct {
	cancel  context.CancelFunc
	token   uint64
	restart bool
	done    bool
}

// workflowRunState groups the workflow run store, in-flight cancel registry, and
// cron de-dup map (each with its own mutex) so the Server struct carries one
// field instead of six. All access goes through methods in this file.
type workflowRunState struct {
	runs         *workflow.RunStore
	runsMu       sync.Mutex
	cancels      map[string]workflowRunCancelEntry
	cancelsMu    sync.Mutex
	cronLastFire map[string]string
	cronMu       sync.Mutex
}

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

func (s *Server) workflowRunStore() *workflow.RunStore {
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		log.Printf("[workflow] load run store failed: %v", err)
		return workflow.NewRunStore()
	}
	return store
}

func (s *Server) workflowRunStoreWithError() (*workflow.RunStore, error) {
	s.workflowRun.runsMu.Lock()
	defer s.workflowRun.runsMu.Unlock()
	if s.workflowRun.runs == nil {
		var initialRuns []workflow.Run
		if s.store != nil {
			records, err := s.store.ListAllWorkflowRunRecords()
			if err != nil {
				return nil, err
			}
			initialRuns = make([]workflow.Run, 0, len(records))
			for _, record := range records {
				run, err := workflowRunFromRecord(record)
				if err != nil {
					log.Printf("[workflow] skip persisted run %q: %v", record.ID, err)
					continue
				}
				initialRuns = append(initialRuns, run)
			}
		}
		var onChange func(workflow.Run)
		if s.store != nil {
			store := s.store
			onChange = func(run workflow.Run) {
				if err := store.SaveWorkflowRunRecord(workflowRunRecordFromRun(run)); err != nil {
					log.Printf("[workflow] save run %q failed: %v", run.ID, err)
				}
				if s.hub != nil && isWorkflowRunTerminal(run.Status) {
					s.hub.Broadcast(WSMessage{Type: "workflow.run.completed", Data: run})
				}
			}
		}
		s.workflowRun.runs = workflow.NewRunStore(workflow.RunStoreOptions{
			InitialRuns: initialRuns,
			OnChange:    onChange,
		})
	}
	return s.workflowRun.runs, nil
}

func isWorkflowRunTerminal(status workflow.RunStatus) bool {
	switch status {
	case workflow.RunStatusSucceeded, workflow.RunStatusFailed, workflow.RunStatusCancelled:
		return true
	default:
		return false
	}
}

func (s *Server) CreateWorkflowRun(ctx context.Context, workflowID string) (workflow.Run, bool, error) {
	return s.createWorkflowRunWithInput(ctx, workflowID, workflow.RunTriggerManual, nil)
}

func (s *Server) CreateWorkflowWebhookRun(ctx context.Context, workflowID string, input map[string]any) (workflow.Run, bool, error) {
	return s.createWorkflowRunWithInput(ctx, workflowID, workflow.RunTriggerWebhook, input)
}

func (s *Server) CreateWorkflowCronRun(ctx context.Context, workflowID string, input map[string]any) (workflow.Run, bool, error) {
	return s.createWorkflowRunWithInput(ctx, workflowID, workflow.RunTriggerCron, input)
}

func (s *Server) createWorkflowRunWithInput(ctx context.Context, workflowID string, trigger workflow.RunTrigger, input map[string]any) (workflow.Run, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Run{}, false, err
	}
	wf, ok, err := s.GetWorkflow(ctx, workflowID)
	if err != nil || !ok {
		return workflow.Run{}, ok, err
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return workflow.Run{}, false, err
	}
	run := store.CreateRun(workflow.CreateRunRequest{
		Workflow: wf,
		Trigger:  trigger,
		Input:    input,
	})
	store.AppendEvent(run.ID, workflow.RunEvent{
		Type: workflow.RunEventRunQueued,
		Payload: map[string]any{
			"workflow_id": workflowID,
			"trigger":     string(trigger),
		},
	})
	s.startWorkflowRunAsync(run.ID)
	if snapshot, ok := store.GetRun(run.ID); ok {
		return snapshot, true, nil
	}
	return run, true, nil
}

func (s *Server) ScanAndTriggerScheduledWorkflows(ctx context.Context, now time.Time) ([]workflow.Run, error) {
	if err := workflowContextErr(ctx); err != nil {
		return nil, err
	}
	workflows, err := s.ListWorkflows(ctx)
	if err != nil {
		return nil, err
	}
	minuteKey := now.UTC().Format("2006-01-02T15:04Z")
	created := []workflow.Run{}
	for _, wf := range workflows {
		for _, node := range wf.Nodes {
			if node.Type != workflow.NodeTriggerManual {
				continue
			}
			cronExpr := strings.TrimSpace(payloadString(node.Config, "cron"))
			if cronExpr == "" || payloadString(node.Config, "template_id") != "trigger.cron" {
				continue
			}
			matched, err := workflow.CronMatches(cronExpr, now)
			if err != nil {
				log.Printf("[workflow] skip invalid cron %q for workflow %q node %q: %v", cronExpr, wf.ID, node.ID, err)
				continue
			}
			if !matched {
				continue
			}
			key := wf.ID + ":" + node.ID
			if !s.markWorkflowCronFire(key, minuteKey) {
				continue
			}
			run, ok, err := s.CreateWorkflowCronRun(ctx, wf.ID, map[string]any{
				"scheduled_at": now.UTC().Format(time.RFC3339),
				"cron":         cronExpr,
				"trigger_node": node.ID,
			})
			if err != nil {
				return created, err
			}
			if ok {
				created = append(created, run)
			}
		}
	}
	return created, nil
}

// runWorkflowCronScheduler is the resident background ticker that drives
// cron-triggered workflows. It is started from NewServer and stops when the
// server context is cancelled. Cron resolution is one minute and
// ScanAndTriggerScheduledWorkflows de-dupes per minute, so a minute-aligned
// cadence is sufficient and never double-fires.
func (s *Server) runWorkflowCronScheduler(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	next := time.Now().Truncate(time.Minute).Add(time.Minute)
	timer := time.NewTimer(time.Until(next))
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			if _, err := s.ScanAndTriggerScheduledWorkflows(ctx, time.Now()); err != nil {
				log.Printf("[workflow] cron scan failed: %v", err)
			}
			// Advance to the next future minute boundary, accounting for any
			// drift or process suspension that pushed us past several minutes.
			next = next.Add(time.Minute)
			for !next.After(time.Now()) {
				next = next.Add(time.Minute)
			}
			timer.Reset(time.Until(next))
		}
	}
}

func (s *Server) markWorkflowCronFire(key, minuteKey string) bool {
	s.workflowRun.cronMu.Lock()
	defer s.workflowRun.cronMu.Unlock()
	if s.workflowRun.cronLastFire == nil {
		s.workflowRun.cronLastFire = map[string]string{}
	}
	if s.workflowRun.cronLastFire[key] == minuteKey {
		return false
	}
	s.workflowRun.cronLastFire[key] = minuteKey
	return true
}

func (s *Server) ExecuteWorkflowRun(ctx context.Context, runID string) error {
	if err := workflowContextErr(ctx); err != nil {
		return err
	}
	if strings.TrimSpace(runID) == "" {
		return errString("workflow run id is required")
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return err
	}
	engine := s.newWorkflowRunEngine(store)
	return engine.Run(ctx, runID)
}

// workflowRunMaxParallel bounds how many workflow nodes execute concurrently for
// a single run. Independent DAG branches run in parallel up to this limit while
// dependent nodes still respect their ordering.
const workflowRunMaxParallel = 8

// newWorkflowRunEngine builds a run engine wired with the server's executors and
// the parallel scheduler enabled, used for top-level, sub-workflow, and for-each
// child runs alike.
func (s *Server) newWorkflowRunEngine(store *workflow.RunStore) *workflow.RunEngine {
	return workflow.NewRunEngineWithOptions(store, s.workflowExecutorRegistry(), workflow.RunEngineOptions{
		MaxParallel:   workflowRunMaxParallel,
		OutputCapture: s.captureWorkflowOutput,
	})
}

func (s *Server) captureWorkflowOutput(ctx context.Context, req workflow.OutputCaptureRequest) workflow.OutputRef {
	var assetRegistrar outputcapture.AssetRegistrar
	if s != nil && s.assetService != nil {
		assetRegistrar = s.assetService
	}
	var resultStore outputcapture.ResultStore
	if s != nil && s.resultsStore != nil {
		resultStore = s.resultsStore
	}
	capture := outputcapture.NewService(outputcapture.Options{
		Assets:  assetRegistrar,
		Results: resultStore,
	})
	captured := capture.Capture(ctx, outputcapture.Request{
		Type:         outputCaptureType(req.Port.Type),
		Title:        workflowOutputTitle(req),
		Content:      workflowOutputContent(req.Port.Type, req.Value),
		Summary:      workflowOutputSummary(req.Value),
		URI:          workflowOutputURI(req.Port.Type, req.Value),
		Base64Data:   workflowOutputBase64(req.Value),
		OriginalPath: workflowOutputPath(req.Value),
		MIMEType:     workflowOutputMIMEType(req.Value),
		Source: outputcapture.Source{
			Type:   outputcapture.SourceTypeWorkflow,
			ID:     req.WorkflowID,
			RunID:  req.RunID,
			NodeID: req.Node.ID,
		},
		Metadata: map[string]string{
			"workflow_id": req.WorkflowID,
			"node_id":     req.Node.ID,
			"node_title":  req.Node.Title,
			"port_id":     req.Port.ID,
			"port_name":   req.Port.Name,
		},
	})
	return workflow.OutputRef{
		PortID:   req.Port.ID,
		Type:     req.Port.Type,
		Status:   workflow.OutputCaptureStatus(captured.Status),
		AssetID:  captured.AssetID,
		ResultID: captured.ResultID,
		URI:      captured.URI,
		Error:    captured.Error,
	}
}

func outputCaptureType(ioType workflow.IOType) outputcapture.OutputType {
	switch ioType {
	case workflow.IOTypeReport:
		return outputcapture.OutputTypeReport
	case workflow.IOTypeJSON:
		return outputcapture.OutputTypeJSON
	case workflow.IOTypeImage:
		return outputcapture.OutputTypeImage
	case workflow.IOTypeFile:
		return outputcapture.OutputTypeFile
	case workflow.IOTypeFolder:
		return outputcapture.OutputTypeFolder
	case workflow.IOTypeAsset:
		return outputcapture.OutputTypeAsset
	case workflow.IOTypeAssetList:
		return outputcapture.OutputTypeAssetList
	case workflow.IOTypeURL:
		return outputcapture.OutputTypeURL
	default:
		return outputcapture.OutputTypeText
	}
}

func workflowOutputTitle(req workflow.OutputCaptureRequest) string {
	if req.Port.Name != "" {
		return req.Port.Name
	}
	if title := workflowOutputMapString(req.Value, "title"); title != "" {
		return title
	}
	if req.Node.Title != "" {
		return req.Node.Title + " - " + req.Port.ID
	}
	return req.Port.ID
}

func workflowOutputContent(ioType workflow.IOType, value any) string {
	if content := workflowOutputMapString(value, "content"); content != "" {
		return content
	}
	if text := workflowOutputMapString(value, "text"); text != "" {
		return text
	}
	if ioType == workflow.IOTypeAsset || ioType == workflow.IOTypeAssetList {
		if assetRef := workflowOutputAssetRef(value); assetRef != "" {
			return assetRef
		}
	}
	if ioType == workflow.IOTypeJSON {
		return outputcapture.JSONContent(value)
	}
	if text, ok := workflowOutputString(value); ok {
		return text
	}
	if ioType == workflow.IOTypeText || ioType == workflow.IOTypeReport {
		return fmt.Sprint(value)
	}
	return ""
}

func workflowOutputSummary(value any) string {
	return workflowOutputMapString(value, "summary")
}

func workflowOutputURI(ioType workflow.IOType, value any) string {
	for _, key := range []string{"uri", "url", "media_url", "asset_id"} {
		if uri := workflowOutputMapString(value, key); uri != "" {
			return uri
		}
	}
	if ioType == workflow.IOTypeAsset || ioType == workflow.IOTypeAssetList {
		if ref := workflowOutputAssetRef(value); ref != "" {
			return ref
		}
	}
	if text, ok := workflowOutputString(value); ok && strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "http") {
		return text
	}
	return ""
}

func workflowOutputBase64(value any) string {
	for _, key := range []string{"base64_data", "base64", "b64_json"} {
		if data := workflowOutputMapString(value, key); data != "" {
			return data
		}
	}
	if text, ok := workflowOutputString(value); ok && strings.HasPrefix(strings.ToLower(strings.TrimSpace(text)), "data:") {
		_, payload, ok := strings.Cut(text, ",")
		if ok {
			return payload
		}
	}
	return ""
}

func workflowOutputPath(value any) string {
	for _, key := range []string{"path", "original_path", "file_path"} {
		if path := workflowOutputMapString(value, key); path != "" {
			return path
		}
	}
	if text, ok := workflowOutputString(value); ok {
		trimmed := strings.TrimSpace(text)
		if strings.HasPrefix(trimmed, "/") {
			return trimmed
		}
	}
	return ""
}

func workflowOutputAssetRef(value any) string {
	if text, ok := workflowOutputString(value); ok {
		return strings.TrimSpace(text)
	}
	if items, ok := value.([]any); ok {
		refs := make([]string, 0, len(items))
		for _, item := range items {
			ref := strings.TrimSpace(fmt.Sprint(item))
			if ref != "" {
				refs = append(refs, ref)
			}
		}
		return strings.Join(refs, ",")
	}
	if typed, ok := value.(map[string]any); ok {
		for _, key := range []string{"asset_id", "asset_ids", "id"} {
			raw, ok := typed[key]
			if !ok || raw == nil {
				continue
			}
			if text, ok := workflowOutputString(raw); ok {
				return strings.TrimSpace(text)
			}
			if items, ok := raw.([]any); ok {
				refs := make([]string, 0, len(items))
				for _, item := range items {
					ref := strings.TrimSpace(fmt.Sprint(item))
					if ref != "" {
						refs = append(refs, ref)
					}
				}
				return strings.Join(refs, ",")
			}
			ref := strings.TrimSpace(fmt.Sprint(raw))
			if ref != "" {
				return ref
			}
		}
	}
	return ""
}

func workflowOutputMIMEType(value any) string {
	for _, key := range []string{"mime_type", "mime"} {
		if mimeType := workflowOutputMapString(value, key); mimeType != "" {
			return mimeType
		}
	}
	return ""
}

func workflowOutputMapString(value any, key string) string {
	if typed, ok := value.(map[string]any); ok {
		raw, ok := typed[key]
		if !ok || raw == nil {
			return ""
		}
		return strings.TrimSpace(fmt.Sprint(raw))
	}
	return ""
}

func (s *Server) CancelWorkflowRun(ctx context.Context, runID string) (bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return false, err
	}
	runID = strings.TrimSpace(runID)
	if runID == "" {
		return false, errString("workflow run id is required")
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return false, err
	}
	run, ok := store.GetRun(runID)
	if !ok {
		return false, nil
	}
	if isTerminalWorkflowRunStatus(run.Status) {
		return true, errString("workflow run cannot be cancelled in its current status")
	}
	s.cancelWorkflowRunContext(runID)
	completedAt := time.Now().UTC()
	cancelled := false
	if _, ok := store.UpdateRun(runID, func(run *workflow.Run) {
		if isTerminalWorkflowRunStatus(run.Status) {
			return
		}
		run.Status = workflow.RunStatusCancelled
		run.Error = ""
		run.CompletedAt = &completedAt
		cancelled = true
	}); !ok {
		return false, nil
	}
	if !cancelled {
		return true, errString("workflow run cannot be cancelled in its current status")
	}
	store.AppendEvent(runID, workflow.RunEvent{
		Type: workflow.RunEventRunCancelled,
		Payload: map[string]any{
			"status": string(workflow.RunStatusCancelled),
		},
	})
	return true, nil
}

func (s *Server) ResumeWorkflowRunNode(ctx context.Context, runID, nodeID string, req workflow.ResumeNodeRequest) (workflow.Run, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Run{}, false, err
	}
	runID = strings.TrimSpace(runID)
	nodeID = strings.TrimSpace(nodeID)
	if runID == "" || nodeID == "" {
		return workflow.Run{}, false, errString("workflow run id and node id are required")
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return workflow.Run{}, false, err
	}
	run, ok := store.GetRun(runID)
	if !ok {
		return workflow.Run{}, false, nil
	}
	if run.Status != workflow.RunStatusWaiting {
		return workflow.Run{}, true, errString("workflow run is not waiting")
	}
	node, ok := workflowRunNodeByID(run, nodeID)
	if !ok {
		return workflow.Run{}, false, nil
	}
	if node.Status != workflow.RunNodeStatusWaiting {
		return workflow.Run{}, true, errString("workflow run node is not waiting")
	}

	claimedAt := time.Now().UTC()
	claimedNode, ok := store.ClaimWaitingNode(runID, nodeID, claimedAt)
	if !ok {
		return workflow.Run{}, true, errString("workflow run node is already claimed or not waiting")
	}

	output := copyWorkflowRunNodeOutput(claimedNode.Output)
	output["approved"] = req.Approved
	if comment := strings.TrimSpace(req.Comment); comment != "" {
		output["comment"] = comment
	} else {
		delete(output, "comment")
	}
	confirmedAt := time.Now().UTC()
	output["confirmed_at"] = confirmedAt.Format(time.RFC3339Nano)

	if previewID, hasPreview := workflowOutputString(output["preview_id"]); hasPreview {
		if req.Approved {
			receipt, toolErr, err := s.RunAutomation(ctx, automation.ExecuteRequest{PreviewID: previewID, Confirmed: true})
			if toolErr != nil {
				store.RestoreClaimedNodeWaiting(runID, nodeID, claimedNode.Output, toolErr.Error())
				return workflow.Run{}, true, toolErr
			}
			if err != nil {
				store.RestoreClaimedNodeWaiting(runID, nodeID, claimedNode.Output, err.Error())
				return workflow.Run{}, true, err
			}
			output["executed"] = receipt.Status == "success"
			output["receipt_id"] = receipt.ID
			output["result_message"] = receipt.Summary
			output["error"] = receipt.Error
		} else {
			output["executed"] = false
			output["error"] = "automation action rejected"
		}
	}

	_, completedNode, ok := store.CompleteClaimedNode(runID, nodeID, output, confirmedAt)
	if !ok {
		store.RestoreClaimedNodeWaiting(runID, nodeID, claimedNode.Output, "workflow run node is no longer resumable")
		return workflow.Run{}, true, errString("workflow run node is no longer resumable")
	}
	store.AppendEvent(runID, workflow.RunEvent{
		Type:    workflow.RunEventNodeOutput,
		NodeID:  nodeID,
		Payload: output,
	})
	store.AppendEvent(runID, workflow.RunEvent{
		Type:   workflow.RunEventNodeSucceeded,
		NodeID: nodeID,
		Payload: map[string]any{
			"duration_ms": completedNode.DurationMS,
		},
	})
	s.startWorkflowRunAsync(runID)
	snapshot, ok := store.GetRun(runID)
	return snapshot, ok, nil
}

func (s *Server) RetryWorkflowRunNode(ctx context.Context, runID, nodeID string) (workflow.Run, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Run{}, false, err
	}
	runID = strings.TrimSpace(runID)
	nodeID = strings.TrimSpace(nodeID)
	if runID == "" || nodeID == "" {
		return workflow.Run{}, false, errString("workflow run id and node id are required")
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return workflow.Run{}, false, err
	}
	run, ok := store.GetRun(runID)
	if !ok {
		return workflow.Run{}, false, nil
	}
	if run.Status == workflow.RunStatusRunning || run.Status == workflow.RunStatusCancelled {
		return workflow.Run{}, true, errString("workflow run cannot be retried in its current status")
	}
	if _, ok := workflowRunNodeByID(run, nodeID); !ok {
		return workflow.Run{}, false, nil
	}
	if _, ok := store.ResetNodeAndDownstream(runID, nodeID); !ok {
		return workflow.Run{}, false, nil
	}
	store.AppendEvent(runID, workflow.RunEvent{
		Type:   workflow.RunEventNodePending,
		NodeID: nodeID,
		Payload: map[string]any{
			"retry": true,
		},
	})
	s.startWorkflowRunAsync(runID)
	snapshot, ok := store.GetRun(runID)
	return snapshot, ok, nil
}

func (s *Server) startWorkflowRunAsync(runID string) {
	if s == nil || s.disableWorkflowRunAsync {
		return
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		log.Printf("[workflow] start run %q failed to load run store: %v", runID, err)
		return
	}
	run, runOK := store.GetRun(runID)
	s.workflowRun.cancelsMu.Lock()
	if s.workflowRun.cancels == nil {
		s.workflowRun.cancels = map[string]workflowRunCancelEntry{}
	}
	if existing, exists := s.workflowRun.cancels[runID]; exists {
		if runOK && run.Status == workflow.RunStatusQueued {
			if existing.done {
				// Replace an entry left behind by a goroutine that has already exited.
			} else {
				existing.restart = true
				s.workflowRun.cancels[runID] = existing
				s.workflowRun.cancelsMu.Unlock()
				return
			}
		} else {
			s.workflowRun.cancelsMu.Unlock()
			return
		}
	}
	runCtx, cancel := context.WithCancel(context.Background())
	token := atomic.AddUint64(&workflowRunCancelTokenCounter, 1)
	s.workflowRun.cancels[runID] = workflowRunCancelEntry{cancel: cancel, token: token}
	s.workflowRun.cancelsMu.Unlock()

	go func() {
		defer func() {
			var restart bool
			s.workflowRun.cancelsMu.Lock()
			if current, ok := s.workflowRun.cancels[runID]; ok && current.token == token {
				restart = current.restart
				delete(s.workflowRun.cancels, runID)
			}
			s.workflowRun.cancelsMu.Unlock()
			if restart {
				if snapshot, ok := store.GetRun(runID); ok && snapshot.Status == workflow.RunStatusQueued {
					s.startWorkflowRunAsync(runID)
				}
			}
		}()
		_ = s.ExecuteWorkflowRun(runCtx, runID)
	}()
}

func (s *Server) cancelWorkflowRunContext(runID string) {
	if s == nil {
		return
	}
	s.workflowRun.cancelsMu.Lock()
	entry := s.workflowRun.cancels[runID]
	delete(s.workflowRun.cancels, runID)
	s.workflowRun.cancelsMu.Unlock()
	if entry.cancel != nil {
		entry.cancel()
	}
}

func (s *Server) GetWorkflowRun(ctx context.Context, runID string) (workflow.Run, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return workflow.Run{}, false, err
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return workflow.Run{}, false, err
	}
	run, ok := store.GetRun(runID)
	return run, ok, nil
}

func (s *Server) ListWorkflowRuns(ctx context.Context, workflowID string) ([]workflow.Run, error) {
	if err := workflowContextErr(ctx); err != nil {
		return nil, err
	}
	if s.store != nil {
		records, err := s.store.ListWorkflowRunRecords(workflowID)
		if err != nil {
			return nil, err
		}
		runs := make([]workflow.Run, 0, len(records))
		for _, record := range records {
			run, err := workflowRunFromRecord(record)
			if err != nil {
				return nil, err
			}
			runs = append(runs, run)
		}
		return runs, nil
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return nil, err
	}
	return store.ListRunsForWorkflow(workflowID), nil
}

func (s *Server) WorkflowRunEvents(ctx context.Context, runID string, after uint64) ([]workflow.RunEvent, bool, error) {
	if err := workflowContextErr(ctx); err != nil {
		return nil, false, err
	}
	store, err := s.workflowRunStoreWithError()
	if err != nil {
		return nil, false, err
	}
	events, ok := store.EventsAfter(runID, after)
	return events, ok, nil
}

func workflowRunNodeByID(run workflow.Run, nodeID string) (workflow.RunNode, bool) {
	for _, node := range run.Nodes {
		if node.NodeID == nodeID {
			return node, true
		}
	}
	return workflow.RunNode{}, false
}

func isTerminalWorkflowRunStatus(status workflow.RunStatus) bool {
	switch status {
	case workflow.RunStatusSucceeded, workflow.RunStatusFailed, workflow.RunStatusCancelled:
		return true
	default:
		return false
	}
}

func copyWorkflowRunNodeOutput(output map[string]any) map[string]any {
	copied := map[string]any{}
	for key, value := range output {
		copied[key] = value
	}
	return copied
}

func workflowOutputString(value any) (string, bool) {
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", false
	}
	return text, true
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

func workflowRunRecordFromRun(run workflow.Run) core.WorkflowRunRecord {
	payload, _ := json.Marshal(run)
	updatedAt := workflowRunUpdatedAt(run)
	return core.WorkflowRunRecord{
		ID:         run.ID,
		WorkflowID: run.WorkflowID,
		Status:     string(run.Status),
		Payload:    string(payload),
		CreatedAt:  run.CreatedAt,
		UpdatedAt:  updatedAt,
	}
}

func workflowRunUpdatedAt(run workflow.Run) time.Time {
	updatedAt := run.CreatedAt
	if run.StartedAt != nil && run.StartedAt.After(updatedAt) {
		updatedAt = *run.StartedAt
	}
	if run.CompletedAt != nil && run.CompletedAt.After(updatedAt) {
		updatedAt = *run.CompletedAt
	}
	for _, node := range run.Nodes {
		if node.StartedAt != nil && node.StartedAt.After(updatedAt) {
			updatedAt = *node.StartedAt
		}
		if node.CompletedAt != nil && node.CompletedAt.After(updatedAt) {
			updatedAt = *node.CompletedAt
		}
	}
	for _, event := range run.Events {
		if event.CreatedAt.After(updatedAt) {
			updatedAt = event.CreatedAt
		}
	}
	return updatedAt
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

func workflowRunFromRecord(record core.WorkflowRunRecord) (workflow.Run, error) {
	var run workflow.Run
	if err := json.Unmarshal([]byte(record.Payload), &run); err != nil {
		return workflow.Run{}, err
	}
	if run.ID == "" {
		run.ID = record.ID
	}
	run.WorkflowID = record.WorkflowID
	run.Status = workflow.RunStatus(record.Status)
	run.CreatedAt = record.CreatedAt
	return run, nil
}
