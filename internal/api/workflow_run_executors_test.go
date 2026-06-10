package api

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
	"github.com/ruzenie/lazy-tool/internal/workflow"
)

func TestWorkflowRunSearchWebCreatesResearchRunOutput(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var server *Server
	server = &Server{
		store:                   store,
		researchRuns:            NewResearchRunStore(),
		disableWorkflowRunAsync: true,
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			if req.Query != "agent workflow" {
				t.Errorf("research query = %q, want agent workflow", req.Query)
			}
			server.researchRuns.Update(runID, func(run *researchrun.Run) {
				run.Status = researchrun.StatusCompleted
				run.Stats.QueryCount = 1
				run.Stats.AcceptedEvidenceCount = 1
				run.Summary = "completed online research with 1 accepted source"
			})
			server.researchRuns.Append(runID, "research.done", map[string]any{
				"answer":   "workflow answer",
				"summary":  "completed online research with 1 accepted source",
				"evidence": []map[string]any{{"title": "Workflow Engines", "url": "https://example.com/workflow"}},
				"stats":    map[string]any{"query_count": 1, "accepted_evidence_count": 1},
			})
			server.researchRuns.Finish(runID)
		},
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Research flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-search", Type: workflow.NodeSearchStep, Title: "Research", Status: workflow.NodeStatusReady, Config: map[string]any{"capability": "search.web", "query": "agent workflow"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-search", SourceNodeID: "node-start", TargetNodeID: "node-search"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-search")
	if node.ExternalRef["research_run_id"] == "" {
		t.Fatalf("node external ref = %#v", node.ExternalRef)
	}
	if node.Output["answer"] != "workflow answer" {
		t.Fatalf("node output = %#v", node.Output)
	}
	if node.Output["stats"] == nil {
		t.Fatalf("node output missing stats: %#v", node.Output)
	}
}

func TestWorkflowRunSearchWebCancelsResearchRunOnContextCancel(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	createdRunID := make(chan string, 1)
	runnerDone := make(chan struct{})
	server := &Server{
		store:                   store,
		researchRuns:            NewResearchRunStore(),
		disableWorkflowRunAsync: true,
	}
	server.researchRunner = func(ctx context.Context, runID string, req researchrun.CreateRequest) {
		createdRunID <- runID
		<-ctx.Done()
		server.researchRuns.Update(runID, func(run *researchrun.Run) {
			run.Status = researchrun.StatusCancelled
			run.Summary = "cancelled by workflow context"
		})
		server.researchRuns.Append(runID, "research.cancelled", map[string]any{"summary": "cancelled by workflow context"})
		server.researchRuns.Finish(runID)
		close(runnerDone)
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Cancelled research flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-search", Type: workflow.NodeSearchStep, Title: "Research", Status: workflow.NodeStatusReady, Config: map[string]any{"capability": "search.web", "query": "cancel me"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-search", SourceNodeID: "node-start", TargetNodeID: "node-search"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		errCh <- server.ExecuteWorkflowRun(ctx, run.ID)
	}()

	var researchRunID string
	select {
	case researchRunID = <-createdRunID:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for research run creation")
	}
	cancel()

	select {
	case err = <-errCh:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for workflow run cancellation")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ExecuteWorkflowRun error = %v, want context.Canceled", err)
	}
	select {
	case <-runnerDone:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for research runner cancellation")
	}
	researchRun, ok := server.researchRuns.Get(researchRunID)
	if !ok {
		t.Fatalf("research run %q not found", researchRunID)
	}
	if researchRun.Status != researchrun.StatusCancelled {
		t.Fatalf("research run status = %q, want %q", researchRun.Status, researchrun.StatusCancelled)
	}
	events, ok := server.researchRuns.Events(researchRunID)
	if !ok || !hasResearchEvent(events, "research.cancelled") {
		t.Fatalf("research events ok=%v events=%#v", ok, events)
	}
}

