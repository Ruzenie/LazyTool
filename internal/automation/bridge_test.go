package automation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakePermissionChecker struct {
	status map[Permission]bool
}

func (c fakePermissionChecker) Status() []PermissionStatus {
	result := []PermissionStatus{}
	for _, permission := range []Permission{PermissionAccessibility, PermissionAutomation, PermissionShell, PermissionNetwork} {
		granted := c.status[permission]
		reason := ""
		if !granted {
			reason = "missing"
		}
		result = append(result, PermissionStatus{Name: permission, Granted: granted, Reason: reason})
	}
	return result
}

func (c fakePermissionChecker) Granted(permission Permission) bool {
	return c.status[permission]
}

type fakeAdapter struct {
	receipt Receipt
	err     error
}

func (a fakeAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	if a.err != nil {
		return Receipt{}, a.err
	}
	a.receipt.PreviewID = preview.ID
	a.receipt.Action = preview.Action
	a.receipt.Target = preview.Target
	a.receipt.DeviceID = preview.DeviceID
	a.receipt.Risk = preview.Risk
	return a.receipt, nil
}

type recordingBridgeAdapter struct {
	previews []Preview
}

func (a *recordingBridgeAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	a.previews = append(a.previews, clonePreview(preview))
	return Receipt{Status: "success", Summary: "executed " + preview.Summary}, nil
}

func TestBridgePreviewRequiresLocalDevice(t *testing.T) {
	bridge := NewBridge(NewStore(t.TempDir()), fakePermissionChecker{status: map[Permission]bool{}}, nil)
	_, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "remote-1"})
	if !errors.Is(err, ErrRemoteDeviceUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestBridgePreviewBuildsConfirmation(t *testing.T) {
	store := NewStore(t.TempDir())
	checker := fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}
	bridge := NewBridge(store, checker, nil)
	preview, err := bridge.Preview(Intent{
		Capability: "browser.open_url",
		Target:     "Google Chrome",
		DeviceID:   "local-mac",
		Parameters: map[string]string{"url": "https://example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if preview.Action != "browser.open_url" || !preview.RequiresConfirmation || !preview.AllowWhitelist {
		t.Fatalf("bad preview: %#v", preview)
	}
	if preview.ToolName != "browser.open_url" {
		t.Fatalf("tool name = %q", preview.ToolName)
	}
	if preview.InputFingerprint != "https://example.com" {
		t.Fatalf("input fingerprint = %q", preview.InputFingerprint)
	}
	wantInput := map[string]any{"target": "Google Chrome", "url": "https://example.com"}
	if !reflect.DeepEqual(preview.Input, wantInput) {
		t.Fatalf("input = %#v, want %#v", preview.Input, wantInput)
	}
	if _, ok := store.GetPreview(preview.ID); !ok {
		t.Fatal("preview should be stored")
	}
}

func TestBridgePreviewRejectsNonHTTPBrowserURL(t *testing.T) {
	store := NewStore(t.TempDir())
	checker := fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}
	bridge := NewBridge(store, checker, nil)

	_, err := bridge.Preview(Intent{
		Capability: "browser.open_url",
		DeviceID:   "local-mac",
		Parameters: map[string]string{"url": "file:///etc/passwd"},
	})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid input for non-http URL, got %v", err)
	}
}

func TestBridgeShortcutRunRequiresConfirmationEvenWhenRememberRequested(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionShell:      true,
		PermissionAutomation: true,
	}}, map[string]Adapter{
		"shortcut.run": fakeAdapter{receipt: Receipt{Status: "success", Summary: "ran"}},
	})
	intent := Intent{Capability: "shortcut.run", DeviceID: "local-mac", Target: "Daily Review"}

	preview, err := bridge.Preview(intent)
	if err != nil {
		t.Fatal(err)
	}
	if preview.AllowWhitelist || !preview.RequiresConfirmation {
		t.Fatalf("shortcut preview should require confirmation and disallow whitelist: %#v", preview)
	}
	if _, err := bridge.Execute(context.Background(), ExecuteRequest{
		PreviewID:          preview.ID,
		Confirmed:          true,
		RememberForLowRisk: true,
	}); err != nil {
		t.Fatal(err)
	}

	again, err := bridge.Preview(intent)
	if err != nil {
		t.Fatal(err)
	}
	if again.Whitelisted || again.AllowWhitelist || !again.RequiresConfirmation {
		t.Fatalf("shortcut preview should not be whitelisted: %#v", again)
	}
}

