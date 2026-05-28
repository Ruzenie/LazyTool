# Automation Bridge Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the v1 Automation Bridge so LazyTool can preview, confirm, execute, receipt, and audit controlled external app actions on the local Mac.

**Architecture:** Add a focused Go `internal/automation` package that owns intent planning, risk policy, permissions, adapter routing, whitelisting, and audit logging. Expose preview/execute/permissions/audit APIs through the existing Go server, then extend the SwiftUI Agent surface to show external-action preview cards and receipts before execution.

**Tech Stack:** Go backend with chi HTTP routes, existing executor/task infrastructure, macOS `open`/`osascript`/`shortcuts` command adapters, SwiftUI macOS frontend, existing `APIClient` and `AppAgentViewModel` patterns.

---

## Scope Check

This plan implements v1 only:

- `macos.open_app`
- `macos.read_frontmost_context`
- `browser.open_url`
- `dev.run_cli_task`
- `lark.open_search`
- `shortcut.run`
- preview -> confirm -> execute -> receipt -> audit
- local Mac only, with `device_id` accepted but constrained to `local-mac`

The spec's v2-v6 route remains documented but is not implemented in this plan.

## File Structure

### Backend Files

- Create `internal/automation/types.go`: shared request, preview, receipt, risk, permission, and audit types.
- Create `internal/automation/policy.go`: supported action registry, risk classification, confirmation rules, and permission mapping.
- Create `internal/automation/policy_test.go`: table tests for action validation, risk, confirmation, and high-risk whitelist rejection.
- Create `internal/automation/store.go`: in-memory preview store plus JSON audit and whitelist persistence under user config directory.
- Create `internal/automation/store_test.go`: preview expiration, whitelist lookup, audit append tests.
- Create `internal/automation/adapters.go`: adapter interfaces, command runner abstraction, adapter registry, and command-based macOS/browser/shortcut adapters.
- Create `internal/automation/adapters_test.go`: mock command runner tests for open app, open URL, Shortcut, and Feishu search.
- Create `internal/automation/bridge.go`: planner/executor service that creates previews and executes confirmed previews.
- Create `internal/automation/bridge_test.go`: service-level tests for permission required, confirmation required, whitelist, adapter success/failure, audit writes.
- Create `internal/api/automation.go`: HTTP handlers for preview, execute, permissions, whitelist, and audit.
- Modify `internal/api/router.go`: register automation routes.
- Modify `internal/api/router.go`: initialize the bridge with exec manager, store, config paths, and command adapters.
- Modify `internal/api/agent.go`: allow `automation_request` actions and normalize user intents into previewable automation actions.

### Swift Files

- Modify `macos/LazyTool/Services/APIClient.swift`: add Automation models and API methods.
- Modify `macos/LazyTool/ViewModels/AppAgentViewModel.swift`: persist automation previews/receipts per message action.
- Modify `macos/LazyTool/ViewModels/AppState.swift`: handle `automation_request` by creating previews, and execute confirmed previews.
- Modify `macos/LazyTool/Views/Agent/AgentHomeView.swift`: render Automation preview cards and receipt states.
- Modify `macos/LazyTool/Views/Settings/SettingsView.swift`: add a compact Automation section for permissions, whitelist, and recent audit entries.

---

### Task 1: Backend Automation Domain and Policy

**Files:**
- Create: `internal/automation/types.go`
- Create: `internal/automation/policy.go`
- Create: `internal/automation/policy_test.go`

- [x] **Step 1: Create failing policy tests**

Create `internal/automation/policy_test.go`:

```go
package automation

import "testing"

func TestPolicyForSupportedActions(t *testing.T) {
	tests := []struct {
		action       string
		risk         RiskLevel
		permissions  []Permission
		canWhitelist bool
	}{
		{"macos.open_app", RiskLow, []Permission{PermissionAutomation}, true},
		{"macos.read_frontmost_context", RiskMedium, []Permission{PermissionAccessibility}, true},
		{"browser.open_url", RiskLow, []Permission{PermissionAutomation, PermissionNetwork}, true},
		{"dev.run_cli_task", RiskMedium, []Permission{PermissionShell}, true},
		{"lark.open_search", RiskMedium, []Permission{PermissionAutomation, PermissionAccessibility}, true},
		{"shortcut.run", RiskLow, []Permission{PermissionShell, PermissionAutomation}, true},
	}
	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			policy, ok := PolicyFor(tt.action)
			if !ok {
				t.Fatalf("expected policy for %s", tt.action)
			}
			if policy.Risk != tt.risk {
				t.Fatalf("risk: got %s want %s", policy.Risk, tt.risk)
			}
			if policy.CanWhitelist != tt.canWhitelist {
				t.Fatalf("can whitelist: got %v want %v", policy.CanWhitelist, tt.canWhitelist)
			}
			if len(policy.Permissions) != len(tt.permissions) {
				t.Fatalf("permissions: got %#v want %#v", policy.Permissions, tt.permissions)
			}
			for index := range tt.permissions {
				if policy.Permissions[index] != tt.permissions[index] {
					t.Fatalf("permission[%d]: got %s want %s", index, policy.Permissions[index], tt.permissions[index])
				}
			}
		})
	}
}

func TestPolicyRejectsUnsupportedAction(t *testing.T) {
	if _, ok := PolicyFor("shell.arbitrary"); ok {
		t.Fatal("unsupported arbitrary shell action must not have a policy")
	}
}

func TestHighRiskCannotBeWhitelisted(t *testing.T) {
	policy := ActionPolicy{Action: "macos.click_submit", Risk: RiskHigh, CanWhitelist: true}
	if policy.AllowsWhitelist() {
		t.Fatal("high risk actions must never allow whitelist execution")
	}
}

func TestRequiresConfirmation(t *testing.T) {
	low := ActionPolicy{Action: "browser.open_url", Risk: RiskLow, CanWhitelist: true}
	if !low.RequiresConfirmation(false) {
		t.Fatal("low risk without whitelist should require confirmation")
	}
	if low.RequiresConfirmation(true) {
		t.Fatal("low risk with whitelist should not require confirmation")
	}
	high := ActionPolicy{Action: "send.message", Risk: RiskHigh, CanWhitelist: false}
	if !high.RequiresConfirmation(true) {
		t.Fatal("high risk should require confirmation even if caller claims whitelist")
	}
}
```

- [x] **Step 2: Run policy tests and verify they fail**

Run:

```bash
go test ./internal/automation -run 'TestPolicy' -count=1
```

Expected: FAIL because `internal/automation` and the policy types do not exist.

- [x] **Step 3: Add automation types**

Create `internal/automation/types.go`:

```go
package automation

import "time"

type RiskLevel string

const (
	RiskLow    RiskLevel = "low"
	RiskMedium RiskLevel = "medium"
	RiskHigh   RiskLevel = "high"
)

type Permission string

const (
	PermissionAccessibility  Permission = "accessibility"
	PermissionAutomation     Permission = "automation"
	PermissionScreenRecording Permission = "screen_recording"
	PermissionShell          Permission = "shell"
	PermissionNetwork        Permission = "network"
)

type Intent struct {
	Capability string            `json:"capability"`
	Target     string            `json:"target,omitempty"`
	DeviceID   string            `json:"device_id,omitempty"`
	Parameters map[string]string `json:"parameters,omitempty"`
}

type Preview struct {
	ID                   string            `json:"id"`
	Action               string            `json:"action"`
	Target               string            `json:"target,omitempty"`
	DeviceID             string            `json:"device_id"`
	Risk                 RiskLevel         `json:"risk"`
	Permissions          []Permission      `json:"permissions"`
	Summary              string            `json:"summary"`
	Parameters           map[string]string `json:"parameters,omitempty"`
	RequiresConfirmation bool              `json:"requires_confirmation"`
	AllowWhitelist       bool              `json:"allow_whitelist"`
	Whitelisted          bool              `json:"whitelisted"`
	CreatedAt            time.Time         `json:"created_at"`
	ExpiresAt            time.Time         `json:"expires_at"`
}

type Receipt struct {
	ID         string    `json:"id"`
	PreviewID  string    `json:"preview_id"`
	Status     string    `json:"status"`
	Action     string    `json:"action"`
	Target     string    `json:"target,omitempty"`
	DeviceID   string    `json:"device_id"`
	Summary    string    `json:"summary"`
	DurationMS int64     `json:"duration_ms"`
	Risk       RiskLevel `json:"risk"`
	Error      string    `json:"error,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type AuditEntry struct {
	ID        string            `json:"id"`
	PreviewID string            `json:"preview_id"`
	Action    string            `json:"action"`
	Target    string            `json:"target,omitempty"`
	DeviceID  string            `json:"device_id"`
	Risk      RiskLevel         `json:"risk"`
	Status    string            `json:"status"`
	Summary   string            `json:"summary"`
	Error     string            `json:"error,omitempty"`
	Params    map[string]string `json:"params,omitempty"`
	CreatedAt time.Time         `json:"created_at"`
}

