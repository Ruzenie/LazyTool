package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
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

type testPermissions struct{}

func (testPermissions) Status() []automation.PermissionStatus { return nil }
func (testPermissions) Granted(automation.Permission) bool    { return true }

type fakeAutomationAdapter struct{}

func (fakeAutomationAdapter) Execute(rctx context.Context, preview automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{Status: "success", Summary: "ok"}, nil
}
