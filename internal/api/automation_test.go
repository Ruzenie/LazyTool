package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

func TestAutomationPreviewHandler(t *testing.T) {
	server := &Server{
		automationBridge: automation.NewBridge(
			automation.NewStore(t.TempDir()),
			testPermissions{},
			map[string]automation.Adapter{"browser.open_url": fakeAutomationAdapter{}},
		),
	}
	body := bytes.NewBufferString(`{"intent":{"capability":"browser.open_url","device_id":"local-mac","parameters":{"url":"https://example.com"}}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/automation/preview", body)
	rec := httptest.NewRecorder()
	server.CreateAutomationPreview(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Preview automation.Preview `json:"preview"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Preview.Action != "browser.open_url" {
		t.Fatalf("bad preview %#v", resp.Preview)
	}
}

func TestAutomationExecuteHandlerReturnsReceiptWithError(t *testing.T) {
	server := &Server{
		automationBridge: automation.NewBridge(
			automation.NewStore(t.TempDir()),
			testPermissions{},
			map[string]automation.Adapter{"browser.open_url": failingAutomationAdapter{}},
		),
	}
	preview, err := server.automationBridge.Preview(automation.Intent{
		Capability: "browser.open_url",
		DeviceID:   "local-mac",
		Parameters: map[string]string{"url": "https://example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}

	body := bytes.NewBufferString(`{"preview_id":"` + preview.ID + `","confirmed":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/automation/execute", body)
	rec := httptest.NewRecorder()
	server.ExecuteAutomation(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.Contains(contentType, "application/json") {
		t.Fatalf("content type %q", contentType)
	}
	var resp struct {
		Receipt automation.Receipt `json:"receipt"`
		Error   string             `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Receipt.ID != "receipt-1" {
		t.Fatalf("receipt not returned: %#v", resp.Receipt)
	}
	if resp.Error != "boom" {
		t.Fatalf("error not returned: %#v", resp)
	}
}

func TestQueueTaskRequiresDependencies(t *testing.T) {
	store, err := core.NewStore(t.TempDir() + "/tasks.db")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	tests := []struct {
		name   string
		server *Server
	}{
		{name: "nil server", server: nil},
		{name: "nil executor manager", server: &Server{store: store, bus: core.NewEventBus()}},
		{name: "nil store", server: &Server{execMgr: executors.NewManager(), bus: core.NewEventBus()}},
		{name: "nil event bus", server: &Server{execMgr: executors.NewManager(), store: store}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.server.QueueTask(context.Background(), "codex", "prompt", ""); err == nil {
				t.Fatal("expected dependency error")
			}
		})
	}
}

func TestQueueTaskPublishesFailedEventWhenSaveFails(t *testing.T) {
	store, err := core.NewStore(t.TempDir() + "/tasks.db")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	execMgr := executors.NewManager()
	execMgr.Register(successExecutor{})
	bus := core.NewEventBus()
	events := bus.Subscribe("task.completed")
	server := &Server{execMgr: execMgr, store: store, bus: bus}

	taskID, err := server.QueueTask(context.Background(), "success", "prompt", "")
	if err != nil {
		t.Fatal(err)
	}

	select {
	case ev := <-events:
		result, ok := ev.Payload.(executors.Result)
		if !ok {
			t.Fatalf("payload type %T", ev.Payload)
		}
		if result.TaskID != taskID {
			t.Fatalf("task id %q, want %q", result.TaskID, taskID)
		}
		if result.Status != "failed" {
			t.Fatalf("status %q, want failed", result.Status)
		}
		if !strings.Contains(result.Output, "save task result:") {
			t.Fatalf("output %q does not mention save failure", result.Output)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for task.completed")
	}
}

type testPermissions struct{}

func (testPermissions) Status() []automation.PermissionStatus { return nil }
func (testPermissions) Granted(automation.Permission) bool    { return true }

type fakeAutomationAdapter struct{}

func (fakeAutomationAdapter) Execute(rctx context.Context, preview automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{Status: "success", Summary: "ok"}, nil
}

type failingAutomationAdapter struct{}

func (failingAutomationAdapter) Execute(rctx context.Context, preview automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{ID: "receipt-1", Status: "failed", Summary: "failed", Error: "boom"}, errors.New("boom")
}

type successExecutor struct{}

func (successExecutor) Name() string           { return "success" }
func (successExecutor) Capabilities() []string { return nil }
func (successExecutor) Status() executors.ExecutorStatus {
	return executors.StatusReady
}
func (successExecutor) Execute(ctx context.Context, task executors.Task) (executors.Result, error) {
	return executors.Result{TaskID: task.ID, Output: "ok", Status: "success"}, nil
}