type PermissionStatus struct {
	Name    Permission `json:"name"`
	Granted bool       `json:"granted"`
	Reason  string     `json:"reason,omitempty"`
}
```

- [x] **Step 4: Add policy registry**

Create `internal/automation/policy.go`:

```go
package automation

type ActionPolicy struct {
	Action       string
	Risk         RiskLevel
	Permissions  []Permission
	CanWhitelist bool
}

func (p ActionPolicy) AllowsWhitelist() bool {
	return p.CanWhitelist && p.Risk != RiskHigh
}

func (p ActionPolicy) RequiresConfirmation(whitelisted bool) bool {
	if p.Risk == RiskHigh {
		return true
	}
	return !whitelisted
}

var policies = map[string]ActionPolicy{
	"macos.open_app": {
		Action:       "macos.open_app",
		Risk:         RiskLow,
		Permissions:  []Permission{PermissionAutomation},
		CanWhitelist: true,
	},
	"macos.read_frontmost_context": {
		Action:       "macos.read_frontmost_context",
		Risk:         RiskMedium,
		Permissions:  []Permission{PermissionAccessibility},
		CanWhitelist: true,
	},
	"browser.open_url": {
		Action:       "browser.open_url",
		Risk:         RiskLow,
		Permissions:  []Permission{PermissionAutomation, PermissionNetwork},
		CanWhitelist: true,
	},
	"dev.run_cli_task": {
		Action:       "dev.run_cli_task",
		Risk:         RiskMedium,
		Permissions:  []Permission{PermissionShell},
		CanWhitelist: true,
	},
	"lark.open_search": {
		Action:       "lark.open_search",
		Risk:         RiskMedium,
		Permissions:  []Permission{PermissionAutomation, PermissionAccessibility},
		CanWhitelist: true,
	},
	"shortcut.run": {
		Action:       "shortcut.run",
		Risk:         RiskLow,
		Permissions:  []Permission{PermissionShell, PermissionAutomation},
		CanWhitelist: true,
	},
}

func PolicyFor(action string) (ActionPolicy, bool) {
	policy, ok := policies[action]
	return policy, ok
}

func SupportedActions() []string {
	return []string{
		"macos.open_app",
		"macos.read_frontmost_context",
		"browser.open_url",
		"dev.run_cli_task",
		"lark.open_search",
		"shortcut.run",
	}
}
```

- [x] **Step 5: Run policy tests**

Run:

```bash
go test ./internal/automation -run 'TestPolicy|TestHighRisk|TestRequires' -count=1
```

Expected: PASS.

- [x] **Step 6: Commit domain policy**

```bash
git add internal/automation/types.go internal/automation/policy.go internal/automation/policy_test.go
git commit -m "feat: add automation policy model"
```

---

### Task 2: Preview Store, Whitelist, and Audit Log

**Files:**
- Create: `internal/automation/store.go`
- Create: `internal/automation/store_test.go`

- [x] **Step 1: Create failing store tests**

Create `internal/automation/store_test.go`:

```go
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
```

- [x] **Step 2: Run store tests and verify they fail**

Run:

```bash
go test ./internal/automation -run 'TestStore|TestWhitelist|TestAudit' -count=1
```

Expected: FAIL because `NewStore` and store methods do not exist.

- [x] **Step 3: Add store implementation**

Create `internal/automation/store.go`:

```go
package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type WhitelistKey struct {
	Action  string `json:"action"`
	Target  string `json:"target"`
	DeviceID string `json:"device_id"`
}

type Store struct {
	mu        sync.Mutex
	dir       string
	previews  map[string]Preview
	whitelist map[WhitelistKey]bool
}

func NewStore(dir string) *Store {
	store := &Store{
		dir:       dir,
		previews:  map[string]Preview{},
		whitelist: map[WhitelistKey]bool{},
	}
	_ = os.MkdirAll(dir, 0o755)
	store.loadWhitelist()
	return store
}

func (s *Store) SavePreview(preview Preview) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.previews[preview.ID] = preview
}

func (s *Store) GetPreview(id string) (Preview, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	preview, ok := s.previews[id]
	if !ok {
		return Preview{}, false
	}
	if !preview.ExpiresAt.IsZero() && time.Now().After(preview.ExpiresAt) {
		delete(s.previews, id)
		return Preview{}, false
	}
	return preview, true
}

func (s *Store) IsWhitelisted(key WhitelistKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.whitelist[key]
}

func (s *Store) SetWhitelist(key WhitelistKey, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if enabled {
		s.whitelist[key] = true
	} else {
		delete(s.whitelist, key)
	}
	return s.saveWhitelistLocked()
}

func (s *Store) AppendAudit(entry AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, _ := s.readAuditLocked()
	entries = append([]AuditEntry{entry}, entries...)
	if len(entries) > 500 {
		entries = entries[:500]
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.auditPath(), data, 0o644)
}

func (s *Store) ListAudit(limit int) ([]AuditEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.readAuditLocked()
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(entries) > limit {
		return entries[:limit], nil
	}
	return entries, nil
}

func (s *Store) loadWhitelist() {
	data, err := os.ReadFile(s.whitelistPath())
	if err != nil {
		return
	}
	var keys []WhitelistKey
	if json.Unmarshal(data, &keys) != nil {
		return
	}
	for _, key := range keys {
		s.whitelist[key] = true
	}
}

func (s *Store) saveWhitelistLocked() error {
	keys := make([]WhitelistKey, 0, len(s.whitelist))
	for key := range s.whitelist {
		keys = append(keys, key)
	}
	data, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.whitelistPath(), data, 0o644)
}

