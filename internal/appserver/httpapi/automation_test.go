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
	intent       automation.Intent
	preview      automation.Preview
	toolErr      *tools.ToolError
	err          error
	auditEntries []automation.AuditEntry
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
	return b.auditEntries, nil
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

func TestListAutomationAuditHandlerIncludesFailedEntries(t *testing.T) {
	backend := &fakeAutomationBackend{auditEntries: []automation.AuditEntry{
		{ID: "audit-success", Status: "success"},
		{ID: "audit-failed", Status: "failed", Error: "permission denied"},
	}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/automation/audit", nil)

	ListAutomationAuditHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Audit []automation.AuditEntry `json:"audit"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Audit) != 2 {
		t.Fatalf("audit entries = %#v", resp.Audit)
	}
	if resp.Audit[1].ID != "audit-failed" || resp.Audit[1].Status != "failed" {
		t.Fatalf("failed audit entry missing: %#v", resp.Audit)
	}
}
