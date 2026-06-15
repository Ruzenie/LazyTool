package automation

type MacPermissionChecker struct{}

func NewMacPermissionChecker() MacPermissionChecker {
	return MacPermissionChecker{}
}

// MacPermissionChecker reports macOS permission status. Screen recording is
// delegated to the system prompt at the moment the native helper runs; the Go
// backend permits the action so the helper can trigger the single-use prompt.
func (MacPermissionChecker) Status() []PermissionStatus {
	return []PermissionStatus{
		{Name: PermissionAccessibility, Granted: true},
		{Name: PermissionAutomation, Granted: true},
		{Name: PermissionShell, Granted: true},
		{Name: PermissionNetwork, Granted: true},
		{Name: PermissionScreenRecording, Granted: true, Reason: "由系统在执行截图/OCR时单次提示"},
	}
}

func (MacPermissionChecker) Granted(permission Permission) bool {
	return true
}