func (s *Store) readAuditLocked() ([]AuditEntry, error) {
	data, err := os.ReadFile(s.auditPath())
	if os.IsNotExist(err) {
		return []AuditEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []AuditEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *Store) whitelistPath() string {
	return filepath.Join(s.dir, "automation_whitelist.json")
}

func (s *Store) auditPath() string {
	return filepath.Join(s.dir, "automation_audit.json")
}
```

- [x] **Step 4: Run store tests**

Run:

```bash
go test ./internal/automation -run 'TestStore|TestWhitelist|TestAudit' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit store**

```bash
git add internal/automation/store.go internal/automation/store_test.go
git commit -m "feat: persist automation previews and audit"
```

---

### Task 3: Command Adapters for macOS, Browser, Feishu Search, and Shortcut

**Files:**
- Create: `internal/automation/adapters.go`
- Create: `internal/automation/adapters_test.go`

- [x] **Step 1: Create failing adapter tests**

Create `internal/automation/adapters_test.go`:

```go
package automation

import (
	"context"
	"strings"
	"testing"
)

type recordedCommand struct {
	name string
	args []string
}

type fakeRunner struct {
	commands []recordedCommand
	output   string
	err      error
}

func (r *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	r.commands = append(r.commands, recordedCommand{name: name, args: args})
	return r.output, r.err
}

func TestMacAdapterOpenApp(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.open_app", Target: "Feishu", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" {
		t.Fatalf("status %s", receipt.Status)
	}
	if len(runner.commands) != 1 || runner.commands[0].name != "open" || runner.commands[0].args[0] != "-a" || runner.commands[0].args[1] != "Feishu" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestBrowserOpenURL(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "browser.open_url", Target: "Google Chrome", DeviceID: "local-mac", Risk: RiskLow,
		Parameters: map[string]string{"url": "https://example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.commands[0].name != "open" || runner.commands[0].args[0] != "-a" || runner.commands[0].args[2] != "https://example.com" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestShortcutRun(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "shortcut.run", Target: "Daily Summary", DeviceID: "local-mac", Risk: RiskLow,
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.commands[0].name != "shortcuts" || strings.Join(runner.commands[0].args, " ") != "run Daily Summary" {
		t.Fatalf("unexpected commands: %#v", runner.commands)
	}
}

func TestLarkOpenSearchUsesAppleScript(t *testing.T) {
	runner := &fakeRunner{}
	adapter := NewCommandAdapter(runner)
	_, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "lark.open_search", Target: "飞书", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"query": "张三"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if runner.commands[0].name != "osascript" {
		t.Fatalf("expected osascript, got %#v", runner.commands)
	}
	if !strings.Contains(strings.Join(runner.commands[0].args, " "), "keystroke") {
		t.Fatalf("expected keystroke script, got %#v", runner.commands[0].args)
	}
}
```

- [x] **Step 2: Run adapter tests and verify they fail**

Run:

```bash
go test ./internal/automation -run 'TestMacAdapter|TestBrowser|TestShortcut|TestLark' -count=1
```

Expected: FAIL because `NewCommandAdapter` is undefined.

- [x] **Step 3: Add command adapter implementation**

Create `internal/automation/adapters.go`:

```go
package automation

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

type OSCommandRunner struct{}

func (OSCommandRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	output, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(output), err
}

type Adapter interface {
	Execute(ctx context.Context, preview Preview) (Receipt, error)
}

type CommandAdapter struct {
	runner CommandRunner
}

func NewCommandAdapter(runner CommandRunner) *CommandAdapter {
	return &CommandAdapter{runner: runner}
}

func (a *CommandAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	summary, err := a.execute(ctx, preview)
	status := "success"
	errText := ""
	if err != nil {
		status = "failed"
		errText = err.Error()
	}
	receipt := Receipt{
		ID:         fmt.Sprintf("automation-%d", time.Now().UnixNano()),
		PreviewID:  preview.ID,
		Status:     status,
		Action:     preview.Action,
		Target:     preview.Target,
		DeviceID:   preview.DeviceID,
		Summary:    summary,
		DurationMS: time.Since(start).Milliseconds(),
		Risk:       preview.Risk,
		Error:      errText,
		CreatedAt:  time.Now(),
	}
	return receipt, err
}

func (a *CommandAdapter) execute(ctx context.Context, preview Preview) (string, error) {
	switch preview.Action {
	case "macos.open_app":
		target := strings.TrimSpace(preview.Target)
		if target == "" {
			return "", fmt.Errorf("target app is required")
		}
		_, err := a.runner.Run(ctx, "open", "-a", target)
		return fmt.Sprintf("已打开或切换到 %s", target), err
	case "browser.open_url":
		url := strings.TrimSpace(preview.Parameters["url"])
		if url == "" {
			return "", fmt.Errorf("url is required")
		}
		target := strings.TrimSpace(preview.Target)
		var err error
		if target == "" {
			_, err = a.runner.Run(ctx, "open", url)
		} else {
			_, err = a.runner.Run(ctx, "open", "-a", target, url)
		}
		return fmt.Sprintf("已打开 %s", url), err
	case "shortcut.run":
		target := strings.TrimSpace(preview.Target)
		if target == "" {
			return "", fmt.Errorf("shortcut name is required")
		}
		_, err := a.runner.Run(ctx, "shortcuts", "run", target)
		return fmt.Sprintf("已运行快捷指令 %s", target), err
	case "lark.open_search":
		query := preview.Parameters["query"]
		script := fmt.Sprintf(`tell application "System Events"
	tell application "飞书" to activate
	delay 0.3
	keystroke "k" using {command down}
	delay 0.2
	keystroke %q
end tell`, query)
		_, err := a.runner.Run(ctx, "osascript", "-e", script)
		return fmt.Sprintf("已打开飞书搜索：%s", query), err
	default:
		return "", fmt.Errorf("command adapter does not support %s", preview.Action)
	}
}
```

- [x] **Step 4: Run adapter tests**

Run:

```bash
go test ./internal/automation -run 'TestMacAdapter|TestBrowser|TestShortcut|TestLark' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit command adapters**

```bash
git add internal/automation/adapters.go internal/automation/adapters_test.go
git commit -m "feat: add command automation adapters"
```

---

### Task 4: Bridge Planner and Executor Service

**Files:**
- Create: `internal/automation/bridge.go`
- Create: `internal/automation/bridge_test.go`
- Modify: `internal/automation/adapters.go`

- [x] **Step 1: Add bridge tests**

Create `internal/automation/bridge_test.go`:

```go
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
```

- [x] **Step 2: Run bridge tests and verify they fail**

Run:

```bash
go test ./internal/automation -run 'TestBridge' -count=1
```

Expected: FAIL because bridge types do not exist.

- [x] **Step 3: Add bridge service**

Create `internal/automation/bridge.go`:

```go
package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrUnsupportedCapability = errors.New("unsupported_capability")
	ErrRemoteDeviceUnsupported = errors.New("remote_device_unsupported")
	ErrPermissionRequired = errors.New("permission_required")
	ErrConfirmationRequired = errors.New("confirmation_required")
	ErrPreviewNotFound = errors.New("preview_not_found")
)

type PermissionChecker interface {
	Status() []PermissionStatus
	Granted(permission Permission) bool
}

type ExecuteRequest struct {
	PreviewID          string `json:"preview_id"`
	Confirmed          bool   `json:"confirmed"`
	RememberForLowRisk bool   `json:"remember_for_low_risk"`
}

type Bridge struct {
	store       *Store
	permissions PermissionChecker
	adapters    map[string]Adapter
}

func NewBridge(store *Store, permissions PermissionChecker, adapters map[string]Adapter) *Bridge {
	return &Bridge{store: store, permissions: permissions, adapters: adapters}
}

func (b *Bridge) Preview(intent Intent) (Preview, error) {
	intent.Capability = strings.TrimSpace(intent.Capability)
	if intent.DeviceID == "" {
		intent.DeviceID = "local-mac"
	}
	if intent.DeviceID != "local-mac" {
		return Preview{}, ErrRemoteDeviceUnsupported
	}
	policy, ok := PolicyFor(intent.Capability)
	if !ok {
		return Preview{}, ErrUnsupportedCapability
	}
	for _, permission := range policy.Permissions {
		if !b.permissions.Granted(permission) {
			return Preview{}, fmt.Errorf("%w: %s", ErrPermissionRequired, permission)
		}
	}
	key := WhitelistKey{Action: intent.Capability, Target: intent.Target, DeviceID: intent.DeviceID}
	whitelisted := policy.AllowsWhitelist() && b.store.IsWhitelisted(key)
	now := time.Now()
	preview := Preview{
		ID:                   fmt.Sprintf("preview-%d", now.UnixNano()),
		Action:               intent.Capability,
		Target:               intent.Target,
		DeviceID:             intent.DeviceID,
		Risk:                 policy.Risk,
		Permissions:          policy.Permissions,
		Summary:              summaryFor(intent),
		Parameters:           intent.Parameters,
		RequiresConfirmation: policy.RequiresConfirmation(whitelisted),
		AllowWhitelist:       policy.AllowsWhitelist(),
		Whitelisted:          whitelisted,
		CreatedAt:            now,
		ExpiresAt:            now.Add(10 * time.Minute),
	}
	b.store.SavePreview(preview)
	return preview, nil
}

