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
		{"macos.read_frontmost_context", RiskMedium, []Permission{PermissionAccessibility}, false},
		{"browser.open_url", RiskLow, []Permission{PermissionAutomation, PermissionNetwork}, true},
		{"dev.run_cli_task", RiskMedium, []Permission{PermissionShell}, false},
		{"lark.open_search", RiskMedium, []Permission{PermissionAutomation, PermissionAccessibility}, false},
		{"shortcut.run", RiskMedium, []Permission{PermissionShell, PermissionAutomation}, false},
		{"macos.ocr", RiskHigh, []Permission{PermissionScreenRecording}, false},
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

func TestPolicyForCopiesPermissions(t *testing.T) {
	policy, ok := PolicyFor("browser.open_url")
	if !ok {
		t.Fatal("expected policy for browser.open_url")
	}
	policy.Permissions[0] = PermissionShell

	nextPolicy, ok := PolicyFor("browser.open_url")
	if !ok {
		t.Fatal("expected policy for browser.open_url")
	}
	if nextPolicy.Permissions[0] != PermissionAutomation {
		t.Fatalf("permission[0]: got %s want %s", nextPolicy.Permissions[0], PermissionAutomation)
	}
}

func TestHighRiskCannotBeWhitelisted(t *testing.T) {
	policy := ActionPolicy{Action: "macos.click_submit", Risk: RiskHigh, CanWhitelist: true}
	if policy.AllowsWhitelist() {
		t.Fatal("high risk actions must never allow whitelist execution")
	}
}

func TestMediumRiskCannotBeWhitelisted(t *testing.T) {
	policy := ActionPolicy{Action: "lark.open_search", Risk: RiskMedium, CanWhitelist: true}
	if policy.AllowsWhitelist() {
		t.Fatal("medium risk actions must not allow whitelist execution")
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

func TestShortcutRunRequiresConfirmationEveryTime(t *testing.T) {
	policy, ok := PolicyFor("shortcut.run")
	if !ok {
		t.Fatal("shortcut.run policy missing")
	}
	if policy.Risk != RiskMedium {
		t.Fatalf("shortcut.run risk = %s, want medium", policy.Risk)
	}
	if policy.AllowsWhitelist() {
		t.Fatal("shortcut.run should not allow whitelist")
	}
	if !policy.RequiresConfirmation(true) {
		t.Fatal("shortcut.run should require confirmation even when previously whitelisted")
	}
}
