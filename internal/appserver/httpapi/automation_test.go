package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type fakeAutomationBackend struct {
	intent  automation.Intent
	preview automation.Preview
	toolErr *tools.ToolError
	err     error
}

func (b *fakeAutomationBackend) PreviewAutomation(_ context.Context, intent automation.Intent) (automation.Preview, *tools.ToolError, error) {
	b.intent = intent
	return b.preview, b.toolErr, b.err
}

func (b *fakeAutomationBackend) RunAutomation(context.Context, automation.ExecuteRequest) (automation.Receipt, *tools.ToolError, error) {
	return automation.Receipt{}, nil, nil
}

func (b *fakeAutomationBackend) AutomationPermissions() []automation.PermissionStatus {
	return nil
}

func (b *fakeAutomationBackend) AutomationAudit(int) ([]automation.AuditEntry, error) {
	return nil, nil
}

func (b *fakeAutomationBackend) HandleOCRCallback(_ context.Context, _ io.Reader) error {
	return nil
}

func TestCreateAutomationPreviewHandlerUsesBackend(t *testing.T) {
	backend := &fakeAutomationBackend{preview: automation.Preview{ID: "preview-1", Action: "browser.open_url"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/automation/preview", bytes.NewBufferString(`{"intent":{"capability":"browser.open_url","device_id":"local-mac","parameters":{"url":"https://example.com"}}}`))

	CreateAutomationPreviewHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.intent.Capability != "browser.open_url" {
		t.Fatalf("intent = %#v", backend.intent)
	}
	var resp struct {
		Preview automation.Preview `json:"preview"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Preview.ID != "preview-1" {
		t.Fatalf("preview = %#v", resp.Preview)
	}
}

func TestCreateAutomationPreviewHandlerWritesToolError(t *testing.T) {
	toolErr := tools.ErrInvalidInput
	backend := &fakeAutomationBackend{toolErr: &toolErr}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/automation/preview", bytes.NewBufferString(`{"intent":{"capability":"browser.open_url"}}`))

	CreateAutomationPreviewHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Error tools.ToolError `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error.Code != tools.ErrInvalidInput.Code {
		t.Fatalf("error = %#v", resp.Error)
	}
}
