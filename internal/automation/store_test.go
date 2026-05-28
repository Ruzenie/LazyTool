package automation

import (
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSavesAndGetsPreview(t *testing.T) {
	store := NewStore(t.TempDir())
	preview := Preview{
		ID:        "preview-1",
		Action:    "browser.open_url",
		DeviceID:  "local-mac",
		Risk:      RiskLow,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(time.Minute),
	}
	store.SavePreview(preview)
	got, ok := store.GetPreview("preview-1")
	if !ok {
		t.Fatal("expected preview")
	}
	if got.Action != "browser.open_url" {
		t.Fatalf("got action %s", got.Action)
	}
}

func TestStoreRejectsExpiredPreview(t *testing.T) {
	store := NewStore(t.TempDir())
	store.SavePreview(Preview{
		ID:        "expired",
		Action:    "browser.open_url",
		DeviceID:  "local-mac",
		CreatedAt: time.Now().Add(-2 * time.Minute),
		ExpiresAt: time.Now().Add(-time.Minute),
	})
	if _, ok := store.GetPreview("expired"); ok {
		t.Fatal("expired preview should not be returned")
	}
}

func TestWhitelistRoundTrip(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	key := WhitelistKey{Action: "browser.open_url", Target: "Google Chrome", DeviceID: "local-mac"}
	if store.IsWhitelisted(key) {
		t.Fatal("key should not be whitelisted yet")
	}
	if err := store.SetWhitelist(key, true); err != nil {
		t.Fatal(err)
	}
	reloaded := NewStore(dir)
	if !reloaded.IsWhitelisted(key) {
		t.Fatal("expected persisted whitelist")
	}
}

func TestAuditAppendPersists(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	entry := AuditEntry{
		ID:        "audit-1",
		PreviewID: "preview-1",
		Action:    "browser.open_url",
		DeviceID:  "local-mac",
		Risk:      RiskLow,
		Status:    "success",
		Summary:   "opened",
		CreatedAt: time.Now(),
	}
	if err := store.AppendAudit(entry); err != nil {
		t.Fatal(err)
	}
	reloaded := NewStore(dir)
	entries, err := reloaded.ListAudit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].ID != "audit-1" {
		t.Fatalf("unexpected audit entries: %#v", entries)
	}
	if filepath.Base(reloaded.auditPath()) != "automation_audit.json" {
		t.Fatalf("unexpected audit path %s", reloaded.auditPath())
	}
}