func (b *Bridge) Execute(ctx context.Context, req ExecuteRequest) (Receipt, error) {
	preview, ok := b.store.GetPreview(req.PreviewID)
	if !ok {
		return Receipt{}, ErrPreviewNotFound
	}
	policy, _ := PolicyFor(preview.Action)
	if policy.RequiresConfirmation(preview.Whitelisted) && !req.Confirmed {
		return Receipt{}, ErrConfirmationRequired
	}
	adapter, ok := b.adapters[preview.Action]
	if !ok {
		return Receipt{}, ErrUnsupportedCapability
	}
	receipt, err := adapter.Execute(ctx, preview)
	if err != nil && receipt.ID == "" {
		receipt = Receipt{
			ID:        fmt.Sprintf("automation-%d", time.Now().UnixNano()),
			PreviewID: preview.ID,
			Status:    "failed",
			Action:    preview.Action,
			Target:    preview.Target,
			DeviceID:  preview.DeviceID,
			Summary:   err.Error(),
			Risk:      preview.Risk,
			Error:     err.Error(),
			CreatedAt: time.Now(),
		}
	}
	if req.RememberForLowRisk && policy.AllowsWhitelist() {
		_ = b.store.SetWhitelist(WhitelistKey{Action: preview.Action, Target: preview.Target, DeviceID: preview.DeviceID}, true)
	}
	_ = b.store.AppendAudit(AuditEntry{
		ID:        receipt.ID,
		PreviewID: preview.ID,
		Action:    preview.Action,
		Target:    preview.Target,
		DeviceID:  preview.DeviceID,
		Risk:      preview.Risk,
		Status:    receipt.Status,
		Summary:   receipt.Summary,
		Error:     receipt.Error,
		Params:    preview.Parameters,
		CreatedAt: receipt.CreatedAt,
	})
	return receipt, err
}

func (b *Bridge) Permissions() []PermissionStatus {
	return b.permissions.Status()
}

func (b *Bridge) Audit(limit int) ([]AuditEntry, error) {
	return b.store.ListAudit(limit)
}

func summaryFor(intent Intent) string {
	switch intent.Capability {
	case "macos.open_app":
		return "将打开或切换到 " + intent.Target
	case "macos.read_frontmost_context":
		return "将读取当前前台应用的窗口标题和控件树摘要"
	case "browser.open_url":
		return "将打开 " + intent.Parameters["url"]
	case "dev.run_cli_task":
		return "将派发任务给 " + intent.Target
	case "lark.open_search":
		return "将在飞书打开搜索：" + intent.Parameters["query"]
	case "shortcut.run":
		return "将运行快捷指令 " + intent.Target
	default:
		return "将执行外部应用动作"
	}
}
```

- [x] **Step 4: Run bridge tests**

Run:

```bash
go test ./internal/automation -run 'TestBridge' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit bridge service**

```bash
git add internal/automation/bridge.go internal/automation/bridge_test.go
git commit -m "feat: add automation bridge service"
```

---

### Task 5: Dev Task Adapter and Frontmost Context Adapter

**Files:**
- Modify: `internal/automation/adapters.go`
- Create: `internal/automation/dev_adapter_test.go`
- Modify: `internal/api/tasks.go` only if a helper is needed to avoid task queuing duplication.

- [x] **Step 1: Add dev adapter tests**

Create `internal/automation/dev_adapter_test.go`:

```go
package automation

import (
	"context"
	"testing"
	"time"
)

type queuedTask struct {
	executor string
	prompt   string
	workdir  string
}

type fakeTaskQueue struct {
	taskID string
	queued queuedTask
}

func (q *fakeTaskQueue) Queue(ctx context.Context, executor, prompt, workdir string) (string, error) {
	q.queued = queuedTask{executor: executor, prompt: prompt, workdir: workdir}
	return q.taskID, nil
}

func TestDevTaskAdapterQueuesTask(t *testing.T) {
	queue := &fakeTaskQueue{taskID: "manual-1"}
	adapter := NewDevTaskAdapter(queue)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "dev.run_cli_task", Target: "codex", DeviceID: "local-mac", Risk: RiskMedium,
		Parameters: map[string]string{"prompt": "review this repo", "workdir": "/tmp/project"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if queue.queued.executor != "codex" || queue.queued.prompt != "review this repo" || queue.queued.workdir != "/tmp/project" {
		t.Fatalf("bad queued task: %#v", queue.queued)
	}
	if receipt.Status != "success" || receipt.Summary != "已派发给 codex：manual-1" || receipt.DurationMS < 0 {
		t.Fatalf("bad receipt: %#v", receipt)
	}
	if time.Since(receipt.CreatedAt) > time.Second {
		t.Fatal("receipt timestamp not set")
	}
}

func TestFrontmostContextUsesAppleScript(t *testing.T) {
	runner := &fakeRunner{output: "LazyTool\nMain Window\n"}
	adapter := NewCommandAdapter(runner)
	receipt, err := adapter.Execute(context.Background(), Preview{
		ID: "preview-1", Action: "macos.read_frontmost_context", DeviceID: "local-mac", Risk: RiskMedium,
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Status != "success" || receipt.Summary != "前台应用：LazyTool，窗口：Main Window" {
		t.Fatalf("bad receipt: %#v", receipt)
	}
}
```

- [x] **Step 2: Run tests and verify they fail**

Run:

```bash
go test ./internal/automation -run 'TestDevTask|TestFrontmost' -count=1
```

Expected: FAIL because `NewDevTaskAdapter` and frontmost handling do not exist.

- [x] **Step 3: Extend adapters**

Modify `internal/automation/adapters.go` by adding:

```go
type TaskQueue interface {
	Queue(ctx context.Context, executor, prompt, workdir string) (string, error)
}

type DevTaskAdapter struct {
	queue TaskQueue
}

func NewDevTaskAdapter(queue TaskQueue) *DevTaskAdapter {
	return &DevTaskAdapter{queue: queue}
}

func (a *DevTaskAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	executorName := strings.TrimSpace(preview.Target)
	if executorName == "" {
		executorName = "codex"
	}
	prompt := strings.TrimSpace(preview.Parameters["prompt"])
	if prompt == "" {
		return Receipt{}, fmt.Errorf("prompt is required")
	}
	taskID, err := a.queue.Queue(ctx, executorName, prompt, preview.Parameters["workdir"])
	status := "success"
	summary := fmt.Sprintf("已派发给 %s：%s", executorName, taskID)
	errText := ""
	if err != nil {
		status = "failed"
		summary = err.Error()
		errText = err.Error()
	}
	return Receipt{
		ID:         fmt.Sprintf("automation-%d", time.Now().UnixNano()),
		PreviewID:  preview.ID,
		Status:     status,
		Action:     preview.Action,
		Target:     executorName,
		DeviceID:   preview.DeviceID,
		Summary:    summary,
		DurationMS: time.Since(start).Milliseconds(),
		Risk:       preview.Risk,
		Error:      errText,
		CreatedAt:  time.Now(),
	}, err
}
```

Modify the `CommandAdapter.execute` switch to include:

```go
case "macos.read_frontmost_context":
	script := `tell application "System Events"
	set frontApp to first application process whose frontmost is true
	set appName to name of frontApp
	set windowName to ""
	if exists window 1 of frontApp then set windowName to name of window 1 of frontApp
	return appName & "\n" & windowName
end tell`
	output, err := a.runner.Run(ctx, "osascript", "-e", script)
	lines := strings.Split(strings.TrimSpace(output), "\n")
	appName := ""
	windowName := ""
	if len(lines) > 0 {
		appName = strings.TrimSpace(lines[0])
	}
	if len(lines) > 1 {
		windowName = strings.TrimSpace(lines[1])
	}
	if appName == "" {
		appName = "未知应用"
	}
	if windowName == "" {
		return "前台应用：" + appName, err
	}
	return fmt.Sprintf("前台应用：%s，窗口：%s", appName, windowName), err
```

- [x] **Step 4: Run adapter tests**

Run:

```bash
go test ./internal/automation -run 'TestDevTask|TestFrontmost|TestMacAdapter|TestBrowser|TestShortcut|TestLark' -count=1
```

Expected: PASS.

- [x] **Step 5: Commit dev and context adapters**

```bash
git add internal/automation/adapters.go internal/automation/dev_adapter_test.go
git commit -m "feat: add automation task and context adapters"
```