func TestWorkflowRunSearchWebCompletedWithoutDoneEventFailsFast(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{
		store:                   store,
		researchRuns:            NewResearchRunStore(),
		disableWorkflowRunAsync: true,
	}
	server.researchRunner = func(ctx context.Context, runID string, req researchrun.CreateRequest) {
		server.researchRuns.Update(runID, func(run *researchrun.Run) {
			run.Status = researchrun.StatusCompleted
			run.Summary = "completed without terminal event"
		})
		server.researchRuns.Finish(runID)
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Missing terminal event flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-search", Type: workflow.NodeSearchStep, Title: "Research", Status: workflow.NodeStatusReady, Config: map[string]any{"capability": "search.web", "query": "missing terminal event"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-search", SourceNodeID: "node-start", TargetNodeID: "node-search"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err = server.ExecuteWorkflowRun(ctx, run.ID)
	if err == nil || !strings.Contains(err.Error(), "completed without research.done event") {
		t.Fatalf("ExecuteWorkflowRun error = %v, want completed without research.done event", err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusFailed {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusFailed)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-search")
	if node.Status != workflow.RunNodeStatusFailed || !strings.Contains(node.Error, "completed without research.done event") {
		t.Fatalf("node = %#v", node)
	}
}

func TestWorkflowRunSearchWebUsesRenderedEmptyConfigValue(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	researchStarted := make(chan string, 1)
	var server *Server
	server = &Server{
		store:                   store,
		researchRuns:            NewResearchRunStore(),
		disableWorkflowRunAsync: true,
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			researchStarted <- req.Query
			server.researchRuns.Update(runID, func(run *researchrun.Run) {
				run.Status = researchrun.StatusCompleted
			})
			server.researchRuns.Append(runID, "research.done", map[string]any{"answer": "unexpected research"})
			server.researchRuns.Finish(runID)
		},
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Rendered empty query flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-search", Type: workflow.NodeSearchStep, Title: "Research", Status: workflow.NodeStatusReady, Config: map[string]any{"capability": "search.web", "query": "{{nodes.missing.output.answer}}"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-search", SourceNodeID: "node-start", TargetNodeID: "node-search"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}

	err = server.ExecuteWorkflowRun(context.Background(), run.ID)
	if err == nil || !strings.Contains(err.Error(), "query is required") {
		t.Fatalf("ExecuteWorkflowRun error = %v, want query is required", err)
	}
	select {
	case query := <-researchStarted:
		t.Fatalf("research should not start for rendered empty query, got %q", query)
	default:
	}
}

func TestWorkflowRunAgentStepCreatesHostedAgentSessionOutput(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{
		store:                   store,
		disableWorkflowRunAsync: true,
		agentSessions: agenthost.NewManager(agenthost.Options{
			HeadlessCommandBuilder: func(executor, prompt, resume string) (agenthost.CommandSpec, string) {
				script := `printf '%s\n' '{"type":"thread.started","thread_id":"workflow-thread"}' '{"type":"item.completed","item":{"id":"i0","type":"agent_message","text":"agent finished workflow task"}}' '{"type":"turn.completed","usage":{}}'`
				return agenthost.CommandSpec{Name: "/bin/sh", Args: []string{"-c", script}}, ""
			},
		}),
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Agent flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-agent", Type: workflow.NodeAgentStep, Title: "Agent", Status: workflow.NodeStatusReady, Config: map[string]any{"executor": "codex", "prompt": "ship task"}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-agent", SourceNodeID: "node-start", TargetNodeID: "node-agent"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-agent")
	if node.ExternalRef["agent_session_id"] == "" {
		t.Fatalf("node external ref = %#v", node.ExternalRef)
	}
	if node.Output["result"] != "agent finished workflow task" {
		t.Fatalf("node output = %#v", node.Output)
	}
	if node.Output["status"] != string(agenthost.StatusCompleted) {
		t.Fatalf("node output = %#v", node.Output)
	}
}

func TestWorkflowRunAutomationUsesInternalActionFallback(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	automationStore := automation.NewStore(t.TempDir())
	if err := automationStore.SetWhitelist(automation.WhitelistKey{
		Action:           "browser.open_url",
		ToolName:         "browser.open_url",
		DeviceID:         "local-mac",
		InputFingerprint: "https://example.com",
	}, true); err != nil {
		t.Fatal(err)
	}
	adapter := &recordingAutomationAdapter{receipt: automation.Receipt{Status: "success", Summary: "ok"}}
	server := &Server{
		store:                   store,
		disableWorkflowRunAsync: true,
		automationBridge: automation.NewBridge(automationStore, testPermissions{}, map[string]automation.Adapter{
			"browser.open_url": adapter,
		}),
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Automation fallback flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-open", Type: workflow.NodeAutomationAction, Title: "Open URL", Status: workflow.NodeStatusReady, Config: map[string]any{
				"internal_action": "browser.open_url",
				"url":             "https://example.com",
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-open", SourceNodeID: "node-start", TargetNodeID: "node-open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}

	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-open")
	if node.Output["capability"] != "browser.open_url" {
		t.Fatalf("node output = %#v", node.Output)
	}
	if node.Output["executed"] != true {
		t.Fatalf("node output = %#v", node.Output)
	}
	if len(adapter.previews) != 1 {
		t.Fatalf("adapter previews = %#v", adapter.previews)
	}
	if _, ok := adapter.previews[0].Parameters["internal_action"]; ok {
		t.Fatalf("preview parameters should not include internal_action: %#v", adapter.previews[0].Parameters)
	}
	if adapter.previews[0].Parameters["url"] != "https://example.com" {
		t.Fatalf("preview parameters = %#v", adapter.previews[0].Parameters)
	}
}

func TestWorkflowRunAutomationExecutedReflectsReceiptStatus(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	automationStore := automation.NewStore(t.TempDir())
	if err := automationStore.SetWhitelist(automation.WhitelistKey{
		Action:           "browser.open_url",
		ToolName:         "browser.open_url",
		DeviceID:         "local-mac",
		InputFingerprint: "https://example.com",
	}, true); err != nil {
		t.Fatal(err)
	}
	server := &Server{
		store:                   store,
		disableWorkflowRunAsync: true,
		automationBridge: automation.NewBridge(automationStore, testPermissions{}, map[string]automation.Adapter{
			"browser.open_url": statusAutomationAdapter{status: "failed", summary: "not opened"},
		}),
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Automation receipt flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-open", Type: workflow.NodeAutomationAction, Title: "Open URL", Status: workflow.NodeStatusReady, Config: map[string]any{
				"capability": "browser.open_url",
				"url":        "https://example.com",
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-open", SourceNodeID: "node-start", TargetNodeID: "node-open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-open")
	if node.Output["executed"] != false {
		t.Fatalf("node output = %#v", node.Output)
	}
	if node.Output["result_message"] != "not opened" {
		t.Fatalf("node output = %#v", node.Output)
	}
}

func TestResumeWorkflowRunAutomationExecutedReflectsReceiptStatus(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := &Server{
		store:                   store,
		disableWorkflowRunAsync: true,
		automationBridge: automation.NewBridge(automation.NewStore(t.TempDir()), testPermissions{}, map[string]automation.Adapter{
			"browser.open_url": statusAutomationAdapter{status: "failed", summary: "not opened"},
		}),
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Automation resume flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-open", Type: workflow.NodeAutomationAction, Title: "Open URL", Status: workflow.NodeStatusReady, Config: map[string]any{
				"capability": "browser.open_url",
				"url":        "https://example.com",
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-open", SourceNodeID: "node-start", TargetNodeID: "node-open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}
	snapshot, ok, err := server.ResumeWorkflowRunNode(context.Background(), run.ID, "node-open", workflow.ResumeNodeRequest{Approved: true})
	if err != nil || !ok {
		t.Fatalf("resume ok=%v err=%v", ok, err)
	}
	node := workflowRunNodeForTest(t, snapshot, "node-open")
	if node.Output["executed"] != false {
		t.Fatalf("node output = %#v", node.Output)
	}
	if node.Output["result_message"] != "not opened" {
		t.Fatalf("node output = %#v", node.Output)
	}
}

func TestResumeWorkflowRunAutomationConcurrentApprovedExecutesOnce(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	adapter := newBlockingAutomationAdapter(automation.Receipt{Status: "success", Summary: "opened"})
	server := &Server{
		store:                   store,
		disableWorkflowRunAsync: true,
		automationBridge: automation.NewBridge(automation.NewStore(t.TempDir()), testPermissions{}, map[string]automation.Adapter{
			"browser.open_url": adapter,
		}),
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Concurrent automation resume flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-open", Type: workflow.NodeAutomationAction, Title: "Open URL", Status: workflow.NodeStatusReady, Config: map[string]any{
				"capability": "browser.open_url",
				"url":        "https://example.com",
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-open", SourceNodeID: "node-start", TargetNodeID: "node-open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	if err := server.ExecuteWorkflowRun(context.Background(), run.ID); err != nil {
		t.Fatal(err)
	}

	results := make(chan error, 2)
	go func() {
		_, ok, err := server.ResumeWorkflowRunNode(context.Background(), run.ID, "node-open", workflow.ResumeNodeRequest{Approved: true})
		if err == nil && !ok {
			err = errString("resume did not find node")
		}
		results <- err
	}()
	select {
	case <-adapter.entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for first automation execution")
	}
	go func() {
		_, ok, err := server.ResumeWorkflowRunNode(context.Background(), run.ID, "node-open", workflow.ResumeNodeRequest{Approved: true})
		if err == nil && !ok {
			err = errString("resume did not find node")
		}
		results <- err
	}()
	close(adapter.release)

	var successCount, errorCount int
	for range 2 {
		select {
		case err := <-results:
			if err != nil {
				errorCount++
			} else {
				successCount++
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for resume results")
		}
	}
	if successCount != 1 || errorCount != 1 {
		t.Fatalf("resume results success=%d error=%d, want one each", successCount, errorCount)
	}
	if calls := adapter.CallCount(); calls != 1 {
		t.Fatalf("automation execute calls = %d, want 1", calls)
	}
}

func TestStartWorkflowRunAsyncDuplicateDoesNotLoseCancel(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	automationStore := automation.NewStore(t.TempDir())
	if err := automationStore.SetWhitelist(automation.WhitelistKey{
		Action:           "browser.open_url",
		ToolName:         "browser.open_url",
		DeviceID:         "local-mac",
		InputFingerprint: "https://example.com",
	}, true); err != nil {
		t.Fatal(err)
	}
	adapter := newCancelAwareAutomationAdapter()
	server := &Server{
		store: store,
		automationBridge: automation.NewBridge(automationStore, testPermissions{}, map[string]automation.Adapter{
			"browser.open_url": adapter,
		}),
	}
	created, err := server.CreateWorkflow(context.Background(), workflow.Workflow{
		Name: "Async cancel flow",
		Nodes: []workflow.Node{
			{ID: "node-start", Type: workflow.NodeTriggerManual, Title: "Start", Status: workflow.NodeStatusReady},
			{ID: "node-open", Type: workflow.NodeAutomationAction, Title: "Open URL", Status: workflow.NodeStatusReady, Config: map[string]any{
				"capability": "browser.open_url",
				"url":        "https://example.com",
			}},
		},
		Edges: []workflow.Edge{{ID: "edge-start-open", SourceNodeID: "node-start", TargetNodeID: "node-open"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	run, ok, err := server.CreateWorkflowRun(context.Background(), created.ID)
	if err != nil || !ok {
		t.Fatalf("run ok=%v err=%v", ok, err)
	}
	select {
	case <-adapter.entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for automation execution")
	}
	server.startWorkflowRunAsync(run.ID)
	time.Sleep(20 * time.Millisecond)
	cancelled, err := server.CancelWorkflowRun(context.Background(), run.ID)
	if err != nil || !cancelled {
		t.Fatalf("cancelled=%v err=%v", cancelled, err)
	}
	select {
	case <-adapter.done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for active execution to be cancelled")
	}
	snapshot, ok, err := server.GetWorkflowRun(context.Background(), run.ID)
	if err != nil || !ok {
		t.Fatalf("snapshot ok=%v err=%v", ok, err)
	}
	if snapshot.Status != workflow.RunStatusCancelled {
		t.Fatalf("run status = %q, want %q", snapshot.Status, workflow.RunStatusCancelled)
	}
}

type statusAutomationAdapter struct {
	status  string
	summary string
}

func (a statusAutomationAdapter) Execute(context.Context, automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{Status: a.status, Summary: a.summary}, nil
}

type recordingAutomationAdapter struct {
	receipt  automation.Receipt
	previews []automation.Preview
}

func (a *recordingAutomationAdapter) Execute(_ context.Context, preview automation.Preview) (automation.Receipt, error) {
	a.previews = append(a.previews, preview)
	return a.receipt, nil
}

type blockingAutomationAdapter struct {
	mu      sync.Mutex
	calls   int
	receipt automation.Receipt
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func newBlockingAutomationAdapter(receipt automation.Receipt) *blockingAutomationAdapter {
	return &blockingAutomationAdapter{
		receipt: receipt,
		entered: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (a *blockingAutomationAdapter) Execute(context.Context, automation.Preview) (automation.Receipt, error) {
	a.mu.Lock()
	a.calls++
	a.mu.Unlock()
	a.once.Do(func() { close(a.entered) })
	<-a.release
	return a.receipt, nil
}

func (a *blockingAutomationAdapter) CallCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls
}

type cancelAwareAutomationAdapter struct {
	entered chan struct{}
	done    chan struct{}
	once    sync.Once
}

func newCancelAwareAutomationAdapter() *cancelAwareAutomationAdapter {
	return &cancelAwareAutomationAdapter{
		entered: make(chan struct{}),
		done:    make(chan struct{}),
	}
}

func (a *cancelAwareAutomationAdapter) Execute(ctx context.Context, _ automation.Preview) (automation.Receipt, error) {
	a.once.Do(func() { close(a.entered) })
	<-ctx.Done()
	close(a.done)
	return automation.Receipt{Status: "failed", Summary: "cancelled", Error: ctx.Err().Error()}, ctx.Err()
}

func workflowRunNodeForTest(t *testing.T, run workflow.Run, nodeID string) workflow.RunNode {
	t.Helper()
	for _, node := range run.Nodes {
		if node.NodeID == nodeID {
			return node
		}
	}
	t.Fatalf("run node %q not found in %#v", nodeID, run.Nodes)
	return workflow.RunNode{}
}