func TestBridgeProcessKillRequiresConfirmationAndAudits(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionShell: true,
	}}, map[string]Adapter{
		"process.kill": fakeAdapter{receipt: Receipt{Status: "success", Summary: "sent TERM to PID 123"}},
	})
	intent := Intent{
		Capability: "process.kill",
		DeviceID:   "local-mac",
		Target:     "123",
		Parameters: map[string]string{"pid": "123", "force": "false", "name": "PreviewApp"},
	}

	preview, err := bridge.Preview(intent)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Risk != RiskHigh || !preview.RequiresConfirmation || preview.AllowWhitelist {
		t.Fatalf("process kill should be high risk confirmation-only: %#v", preview)
	}
	if preview.Summary == "" || !strings.Contains(preview.Summary, "123") {
		t.Fatalf("summary should include pid: %#v", preview)
	}
	if _, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID}); !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("expected confirmation required, got %v", err)
	}

	receipt, err := bridge.Execute(context.Background(), ExecuteRequest{
		PreviewID:          preview.ID,
		Confirmed:          true,
		RememberForLowRisk: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" || receipt.Action != "process.kill" {
		t.Fatalf("receipt = %#v", receipt)
	}
	audit, err := store.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit) != 1 || audit[0].Action != "process.kill" || audit[0].Status != "success" {
		t.Fatalf("audit = %#v", audit)
	}
	if store.IsWhitelisted(WhitelistKey{
		Action:           "process.kill",
		Target:           "123",
		DeviceID:         "local-mac",
		ToolName:         "process.kill",
		InputFingerprint: "123:false",
	}) {
		t.Fatal("process kill must not be whitelisted")
	}
}

func TestBridgeWhitelistUsesInputFingerprint(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})

	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true, RememberForLowRisk: true}); err != nil {
		t.Fatal(err)
	}

	other, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://other.example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if other.Whitelisted || !other.RequiresConfirmation {
		t.Fatalf("different input fingerprint should require confirmation: %#v", other)
	}
}

func TestIntentFingerprint(t *testing.T) {
	tests := []struct {
		name   string
		intent Intent
		want   string
	}{
		{
			name: "browser url parses and preserves path/query case",
			intent: Intent{
				Capability: "browser.open_url",
				Parameters: map[string]string{"url": " HTTPS://Example.COM/Mixed Path?Q=Value "},
			},
			want: "https://example.com/Mixed%20Path?Q=Value",
		},
		{
			name:   "macos open app lowercases trimmed target",
			intent: Intent{Capability: "macos.open_app", Target: "  Safari  "},
			want:   "safari",
		},
		{
			name:   "shortcut lowercases trimmed target",
			intent: Intent{Capability: "shortcut.run", Target: "  Daily Review  "},
			want:   "daily review",
		},
		{
			name:   "frontmost uses constant",
			intent: Intent{Capability: "macos.read_frontmost_context"},
			want:   "frontmost",
		},
		{
			name: "dev concatenates trimmed values",
			intent: Intent{
				Capability: "dev.run_cli_task",
				Target:     " codex ",
				Parameters: map[string]string{"workdir": " /tmp/project ", "prompt": " run tests "},
			},
			want: "codex:/tmp/project:run tests",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := intentFingerprint(tt.intent); got != tt.want {
				t.Fatalf("intentFingerprint() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBridgeExecuteRequiresConfirmation(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: false})
	if !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestBridgeExecuteRequiresExactPreviewIDAndDoesNotCallAdapter(t *testing.T) {
	adapter := &recordingBridgeAdapter{}
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{"browser.open_url": adapter})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}

	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID + "-changed", Confirmed: true})
	if !errors.Is(err, ErrPreviewNotFound) {
		t.Fatalf("got %v", err)
	}
	if len(adapter.previews) != 0 {
		t.Fatalf("adapter should not be called for wrong preview id: %#v", adapter.previews)
	}
}

func TestBridgeExecuteUsesStoredPreviewNotMutatedReturnedPreview(t *testing.T) {
	adapter := &recordingBridgeAdapter{}
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{"browser.open_url": adapter})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	preview.Parameters["url"] = "https://mutated.example"
	preview.Input["url"] = "https://mutated.example"
	if _, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://other.example.com"}}); err != nil {
		t.Fatal(err)
	}

	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(adapter.previews) != 1 {
		t.Fatalf("adapter calls = %d", len(adapter.previews))
	}
	executed := adapter.previews[0]
	if executed.ID != preview.ID || executed.Parameters["url"] != "https://example.com" || executed.Input["url"] != "https://example.com" || executed.InputFingerprint != "https://example.com" {
		t.Fatalf("executed preview = %#v", executed)
	}
}