---

### Task 6: Backend API Routes and Wiring

**Files:**
- Create: `internal/api/automation.go`
- Modify: `internal/api/router.go`
- Modify: `internal/api/tasks.go`

- [x] **Step 1: Add API handler test skeleton**

Create `internal/api/automation_test.go`:

```go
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
	var resp struct{ Preview automation.Preview `json:"preview"` }
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Preview.Action != "browser.open_url" {
		t.Fatalf("bad preview %#v", resp.Preview)
	}
}

type testPermissions struct{}

func (testPermissions) Status() []automation.PermissionStatus { return nil }
func (testPermissions) Granted(automation.Permission) bool { return true }

type fakeAutomationAdapter struct{}

func (fakeAutomationAdapter) Execute(rctx context.Context, preview automation.Preview) (automation.Receipt, error) {
	return automation.Receipt{Status: "success", Summary: "ok"}, nil
}
```

- [x] **Step 2: Run API test and verify it fails**

Run:

```bash
go test ./internal/api -run TestAutomationPreviewHandler -count=1
```

Expected: FAIL because `automationBridge` and handlers do not exist.

- [x] **Step 3: Add task queue helper**

Modify `internal/api/tasks.go` by extracting task queuing:

```go
func (s *Server) QueueTask(ctx context.Context, executorName, prompt, workdir string) (string, error) {
	if executorName == "" {
		executorName = "codex"
	}
	task := executors.Task{
		ID:      fmt.Sprintf("manual-%d", time.Now().UnixNano()),
		Prompt:  prompt,
		Workdir: workdir,
	}
	go func() {
		result, err := s.execMgr.Execute(ctx, executorName, task)
		if err != nil {
			result = executors.Result{TaskID: task.ID, Output: err.Error(), Status: "failed"}
		}
		s.store.SaveTaskResult(core.TaskResult{
			TaskID:   result.TaskID,
			Output:   result.Output,
			Status:   result.Status,
			Duration: result.Duration,
		})
		s.bus.Publish(core.Event{Type: "task.completed", Payload: result})
	}()
	return task.ID, nil
}
```

Then replace `CreateTask`'s goroutine body with:

```go
taskID, err := s.QueueTask(context.Background(), req.Executor, req.Prompt, req.Workdir)
if err != nil {
	http.Error(w, err.Error(), http.StatusInternalServerError)
	return
}
w.Header().Set("Content-Type", "application/json")
json.NewEncoder(w).Encode(map[string]string{"task_id": taskID, "status": "queued"})
```

- [x] **Step 4: Add API handlers**

Create `internal/api/automation.go`:

```go
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type automationPreviewRequest struct {
	Intent automation.Intent `json:"intent"`
}

type automationExecuteRequest struct {
	PreviewID          string `json:"preview_id"`
	Confirmed          bool   `json:"confirmed"`
	RememberForLowRisk bool   `json:"remember_for_low_risk"`
}

func (s *Server) CreateAutomationPreview(w http.ResponseWriter, r *http.Request) {
	var req automationPreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	preview, err := s.automationBridge.Preview(req.Intent)
	if err != nil {
		http.Error(w, err.Error(), statusForAutomationError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]automation.Preview{"preview": preview})
}

func (s *Server) ExecuteAutomation(w http.ResponseWriter, r *http.Request) {
	var req automationExecuteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	receipt, err := s.automationBridge.Execute(context.Background(), automation.ExecuteRequest{
		PreviewID:          req.PreviewID,
		Confirmed:          req.Confirmed,
		RememberForLowRisk: req.RememberForLowRisk,
	})
	if err != nil {
		http.Error(w, err.Error(), statusForAutomationError(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]automation.Receipt{"receipt": receipt})
}

func (s *Server) ListAutomationPermissions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string][]automation.PermissionStatus{"permissions": s.automationBridge.Permissions()})
}

func (s *Server) ListAutomationAudit(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 200 {
			limit = parsed
		}
	}
	entries, err := s.automationBridge.Audit(limit)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]automation.AuditEntry{"audit": entries})
}

func statusForAutomationError(err error) int {
	switch {
	case errors.Is(err, automation.ErrUnsupportedCapability):
		return http.StatusBadRequest
	case errors.Is(err, automation.ErrRemoteDeviceUnsupported):
		return http.StatusBadRequest
	case errors.Is(err, automation.ErrPermissionRequired):
		return http.StatusForbidden
	case errors.Is(err, automation.ErrConfirmationRequired):
		return http.StatusConflict
	case errors.Is(err, automation.ErrPreviewNotFound):
		return http.StatusNotFound
	default:
		return http.StatusInternalServerError
	}
}
```

- [x] **Step 5: Wire routes and bridge**

Modify `internal/api/router.go`:

```go
r.Post("/api/automation/preview", s.CreateAutomationPreview)
r.Post("/api/automation/execute", s.ExecuteAutomation)
r.Get("/api/automation/permissions", s.ListAutomationPermissions)
r.Get("/api/automation/audit", s.ListAutomationAudit)
```

Modify `internal/api/router.go` `Server` struct:

```go
automationBridge *automation.Bridge
```

Modify imports in `internal/api/router.go`:

```go
"github.com/ruzenie/lazy-tool/internal/automation"
```

Modify `NewServer` after constructing `s`:

```go
automationDir := userAutomationDirectory()
automationStore := automation.NewStore(automationDir)
commandAdapter := automation.NewCommandAdapter(automation.OSCommandRunner{})
s.automationBridge = automation.NewBridge(
	automationStore,
	automation.NewMacPermissionChecker(),
	map[string]automation.Adapter{
		"macos.open_app": commandAdapter,
		"macos.read_frontmost_context": commandAdapter,
		"browser.open_url": commandAdapter,
		"lark.open_search": commandAdapter,
		"shortcut.run": commandAdapter,
		"dev.run_cli_task": automation.NewDevTaskAdapter(s),
	},
)
```

Create `userAutomationDirectory` in `internal/api/router.go`:

```go
func userAutomationDirectory() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Library", "Application Support", "LazyTool")
}
```

Add imports:

```go
"os"
"path/filepath"
```

- [x] **Step 6: Add permission checker**

Create `internal/automation/permissions.go`:

```go
package automation

type MacPermissionChecker struct{}

func NewMacPermissionChecker() MacPermissionChecker {
	return MacPermissionChecker{}
}

func (MacPermissionChecker) Status() []PermissionStatus {
	return []PermissionStatus{
		{Name: PermissionAccessibility, Granted: true},
		{Name: PermissionAutomation, Granted: true},
		{Name: PermissionShell, Granted: true},
		{Name: PermissionNetwork, Granted: true},
		{Name: PermissionScreenRecording, Granted: false, Reason: "第一版仅在截图/OCR动作中单次申请"},
	}
}

func (MacPermissionChecker) Granted(permission Permission) bool {
	return permission != PermissionScreenRecording
}
```

This checker is intentionally permissive for v1 non-screen permissions because macOS will prompt at execution time for Apple Events and Accessibility. A later implementation can replace it with real TCC probes.

- [x] **Step 7: Run backend tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [x] **Step 8: Commit API wiring**

```bash
git add internal/api/automation.go internal/api/router.go internal/api/tasks.go internal/api/automation_test.go internal/automation/permissions.go
git commit -m "feat: expose automation bridge api"
```

---

### Task 7: Agent Action Normalization for Automation Requests

**Files:**
- Modify: `internal/api/agent.go`
- Modify: `macos/LazyTool/Services/APIClient.swift` only if action payload examples need decoding confirmation.

- [x] **Step 1: Add backend tests for automation action normalization**

Create `internal/api/agent_automation_test.go`:

