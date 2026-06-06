package automation

import (
	"os"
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
	if _, ok := store.GetPreviewRaw("expired"); ok {
		t.Fatal("expired preview should be removed after lookup")
	}
}

func TestStoreGetPreviewRequiresExactID(t *testing.T) {
	store := NewStore(t.TempDir())
	store.SavePreview(Preview{
		ID:        "preview-1",
		Action:    "browser.open_url",
		DeviceID:  "local-mac",
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(time.Minute),
	})

	if _, ok := store.GetPreview("preview-1 "); ok {
		t.Fatal("preview id with trailing whitespace should not match")
	}
	if _, ok := store.GetPreview("preview"); ok {
		t.Fatal("partial preview id should not match")
	}
	if _, ok := store.GetPreview("preview-1"); !ok {
		t.Fatal("exact preview id should match")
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

func TestStoreWhitelistKeyIncludesToolFingerprintAndCallerScope(t *testing.T) {
	store := NewStore(t.TempDir())
	key := WhitelistKey{
		ToolName:         "browser.open_url",
		DeviceID:         "local-mac",
		CallerScope:      "agent:codex",
		InputFingerprint: "https://example.com",
	}
	if err := store.SetWhitelist(key, true); err != nil {
		t.Fatal(err)
	}
	if !store.IsWhitelisted(key) {
		t.Fatal("expected exact key to be whitelisted")
	}
	other := key
	other.InputFingerprint = "https://other.example.com"
	if store.IsWhitelisted(other) {
		t.Fatal("different input fingerprint should not be whitelisted")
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

func TestAppendAuditReturnsReadError(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	malformed := []byte("{not-json")
	if err := os.WriteFile(store.auditPath(), malformed, 0o644); err != nil {
		t.Fatal(err)
	}

	err := store.AppendAudit(AuditEntry{
		ID:        "audit-1",
		PreviewID: "preview-1",
		Action:    "browser.open_url",
		DeviceID:  "local-mac",
		Risk:      RiskLow,
		Status:    "success",
		Summary:   "opened",
		CreatedAt: time.Now(),
	})
	if err == nil {
		t.Fatal("expected malformed audit read error")
	}
	data, err := os.ReadFile(store.auditPath())
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(malformed) {
		t.Fatalf("audit file was overwritten: %q", string(data))
	}
}

func TestSetWhitelistRollbackOnSaveError(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)
	if err := os.Mkdir(store.whitelistPath(), 0o755); err != nil {
		t.Fatal(err)
	}

	key := WhitelistKey{Action: "browser.open_url", Target: "Google Chrome", DeviceID: "local-mac"}
	if err := store.SetWhitelist(key, true); err == nil {
		t.Fatal("expected whitelist save error")
	}
	if store.IsWhitelisted(key) {
		t.Fatal("key should not be whitelisted after failed save")
	}
}

func TestPreviewDefensiveCopies(t *testing.T) {
	store := NewStore(t.TempDir())
	preview := Preview{
		ID:          "preview-1",
		Action:      "browser.open_url",
		DeviceID:    "local-mac",
		Risk:        RiskLow,
		Permissions: []Permission{PermissionAutomation},
		Parameters:  map[string]string{"url": "https://example.com"},
		Input:       map[string]any{"url": "https://example.com"},
		CreatedAt:   time.Now(),
		ExpiresAt:   time.Now().Add(time.Minute),
	}

	store.SavePreview(preview)
	preview.Parameters["url"] = "https://mutated.example"
	preview.Input["url"] = "https://mutated.example"
	preview.Permissions[0] = PermissionShell

	got, ok := store.GetPreview("preview-1")
	if !ok {
		t.Fatal("expected preview")
	}
	if got.Parameters["url"] != "https://example.com" {
		t.Fatalf("stored parameter mutated: %s", got.Parameters["url"])
	}
	if got.Input["url"] != "https://example.com" {
		t.Fatalf("stored input mutated: %s", got.Input["url"])
	}
	if got.Permissions[0] != PermissionAutomation {
		t.Fatalf("stored permission mutated: %s", got.Permissions[0])
	}

	got.Parameters["url"] = "https://returned.example"
	got.Input["url"] = "https://returned.example"
	got.Permissions[0] = PermissionNetwork
	gotAgain, ok := store.GetPreview("preview-1")
	if !ok {
		t.Fatal("expected preview")
	}
	if gotAgain.Parameters["url"] != "https://example.com" {
		t.Fatalf("returned parameter mutated store: %s", gotAgain.Parameters["url"])
	}
	if gotAgain.Input["url"] != "https://example.com" {
		t.Fatalf("returned input mutated store: %s", gotAgain.Input["url"])
	}
	if gotAgain.Permissions[0] != PermissionAutomation {
		t.Fatalf("returned permission mutated store: %s", gotAgain.Permissions[0])
	}
}

func TestPreviewInputDefensiveCopiesNestedValues(t *testing.T) {
	store := NewStore(t.TempDir())
	preview := Preview{
		ID:       "preview-nested",
		Action:   "browser.open_url",
		DeviceID: "local-mac",
		Input: map[string]any{
			"object": map[string]any{
				"url":  "https://example.com",
				"tags": []any{"one", "two"},
			},
			"params": map[string]string{"query": "initial"},
			"names":  []string{"first", "second"},
		},
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(time.Minute),
	}

	store.SavePreview(preview)
	preview.Input["object"].(map[string]any)["url"] = "https://mutated.example"
	preview.Input["object"].(map[string]any)["tags"].([]any)[0] = "mutated"
	preview.Input["params"].(map[string]string)["query"] = "mutated"
	preview.Input["names"].([]string)[0] = "mutated"

	got, ok := store.GetPreview("preview-nested")
	if !ok {
		t.Fatal("expected preview")
	}
	if got.Input["object"].(map[string]any)["url"] != "https://example.com" {
		t.Fatalf("stored nested map mutated: %#v", got.Input["object"])
	}
	if got.Input["object"].(map[string]any)["tags"].([]any)[0] != "one" {
		t.Fatalf("stored nested slice mutated: %#v", got.Input["object"])
	}
	if got.Input["params"].(map[string]string)["query"] != "initial" {
		t.Fatalf("stored string map mutated: %#v", got.Input["params"])
	}
	if got.Input["names"].([]string)[0] != "first" {
		t.Fatalf("stored string slice mutated: %#v", got.Input["names"])
	}

	got.Input["object"].(map[string]any)["url"] = "https://returned.example"
	got.Input["object"].(map[string]any)["tags"].([]any)[0] = "returned"
	got.Input["params"].(map[string]string)["query"] = "returned"
	got.Input["names"].([]string)[0] = "returned"

	gotAgain, ok := store.GetPreview("preview-nested")
	if !ok {
		t.Fatal("expected preview")
	}
	if gotAgain.Input["object"].(map[string]any)["url"] != "https://example.com" {
		t.Fatalf("returned nested map mutated store: %#v", gotAgain.Input["object"])
	}
	if gotAgain.Input["object"].(map[string]any)["tags"].([]any)[0] != "one" {
		t.Fatalf("returned nested slice mutated store: %#v", gotAgain.Input["object"])
	}
	if gotAgain.Input["params"].(map[string]string)["query"] != "initial" {
		t.Fatalf("returned string map mutated store: %#v", gotAgain.Input["params"])
	}
	if gotAgain.Input["names"].([]string)[0] != "first" {
		t.Fatalf("returned string slice mutated store: %#v", gotAgain.Input["names"])
	}
}
