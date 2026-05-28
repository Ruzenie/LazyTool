package automation

import (
	"context"
	"errors"
	"testing"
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
	if _, ok := store.GetPreview(preview.ID); !ok {
		t.Fatal("preview should be stored")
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
	if !store.IsWhitelisted(WhitelistKey{Action: "browser.open_url", Target: "", DeviceID: "local-mac"}) {
		t.Fatal("low risk action should be whitelisted when requested")
	}
}