```go
package api

import "testing"

func TestNormalizeAgentActionsAllowsAutomationRequest(t *testing.T) {
	actions := normalizeAgentActions([]AgentAction{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "browser.open_url",
				"url":        "https://example.com",
				"target":     "Google Chrome",
			},
		},
	})
	if len(actions) != 1 {
		t.Fatalf("expected one action, got %#v", actions)
	}
	if actions[0].Type != "automation_request" {
		t.Fatalf("bad type %s", actions[0].Type)
	}
}

func TestHeuristicAgentResponseForOpenURL(t *testing.T) {
	resp := heuristicAgentResponse("用浏览器打开 https://example.com")
	found := false
	for _, action := range resp.Actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "browser.open_url" {
			found = true
			if action.Payload["url"] != "https://example.com" {
				t.Fatalf("bad url payload %#v", action.Payload)
			}
		}
	}
	if !found {
		t.Fatalf("missing browser automation action: %#v", resp.Actions)
	}
}
```

- [x] **Step 2: Run tests and verify they fail**

Run:

```bash
go test ./internal/api -run 'TestNormalizeAgentActionsAllowsAutomationRequest|TestHeuristicAgentResponseForOpenURL' -count=1
```

Expected: FAIL because `automation_request` is filtered.

- [x] **Step 3: Update Agent system prompt**

Modify `internal/api/agent.go` system JSON example to include:

```json
{"type":"automation_request","payload":{"capability":"macos.open_app|browser.open_url|dev.run_cli_task|lark.open_search|shortcut.run|macos.read_frontmost_context","target":"目标应用或工具","url":"https://example.com","prompt":"任务内容","query":"搜索关键词","shortcut":"快捷指令名称","device_id":"local-mac"}}
```

Add constraints:

```text
- 用户想控制外部应用、打开 URL、运行快捷指令、读取当前窗口上下文或驱动开发 CLI 时，用 automation_request。
- automation_request 只描述 capability 和参数，不要生成脚本，不要声称已经执行。
- 外部应用动作必须等待 LazyTool 展示预览并由用户确认。
```

- [x] **Step 4: Update normalization**

Modify `normalizeAgentActions` switch in `internal/api/agent.go`:

```go
case "navigate", "open_settings", "start_rule", "start_discussion", "confirm_kill_process", "kill_process", "run_executor", "refresh", "automation_request":
```

- [x] **Step 5: Add URL heuristic**

Add helper in `internal/api/agent.go`:

```go
func firstURL(value string) string {
	for _, field := range strings.Fields(value) {
		cleaned := strings.Trim(field, "，。,.!?！？\"'")
		if strings.HasPrefix(cleaned, "http://") || strings.HasPrefix(cleaned, "https://") {
			return cleaned
		}
	}
	return ""
}
```

In `heuristicAgentResponse`, before settings/devices/tasks cases, add:

```go
case containsAny(lower, "打开") && firstURL(message) != "":
	actions = append(actions, AgentAction{
		Type: "automation_request",
		Payload: map[string]string{
			"capability": "browser.open_url",
			"url":        firstURL(message),
			"device_id":  "local-mac",
		},
	})
```

Add a macOS app heuristic:

```go
case containsAny(lower, "打开飞书", "切到飞书"):
	actions = append(actions, AgentAction{
		Type: "automation_request",
		Payload: map[string]string{
			"capability": "macos.open_app",
			"target":     "飞书",
			"device_id":  "local-mac",
		},
	})
```

- [x] **Step 6: Run agent tests**

Run:

```bash
go test ./internal/api -run 'TestNormalizeAgentActionsAllowsAutomationRequest|TestHeuristicAgentResponseForOpenURL' -count=1
```

Expected: PASS.

- [x] **Step 7: Commit Agent automation actions**

```bash
git add internal/api/agent.go internal/api/agent_automation_test.go
git commit -m "feat: let agent request automation previews"
```

---

### Task 8: Swift API Models and Client Methods

**Files:**
- Modify: `macos/LazyTool/Services/APIClient.swift`
- Test: `macos/LazyToolTests/ViewModelTests.swift` or new `macos/LazyToolTests/APIModelTests.swift`

- [x] **Step 1: Add Swift model decoding tests**

Create `macos/LazyToolTests/AutomationModelTests.swift`:

```swift
import Foundation
import Testing
@testable import LazyToolCore

@Test func automationPreviewDecodesSnakeCase() throws {
    let json = """
    {
      "id": "preview-1",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "risk": "low",
      "permissions": ["automation", "network"],
      "summary": "open url",
      "parameters": {"url": "https://example.com"},
      "requires_confirmation": true,
      "allow_whitelist": true,
      "whitelisted": false,
      "created_at": "2026-05-28T10:00:00Z",
      "expires_at": "2026-05-28T10:10:00Z"
    }
    """.data(using: .utf8)!
    let preview = try JSONDecoder.lazyTool.decode(AutomationPreview.self, from: json)
    #expect(preview.id == "preview-1")
    #expect(preview.deviceID == "local-mac")
    #expect(preview.requiresConfirmation == true)
    #expect(preview.parameters["url"] == "https://example.com")
}

@Test func automationReceiptDecodes() throws {
    let json = """
    {
      "id": "automation-1",
      "preview_id": "preview-1",
      "status": "success",
      "action": "browser.open_url",
      "target": "Google Chrome",
      "device_id": "local-mac",
      "summary": "opened",
      "duration_ms": 42,
      "risk": "low",
      "created_at": "2026-05-28T10:00:00Z"
    }
    """.data(using: .utf8)!
    let receipt = try JSONDecoder.lazyTool.decode(AutomationReceipt.self, from: json)
    #expect(receipt.previewID == "preview-1")
    #expect(receipt.status == "success")
}
```

- [x] **Step 2: Run Swift tests and verify they fail**

Run:

```bash
cd macos && swift test --filter AutomationModelTests
```

Expected: FAIL because `AutomationPreview`, `AutomationReceipt`, and `JSONDecoder.lazyTool` do not exist.

- [x] **Step 3: Add shared decoder helper**

Modify `macos/LazyTool/Services/APIClient.swift` near `APIClient`:

```swift
public extension JSONDecoder {
    static var lazyTool: JSONDecoder {
        let decoder = JSONDecoder()
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        decoder.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            let str = try container.decode(String.self)
            if let date = formatter.date(from: str) { return date }
            let basic = ISO8601DateFormatter()
            basic.formatOptions = [.withInternetDateTime]
            if let date = basic.date(from: str) { return date }
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Invalid date: \(str)")
        }
        return decoder
    }
}
```

Then change `APIClient.init` to use:

```swift
self.decoder = .lazyTool
```

- [x] **Step 4: Add Automation API models**

Add to `macos/LazyTool/Services/APIClient.swift`:

```swift
public struct AutomationPreview: Decodable, Equatable, Identifiable {
    public let id: String
    public let action: String
    public let target: String?
    public let deviceID: String
    public let risk: String
    public let permissions: [String]
    public let summary: String
    public let parameters: [String: String]
    public let requiresConfirmation: Bool
    public let allowWhitelist: Bool
    public let whitelisted: Bool
    public let createdAt: Date
    public let expiresAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, action, target, risk, permissions, summary, parameters, whitelisted
        case deviceID = "device_id"
        case requiresConfirmation = "requires_confirmation"
        case allowWhitelist = "allow_whitelist"
        case createdAt = "created_at"
        case expiresAt = "expires_at"
    }
}

public struct AutomationReceipt: Decodable, Equatable, Identifiable {
    public let id: String
    public let previewID: String
    public let status: String
    public let action: String
    public let target: String?
    public let deviceID: String
    public let summary: String
    public let durationMS: Int
    public let risk: String
    public let error: String?
    public let createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, status, action, target, summary, risk, error
        case previewID = "preview_id"
        case deviceID = "device_id"
        case durationMS = "duration_ms"
        case createdAt = "created_at"
    }
}

public struct AutomationPermissionStatus: Decodable, Equatable, Identifiable {
    public let name: String
    public let granted: Bool
    public let reason: String?
    public var id: String { name }
}

public struct AutomationAuditEntry: Decodable, Equatable, Identifiable {
    public let id: String
    public let previewID: String
    public let action: String
    public let target: String?
    public let deviceID: String
    public let risk: String
    public let status: String
    public let summary: String
    public let error: String?
    public let createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, action, target, risk, status, summary, error
        case previewID = "preview_id"
        case deviceID = "device_id"
        case createdAt = "created_at"
    }
}
```

