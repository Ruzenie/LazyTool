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
