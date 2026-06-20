package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type fakeProcessBackend struct {
	pid          int
	force        bool
	signal       string
	intent       automation.Intent
	executeReq   automation.ExecuteRequest
	preview      automation.Preview
	receipt      automation.Receipt
	signalCalled bool
}

func (b *fakeProcessBackend) SignalProcess(pid int, force bool) (string, error) {
	b.signalCalled = true
	b.pid = pid
	b.force = force
	if b.signal == "" {
		return "terminated", nil
	}
	return b.signal, nil
}

func (b *fakeProcessBackend) PreviewAutomation(_ context.Context, intent automation.Intent) (automation.Preview, *tools.ToolError, error) {
	b.intent = intent
	if b.preview.ID == "" {
		b.preview = automation.Preview{ID: "preview-process-kill", Action: intent.Capability}
	}
	return b.preview, nil, nil
}

func (b *fakeProcessBackend) RunAutomation(_ context.Context, req automation.ExecuteRequest) (automation.Receipt, *tools.ToolError, error) {
	b.executeReq = req
	if b.receipt.ID == "" {
		b.receipt = automation.Receipt{ID: "receipt-process-kill", Status: "success", Action: "process.kill", Summary: "sent"}
	}
	return b.receipt, nil, nil
}

func TestKillProcessHandler(t *testing.T) {
	backend := &fakeProcessBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/process/123/kill?signal=kill", nil)
	req = withRouteParam(req, "pid", "123")

	KillProcessHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.signalCalled {
		t.Fatal("direct SignalProcess should not be called by HTTP handler")
	}
	if backend.intent.Capability != "process.kill" || backend.intent.Parameters["pid"] != "123" || backend.intent.Parameters["force"] != "true" {
		t.Fatalf("intent = %#v", backend.intent)
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["status"] != "sent" || resp["signal"] != "killed" || resp["preview_id"] != "preview-process-kill" {
		t.Fatalf("resp = %#v", resp)
	}
}

func TestKillProcessHandlerUsesAutomationPreviewAndExecute(t *testing.T) {
	backend := &fakeProcessBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/process/123/kill?signal=kill", nil)
	req = withRouteParam(req, "pid", "123")

	KillProcessHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.signalCalled {
		t.Fatal("direct SignalProcess should not be called by HTTP handler")
	}
	if backend.intent.Capability != "process.kill" || backend.intent.Target != "123" {
		t.Fatalf("intent = %#v", backend.intent)
	}
	if backend.intent.Parameters["pid"] != "123" || backend.intent.Parameters["force"] != "true" {
		t.Fatalf("intent parameters = %#v", backend.intent.Parameters)
	}
	if backend.executeReq.PreviewID != "preview-process-kill" || !backend.executeReq.Confirmed {
		t.Fatalf("execute request = %#v", backend.executeReq)
	}
}

func withRouteParam(req *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
}