- [x] **Step 5: Add APIClient methods**

Add to `APIClient`:

```swift
public func createAutomationPreview(from action: AppAgentAction) async throws -> AutomationPreview {
    let body: [String: Any] = [
        "intent": [
            "capability": action.payload["capability"] ?? "",
            "target": action.payload["target"] ?? "",
            "device_id": action.payload["device_id"] ?? "local-mac",
            "parameters": action.payload
        ]
    ]
    let response: AutomationPreviewResponse = try await post("/api/automation/preview", body: body)
    return response.preview
}

public func executeAutomation(previewID: String, rememberForLowRisk: Bool) async throws -> AutomationReceipt {
    let body: [String: Any] = [
        "preview_id": previewID,
        "confirmed": true,
        "remember_for_low_risk": rememberForLowRisk
    ]
    let response: AutomationReceiptResponse = try await post("/api/automation/execute", body: body)
    return response.receipt
}

public func fetchAutomationPermissions() async throws -> [AutomationPermissionStatus] {
    let response: AutomationPermissionsResponse = try await get("/api/automation/permissions")
    return response.permissions
}

public func fetchAutomationAudit(limit: Int = 50) async throws -> [AutomationAuditEntry] {
    let response: AutomationAuditResponse = try await get("/api/automation/audit?limit=\(limit)")
    return response.audit
}

private struct AutomationPreviewResponse: Decodable {
    let preview: AutomationPreview
}

private struct AutomationReceiptResponse: Decodable {
    let receipt: AutomationReceipt
}

private struct AutomationPermissionsResponse: Decodable {
    let permissions: [AutomationPermissionStatus]
}

private struct AutomationAuditResponse: Decodable {
    let audit: [AutomationAuditEntry]
}
```

- [x] **Step 6: Run Swift tests**

Run:

```bash
cd macos && swift test --filter AutomationModelTests
```

Expected: PASS.

- [x] **Step 7: Commit Swift API models**

```bash
git add macos/LazyTool/Services/APIClient.swift macos/LazyToolTests/AutomationModelTests.swift
git commit -m "feat: add automation api client models"
```

---

### Task 9: Frontend Preview and Execution State

**Files:**
- Modify: `macos/LazyTool/ViewModels/AppAgentViewModel.swift`
- Modify: `macos/LazyTool/ViewModels/AppState.swift`
- Modify: `macos/LazyTool/Views/Agent/AgentHomeView.swift`

- [x] **Step 1: Extend AppAgentViewModel state**

Modify `macos/LazyTool/ViewModels/AppAgentViewModel.swift` by adding:

```swift
public enum AppAgentAutomationStatus: String, Codable {
    case previewing
    case ready
    case executing
    case success
    case failed
    case cancelled
}

public struct AppAgentAutomationState: Codable, Equatable {
    public var status: AppAgentAutomationStatus
    public var preview: AutomationPreview?
    public var receipt: AutomationReceipt?
    public var error: String?
    public var rememberForLowRisk: Bool
}
```

Add property:

```swift
public var automationStates: [String: AppAgentAutomationState] = [:]
```

Add helpers:

```swift
public func automationState(messageID: UUID, action: AppAgentAction) -> AppAgentAutomationState? {
    automationStates[actionDecisionKey(messageID: messageID, action: action)]
}

public func setAutomationState(_ state: AppAgentAutomationState, messageID: UUID, action: AppAgentAction) {
    automationStates[actionDecisionKey(messageID: messageID, action: action)] = state
}
```

Do not persist automation state in v1. Receipts are already persisted in backend audit; chat history persistence can include action chips without duplicating receipts.

- [x] **Step 2: Handle automation_request in AppState**

Modify `macos/LazyTool/ViewModels/AppState.swift` `applyAgentActions` switch:

```swift
case "automation_request":
    executed.append("准备外部动作")
```

Add method:

```swift
@MainActor
public func prepareAutomationPreview(messageID: UUID, action: AppAgentAction) async {
    agentVM.setAutomationState(
        AppAgentAutomationState(status: .previewing, preview: nil, receipt: nil, error: nil, rememberForLowRisk: false),
        messageID: messageID,
        action: action
    )
    do {
        let preview = try await apiClient.createAutomationPreview(from: action)
        agentVM.setAutomationState(
            AppAgentAutomationState(status: .ready, preview: preview, receipt: nil, error: nil, rememberForLowRisk: false),
            messageID: messageID,
            action: action
        )
    } catch {
        agentVM.setAutomationState(
            AppAgentAutomationState(status: .failed, preview: nil, receipt: nil, error: error.localizedDescription, rememberForLowRisk: false),
            messageID: messageID,
            action: action
        )
    }
}

@MainActor
public func executeAutomation(messageID: UUID, action: AppAgentAction, rememberForLowRisk: Bool) async {
    guard let current = agentVM.automationState(messageID: messageID, action: action),
          let preview = current.preview else { return }
    agentVM.setAutomationState(
        AppAgentAutomationState(status: .executing, preview: preview, receipt: nil, error: nil, rememberForLowRisk: rememberForLowRisk),
        messageID: messageID,
        action: action
    )
    do {
        let receipt = try await apiClient.executeAutomation(previewID: preview.id, rememberForLowRisk: rememberForLowRisk)
        agentVM.setAutomationState(
            AppAgentAutomationState(status: receipt.status == "success" ? .success : .failed, preview: preview, receipt: receipt, error: receipt.error, rememberForLowRisk: rememberForLowRisk),
            messageID: messageID,
            action: action
        )
        addNotification(title: "外部动作已执行", message: receipt.summary, level: receipt.status == "success" ? .success : .error)
    } catch {
        agentVM.setAutomationState(
            AppAgentAutomationState(status: .failed, preview: preview, receipt: nil, error: error.localizedDescription, rememberForLowRisk: rememberForLowRisk),
            messageID: messageID,
            action: action
        )
    }
}
```

- [x] **Step 3: Render automation cards in AgentHomeView**

Modify `AgentMessageBubble` signature to accept:

```swift
let automationState: (AppAgentAction) -> AppAgentAutomationState?
let onPrepareAutomation: (UUID, AppAgentAction) -> Void
let onExecuteAutomation: (UUID, AppAgentAction, Bool) -> Void
```

In the `ForEach(message.actions)` block, use:

```swift
if action.type == "automation_request" {
    AutomationActionCard(
        messageID: message.id,
        action: action,
        state: automationState(action),
        onPrepare: onPrepareAutomation,
        onExecute: onExecuteAutomation
    )
} else {
    AgentActionChip(...)
}
```

Add `AutomationActionCard`:

```swift
private struct AutomationActionCard: View {
    let messageID: UUID
    let action: AppAgentAction
    let state: AppAgentAutomationState?
    let onPrepare: (UUID, AppAgentAction) -> Void
    let onExecute: (UUID, AppAgentAction, Bool) -> Void
    @State private var rememberForLowRisk = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "cursorarrow.motionlines")
                    .font(.system(size: 11, weight: .semibold))
                Text(title)
                    .font(.system(size: 12, weight: .semibold))
                Spacer()
                StatusPill(statusLabel, color: statusColor)
            }
            Text(detailText)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
            if let preview = state?.preview, preview.allowWhitelist, preview.risk == "low", state?.status == .ready {
                Toggle("以后自动执行此低风险动作", isOn: $rememberForLowRisk)
                    .toggleStyle(.checkbox)
                    .font(.system(size: 11))
            }
            HStack(spacing: 8) {
                if state == nil {
                    Button("生成预览") { onPrepare(messageID, action) }
                        .buttonStyle(.bordered)
                        .controlSize(.small)
                } else if state?.status == .ready {
                    Button("确认执行") { onExecute(messageID, action, rememberForLowRisk) }
                        .buttonStyle(.borderedProminent)
                        .tint(Theme.primary)
                        .controlSize(.small)
                }
            }
        }
        .padding(12)
        .frame(maxWidth: 420, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var title: String {
        state?.preview?.action ?? action.payload["capability"] ?? "外部应用动作"
    }

    private var detailText: String {
        if let receipt = state?.receipt { return receipt.summary }
        if let error = state?.error { return error }
        if let preview = state?.preview { return preview.summary }
        return "需要先生成预览，确认目标、风险和权限。"
    }

    private var statusLabel: String {
        switch state?.status {
        case nil: return "待预览"
        case .previewing: return "预览中"
        case .ready: return "待确认"
        case .executing: return "执行中"
        case .success: return "成功"
        case .failed: return "失败"
        case .cancelled: return "已取消"
        }
    }

    private var statusColor: Color {
        switch state?.status {
        case .success: return Theme.success
        case .failed: return Theme.danger
        default: return Theme.primary
        }
    }
}
```

