package automation

type ActionPolicy struct {
	Action       string
	Risk         RiskLevel
	Permissions  []Permission
	CanWhitelist bool
}

func (p ActionPolicy) AllowsWhitelist() bool {
	return p.CanWhitelist && p.Risk == RiskLow
}

func (p ActionPolicy) RequiresConfirmation(whitelisted bool) bool {
	if p.Risk != RiskLow {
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
		CanWhitelist: false,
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
		CanWhitelist: false,
	},
	"lark.open_search": {
		Action:       "lark.open_search",
		Risk:         RiskMedium,
		Permissions:  []Permission{PermissionAutomation, PermissionAccessibility},
		CanWhitelist: false,
	},
	"shortcut.run": {
		Action:       "shortcut.run",
		Risk:         RiskMedium,
		Permissions:  []Permission{PermissionShell, PermissionAutomation},
		CanWhitelist: false,
	},
	"macos.ocr": {
		Action:       "macos.ocr",
		Risk:         RiskHigh,
		Permissions:  []Permission{PermissionScreenRecording},
		CanWhitelist: false,
	},
}

func PolicyFor(action string) (ActionPolicy, bool) {
	policy, ok := policies[action]
	if !ok {
		return ActionPolicy{}, false
	}
	policy.Permissions = append([]Permission(nil), policy.Permissions...)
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
		"macos.ocr",
	}
}