func TestBridgeExecuteExpiredPreviewReturnsNotFoundAndDoesNotCallAdapter(t *testing.T) {
	adapter := &recordingBridgeAdapter{}
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{"browser.open_url": adapter})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	preview.ExpiresAt = time.Now().Add(-time.Minute)
	store.SavePreview(preview)

	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if !errors.Is(err, ErrPreviewNotFound) {
		t.Fatalf("got %v", err)
	}
	if len(adapter.previews) != 0 {
		t.Fatalf("adapter should not be called for expired preview: %#v", adapter.previews)
	}
}

func TestBridgeExecuteRequiresConfirmationWhenWhitelistRevokedAfterPreview(t *testing.T) {
	store := NewStore(t.TempDir())
	key := WhitelistKey{
		Action:           "browser.open_url",
		Target:           "",
		DeviceID:         "local-mac",
		ToolName:         "browser.open_url",
		InputFingerprint: "https://example.com",
	}
	if err := store.SetWhitelist(key, true); err != nil {
		t.Fatal(err)
	}
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if !preview.Whitelisted || preview.RequiresConfirmation {
		t.Fatalf("expected whitelisted preview without confirmation: %#v", preview)
	}
	if err := store.SetWhitelist(key, false); err != nil {
		t.Fatal(err)
	}
	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: false})
	if !errors.Is(err, ErrConfirmationRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestBridgeExecuteSuccessAudits(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true, RememberForLowRisk: true})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" {
		t.Fatalf("receipt status %s", receipt.Status)
	}
	audit, err := store.ListAudit(10)
	if err != nil || len(audit) != 1 {
		t.Fatalf("audit err=%v entries=%#v", err, audit)
	}
	if !store.IsWhitelisted(WhitelistKey{
		Action:           "browser.open_url",
		Target:           "",
		DeviceID:         "local-mac",
		ToolName:         "browser.open_url",
		InputFingerprint: "https://example.com",
	}) {
		t.Fatal("low risk action should be whitelisted with tool metadata")
	}
}

func TestBridgeWhitelistedExecuteWithoutConfirmationAuditsPreviewID(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})
	first, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: first.ID, Confirmed: true, RememberForLowRisk: true}); err != nil {
		t.Fatal(err)
	}
	second, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	if !second.Whitelisted || second.RequiresConfirmation {
		t.Fatalf("expected whitelisted preview without confirmation: %#v", second)
	}

	receipt, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: second.ID, Confirmed: false})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.PreviewID != second.ID {
		t.Fatalf("receipt preview id = %q, want %q", receipt.PreviewID, second.ID)
	}
	audit, err := store.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit) < 2 || audit[0].PreviewID != second.ID {
		t.Fatalf("latest audit should use second preview id: %#v", audit)
	}
}

func TestBridgeExecuteAuditsPreviewMetadata(t *testing.T) {
	store := NewStore(t.TempDir())
	preview := Preview{
		ID:               "preview-metadata",
		Action:           "browser.open_url",
		ToolName:         "browser.open_url",
		DeviceID:         "local-mac",
		Risk:             RiskLow,
		Permissions:      []Permission{PermissionAutomation, PermissionNetwork},
		InputFingerprint: "fingerprint-1",
		CallerType:       "agent",
		CallerID:         "codex",
		CallerScope:      "agent:codex",
		CreatedAt:        time.Now(),
		ExpiresAt:        time.Now().Add(time.Minute),
	}
	store.SavePreview(preview)
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})

	_, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}

	audit, err := store.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(audit))
	}
	entry := audit[0]
	if entry.ToolName != preview.ToolName {
		t.Fatalf("tool name = %q, want %q", entry.ToolName, preview.ToolName)
	}
	if entry.InputFingerprint != preview.InputFingerprint {
		t.Fatalf("input fingerprint = %q, want %q", entry.InputFingerprint, preview.InputFingerprint)
	}
	if entry.CallerType != preview.CallerType {
		t.Fatalf("caller type = %q, want %q", entry.CallerType, preview.CallerType)
	}
	if entry.CallerID != preview.CallerID {
		t.Fatalf("caller id = %q, want %q", entry.CallerID, preview.CallerID)
	}
	if entry.CallerScope != preview.CallerScope {
		t.Fatalf("caller scope = %q, want %q", entry.CallerScope, preview.CallerScope)
	}
}

func TestBridgeExecuteReturnsAuditAppendErrorWithReceipt(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := os.WriteFile(filepath.Join(dir, "automation_audit.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{ID: "receipt-1", Status: "success", Summary: "opened", CreatedAt: time.Now()}},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if err == nil || !strings.Contains(err.Error(), "append automation audit") {
		t.Fatalf("expected audit append error, got %v", err)
	}
	if receipt.ID == "" || receipt.PreviewID != preview.ID || receipt.Status != "success" {
		t.Fatalf("receipt should be populated: %#v", receipt)
	}
}

func TestBridgeExecuteDoesNotWhitelistFailedExecution(t *testing.T) {
	store := NewStore(t.TempDir())
	adapterErr := errors.New("adapter failed")
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{err: adapterErr},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true, RememberForLowRisk: true})
	if !errors.Is(err, adapterErr) {
		t.Fatalf("expected adapter error, got %v", err)
	}
	if store.IsWhitelisted(WhitelistKey{
		Action:           "browser.open_url",
		Target:           "",
		DeviceID:         "local-mac",
		ToolName:         "browser.open_url",
		InputFingerprint: "https://example.com",
	}) {
		t.Fatal("failed action should not be whitelisted")
	}
}