- [x] **Step 4: Wire AgentHomeView callbacks**

In `AgentHomeView`, pass:

```swift
automationState: { action in
    appState.agentVM.automationState(messageID: message.id, action: action)
},
onPrepareAutomation: { messageID, action in
    Task { await appState.prepareAutomationPreview(messageID: messageID, action: action) }
},
onExecuteAutomation: { messageID, action, remember in
    Task { await appState.executeAutomation(messageID: messageID, action: action, rememberForLowRisk: remember) }
}
```

- [x] **Step 5: Run Swift build**

Run:

```bash
cd macos && swift build
```

Expected: PASS.

- [x] **Step 6: Commit frontend preview state**

```bash
git add macos/LazyTool/ViewModels/AppAgentViewModel.swift macos/LazyTool/ViewModels/AppState.swift macos/LazyTool/Views/Agent/AgentHomeView.swift
git commit -m "feat: show automation previews in agent chat"
```

---

### Task 10: Automation Settings Surface

**Files:**
- Modify: `macos/LazyTool/ViewModels/AppState.swift` if settings category is added.
- Modify: `macos/LazyTool/Views/Settings/SettingsView.swift`
- Modify: `macos/LazyTool/Services/APIClient.swift` if response wrapper names need adjustment.

- [x] **Step 1: Add automation section state to SettingsView**

In `SettingsView`, add state:

```swift
@State private var automationPermissions: [AutomationPermissionStatus] = []
@State private var automationAudit: [AutomationAuditEntry] = []
@State private var automationError: String?
```

- [x] **Step 2: Load automation data**

Add:

```swift
@MainActor
private func loadAutomationData() async {
    do {
        automationPermissions = try await apiClient.fetchAutomationPermissions()
        automationAudit = try await apiClient.fetchAutomationAudit(limit: 20)
        automationError = nil
    } catch {
        automationError = error.localizedDescription
    }
}
```

Call this from the existing settings `.task` or `onAppear` when section is `.general` or `.notifications`. If adding a new settings category is larger than expected, place the Automation panel under `通用设置` for v1.

- [x] **Step 3: Add Automation panel**

Add a `automationPanel` view:

```swift
private var automationPanel: some View {
    VStack(alignment: .leading, spacing: 14) {
        HStack {
            Text("Automation Bridge")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            Spacer()
            Button {
                Task { await loadAutomationData() }
            } label: {
                Image(systemName: "arrow.clockwise")
            }
            .buttonStyle(.plain)
        }
        if let automationError {
            statusMessage(automationError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
        }
        VStack(spacing: 8) {
            ForEach(automationPermissions) { permission in
                HStack {
                    Image(systemName: permission.granted ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                        .foregroundStyle(permission.granted ? Theme.success : Theme.warning)
                    Text(permission.name)
                        .font(.system(size: 12, weight: .medium))
                    Spacer()
                    Text(permission.granted ? "已就绪" : (permission.reason ?? "需要授权"))
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                .padding(10)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
        if !automationAudit.isEmpty {
            Text("最近外部动作")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            ForEach(automationAudit.prefix(6)) { entry in
                HStack {
                    Text(entry.action)
                        .font(.system(size: 12, weight: .medium))
                    Spacer()
                    StatusPill(entry.status, color: entry.status == "success" ? Theme.success : Theme.danger)
                }
                Text(entry.summary)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
        }
    }
    .padding(16)
    .feishuPanel()
}
```

- [x] **Step 4: Insert panel into General settings**

In the general settings content, insert:

```swift
automationPanel
```

Run:

```bash
cd macos && swift build
```

Expected: PASS.

- [x] **Step 5: Commit settings surface**

```bash
git add macos/LazyTool/Views/Settings/SettingsView.swift macos/LazyTool/ViewModels/AppState.swift macos/LazyTool/Services/APIClient.swift
git commit -m "feat: add automation settings panel"
```

---

### Task 11: End-to-End Verification and Bundle

**Files:**
- No source files unless tests expose defects.
- Build artifacts: `macos/build/LazyTool.app/Contents/MacOS/LazyTool`, `macos/build/LazyTool.app/Contents/Resources/lazy-tool-server`

- [ ] **Step 1: Run backend tests**

Run:

```bash
go test ./...
```

Expected: PASS.

- [ ] **Step 2: Run Swift tests**

Run:

```bash
cd macos && swift test
```

Expected: PASS.

- [ ] **Step 3: Build bundle**

Run:

```bash
cd macos && make bundle
```

Expected: bundle rebuilds Swift app and `lazy-tool-server` without errors.

- [ ] **Step 4: Restart app**

Find running processes:

```bash
ps -axww | rg 'LazyTool.app|LazyTool/Resources/lazy-tool-server|macos/.build/.*/LazyTool|lazy-tool-server'
```

Kill current LazyTool app and server PIDs:

```bash
kill <LazyTool PID> <lazy-tool-server PID>
```

Open the rebuilt app:

```bash
open /Users/ruzenie/code/偷懒工具/macos/build/LazyTool.app
```

- [ ] **Step 5: Smoke API preview**

Run:

```bash
curl -s -X POST http://127.0.0.1:8080/api/automation/preview \
  -H 'Content-Type: application/json' \
  -d '{"intent":{"capability":"browser.open_url","device_id":"local-mac","parameters":{"url":"https://example.com"}}}'
```

Expected JSON contains:

```json
{
  "preview": {
    "action": "browser.open_url",
    "device_id": "local-mac",
    "risk": "low",
    "requires_confirmation": true
  }
}
```

- [ ] **Step 6: Smoke API execute**

Use the `preview.id` from Step 5:

```bash
curl -s -X POST http://127.0.0.1:8080/api/automation/execute \
  -H 'Content-Type: application/json' \
  -d '{"preview_id":"<preview id>","confirmed":true,"remember_for_low_risk":false}'
```

Expected JSON contains:

```json
{
  "receipt": {
    "status": "success",
    "action": "browser.open_url"
  }
}
```

- [ ] **Step 7: Manual UI smoke**

In LazyTool home Agent, send:

```text
用浏览器打开 https://example.com
```

Expected:

- Assistant returns an automation preview card.
- The card shows action, risk, permissions, and confirmation.
- Clicking confirm executes the action.
- A receipt appears in the card.
- Settings -> General shows Automation Bridge permissions and recent audit entry.

- [ ] **Step 8: Final commit**

If Step 1-7 required fixes, commit them:

```bash
git status --short
git add <changed files>
git commit -m "fix: stabilize automation bridge smoke flow"
```

If no fixes were required, do not create an empty commit.

---

## Self-Review Checklist

- Spec coverage: v1 actions, preview, confirmation, whitelist, receipt, audit, permissions, local-only `device_id`, and existing executor reuse are covered by Tasks 1-11.
- Scope boundary: v2-v6 features are not implemented; they remain in the design doc route.
- Type consistency: backend `Preview`, `Receipt`, `PermissionStatus`, `AuditEntry`; Swift `AutomationPreview`, `AutomationReceipt`, `AutomationPermissionStatus`, and `AutomationAuditEntry` match snake_case JSON fields.
- Safety: unsupported capabilities are rejected; high-risk actions cannot be whitelisted; model output never becomes arbitrary shell code.
- Testing: each backend package has unit tests, Swift has model tests, final task includes full test and app smoke checks.