func TestBridgeExecuteReturnsWhitelistPersistenceErrorWithReceipt(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := os.Mkdir(filepath.Join(dir, "automation_whitelist.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{ID: "receipt-1", Status: "success", Summary: "opened", CreatedAt: time.Now()}},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true, RememberForLowRisk: true})
	if err == nil || !strings.Contains(err.Error(), "set automation whitelist") {
		t.Fatalf("expected whitelist persistence error, got %v", err)
	}
	if receipt.ID == "" || receipt.PreviewID != preview.ID || receipt.Status != "success" {
		t.Fatalf("receipt should be populated: %#v", receipt)
	}
}

func TestBridgeExecuteRejectsStoredUnsupportedPreview(t *testing.T) {
	store := NewStore(t.TempDir())
	store.SavePreview(Preview{ID: "preview-unsupported", Action: "unsupported.action", DeviceID: "local-mac", ExpiresAt: time.Now().Add(time.Minute)})
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{}}, map[string]Adapter{
		"unsupported.action": fakeAdapter{receipt: Receipt{Status: "success", Summary: "ran"}},
	})
	_, err := bridge.Execute(context.Background(), ExecuteRequest{PreviewID: "preview-unsupported", Confirmed: true})
	if !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("got %v", err)
	}
}

func TestBridgeExecuteRechecksPermissions(t *testing.T) {
	store := NewStore(t.TempDir())
	status := map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}
	checker := fakePermissionChecker{status: status}
	bridge := NewBridge(store, checker, map[string]Adapter{
		"browser.open_url": fakeAdapter{receipt: Receipt{Status: "success", Summary: "opened"}},
	})
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	status[PermissionNetwork] = false
	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if !errors.Is(err, ErrPermissionRequired) {
		t.Fatalf("got %v", err)
	}
}

func TestBridgeNilDependenciesReturnControlledErrors(t *testing.T) {
	var nilBridge *Bridge
	if _, err := nilBridge.Preview(Intent{Capability: "browser.open_url"}); !errors.Is(err, ErrBridgeNotConfigured) {
		t.Fatalf("nil bridge preview err=%v", err)
	}
	if _, err := nilBridge.Execute(context.Background(), ExecuteRequest{}); !errors.Is(err, ErrBridgeNotConfigured) {
		t.Fatalf("nil bridge execute err=%v", err)
	}
	if _, err := nilBridge.Audit(10); !errors.Is(err, ErrBridgeNotConfigured) {
		t.Fatalf("nil bridge audit err=%v", err)
	}
	if permissions := nilBridge.Permissions(); len(permissions) != 0 {
		t.Fatalf("nil bridge permissions=%#v", permissions)
	}

	bridge := NewBridge(nil, nil, nil)
	if _, err := bridge.Preview(Intent{Capability: "browser.open_url"}); !errors.Is(err, ErrBridgeNotConfigured) {
		t.Fatalf("unconfigured bridge preview err=%v", err)
	}
	if _, err := bridge.Execute(context.Background(), ExecuteRequest{}); !errors.Is(err, ErrBridgeNotConfigured) {
		t.Fatalf("unconfigured bridge execute err=%v", err)
	}
	if _, err := bridge.Audit(10); !errors.Is(err, ErrBridgeNotConfigured) {
		t.Fatalf("unconfigured bridge audit err=%v", err)
	}
	if permissions := bridge.Permissions(); len(permissions) != 0 {
		t.Fatalf("unconfigured bridge permissions=%#v", permissions)
	}
}

func TestBridgeExecuteWithNilAdaptersReturnsUnsupportedCapability(t *testing.T) {
	store := NewStore(t.TempDir())
	bridge := NewBridge(store, fakePermissionChecker{status: map[Permission]bool{
		PermissionAutomation: true,
		PermissionNetwork:    true,
	}}, nil)
	preview, err := bridge.Preview(Intent{Capability: "browser.open_url", DeviceID: "local-mac", Parameters: map[string]string{"url": "https://example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = bridge.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if !errors.Is(err, ErrUnsupportedCapability) {
		t.Fatalf("got %v", err)
	}
}
