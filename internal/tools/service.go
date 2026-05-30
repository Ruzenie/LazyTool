package tools

import (
	"context"
	"fmt"
	"time"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type Service struct {
	registry    *Registry
	store       *automation.Store
	permissions automation.PermissionChecker
	now         func() time.Time
}

func NewService(registry *Registry, store *automation.Store, permissions automation.PermissionChecker) *Service {
	return &Service{
		registry:    registry,
		store:       store,
		permissions: permissions,
		now:         time.Now,
	}
}

func (s *Service) List() []PublicDefinition {
	if !s.configured() {
		return []PublicDefinition{}
	}
	return s.registry.List()
}

func (s *Service) Get(name string) (PublicDefinition, bool) {
	if !s.configured() {
		return PublicDefinition{}, false
	}
	def, ok := s.registry.Get(name)
	if !ok {
		return PublicDefinition{}, false
	}
	return publicDefinition(def), true
}

func (s *Service) Preview(req PreviewRequest) (PreviewResponse, *ToolError) {
	if !s.configured() {
		return PreviewResponse{}, toolError(ErrBackendUnavailable)
	}
	if req.DeviceID == "" {
		req.DeviceID = "local-mac"
	}
	if req.DeviceID != "local-mac" {
		err := ErrInvalidInput
		err.Message = "remote devices are not supported"
		return PreviewResponse{}, &err
	}
	def, ok := s.registry.Get(req.ToolName)
	if !ok {
		return PreviewResponse{}, toolError(ErrUnsupportedTool)
	}
	if err := def.InputSchema.Validate(req.Input); err != nil {
		return PreviewResponse{}, err
	}
	if err := s.checkPermissions(def.Permissions); err != nil {
		return PreviewResponse{}, err
	}

	fingerprint := def.Fingerprint(req.Input)
	scope := callerScope(req.Caller)
	key := whitelistKey(def, req.DeviceID, stringInput(req.Input, "target"), scope, fingerprint)
	allowWhitelist := def.AllowWhitelist && def.Risk == RiskLow
	whitelisted := allowWhitelist && s.store.IsWhitelisted(key)
	now := s.now()
	preview := automation.Preview{
		ID:                   fmt.Sprintf("preview-%d", now.UnixNano()),
		Action:               def.Name,
		ToolName:             def.Name,
		Target:               stringInput(req.Input, "target"),
		DeviceID:             req.DeviceID,
		Risk:                 def.Risk,
		Permissions:          append([]automation.Permission(nil), def.Permissions...),
		Summary:              def.Summary(req.Input),
		Parameters:           stringParameters(req.Input),
		Input:                cloneInput(req.Input),
		InputFingerprint:     fingerprint,
		CallerType:           req.Caller.Type,
		CallerID:             req.Caller.ID,
		CallerScope:          scope,
		RequiresConfirmation: requiresConfirmation(def.Risk, whitelisted),
		AllowWhitelist:       allowWhitelist,
		Whitelisted:          whitelisted,
		CreatedAt:            now,
		ExpiresAt:            now.Add(10 * time.Minute),
	}
	s.store.SavePreview(preview)
	return PreviewResponse{Preview: preview}, nil
}

func (s *Service) Execute(ctx context.Context, req ExecuteRequest) (ExecuteResponse, *ToolError) {
	if !s.configured() {
		return ExecuteResponse{}, toolError(ErrBackendUnavailable)
	}
	preview, expired, ok := s.getPreview(req.PreviewID)
	if !ok && expired {
		return ExecuteResponse{}, toolError(ErrPreviewExpired)
	}
	if !ok {
		return ExecuteResponse{}, toolError(ErrPreviewNotFound)
	}
	toolName := preview.ToolName
	if toolName == "" {
		toolName = preview.Action
	}
	def, ok := s.registry.Get(toolName)
	if !ok {
		return ExecuteResponse{}, toolError(ErrUnsupportedTool)
	}
	if err := s.checkPermissions(def.Permissions); err != nil {
		return ExecuteResponse{}, err
	}
	whitelisted := def.AllowWhitelist && def.Risk == RiskLow && s.store.IsWhitelisted(whitelistKeyFromPreview(def, preview))
	if requiresConfirmation(def.Risk, whitelisted) && !req.Confirmed {
		return ExecuteResponse{}, toolError(ErrConfirmationRequired)
	}

	toolCtx := Context{
		DeviceID: preview.DeviceID,
		Caller: Caller{
			Type:  preview.CallerType,
			ID:    preview.CallerID,
			Scope: preview.CallerScope,
		},
	}
	receipt, execErr := def.Executor.Execute(ctx, toolCtx, preview)
	receipt = fillReceiptDefaults(receipt, preview, s.now())
	if execErr != nil || receipt.Status != "success" {
		if receipt.Status == "" || receipt.Status == "success" {
			receipt.Status = "failed"
		}
		if execErr != nil && receipt.Summary == "" {
			receipt.Summary = execErr.Error()
		}
		if execErr != nil && receipt.Error == "" {
			receipt.Error = execErr.Error()
		}
		if receipt.Error == "" {
			receipt.Error = receipt.Status
		}
	}
	if auditErr := s.store.AppendAudit(auditEntry(receipt, preview)); auditErr != nil {
		err := ErrExecutionFailed
		err.Message = auditErr.Error()
		return ExecuteResponse{Receipt: receipt}, &err
	}
	if execErr != nil || receipt.Status != "success" {
		err := ErrExecutionFailed
		err.Message = receipt.Error
		return ExecuteResponse{Receipt: receipt}, &err
	}
	if receipt.Status == "success" && req.RememberForLowRisk && def.AllowWhitelist && def.Risk == RiskLow {
		if err := s.store.SetWhitelist(whitelistKeyFromPreview(def, preview), true); err != nil {
			toolErr := ErrExecutionFailed
			toolErr.Message = err.Error()
			return ExecuteResponse{Receipt: receipt}, &toolErr
		}
	}
	return ExecuteResponse{Receipt: receipt}, nil
}

func (s *Service) Audit(limit int) ([]automation.AuditEntry, error) {
	if !s.configured() {
		return nil, ErrBackendUnavailable
	}
	return s.store.ListAudit(limit)
}

func (s *Service) configured() bool {
	return s != nil && s.registry != nil && s.store != nil && s.permissions != nil
}

func (s *Service) getPreview(id string) (automation.Preview, bool, bool) {
	preview, ok := s.store.GetPreviewRaw(id)
	if !ok {
		return automation.Preview{}, false, false
	}
	if !preview.ExpiresAt.IsZero() && s.now().After(preview.ExpiresAt) {
		return automation.Preview{}, true, false
	}
	return preview, false, true
}

func (s *Service) checkPermissions(permissions []Permission) *ToolError {
	for _, permission := range permissions {
		if !s.permissions.Granted(permission) {
			err := ErrPermissionRequired
			err.Message = fmt.Sprintf("required permission is missing: %s", permission)
			return &err
		}
	}
	return nil
}

func requiresConfirmation(risk RiskLevel, whitelisted bool) bool {
	if risk != RiskLow {
		return true
	}
	return !whitelisted
}

func whitelistKey(def ToolDefinition, deviceID string, target string, scope string, fingerprint string) automation.WhitelistKey {
	return automation.WhitelistKey{
		Action:           def.Name,
		Target:           target,
		DeviceID:         deviceID,
		ToolName:         def.Name,
		CallerScope:      scope,
		InputFingerprint: fingerprint,
	}
}

func whitelistKeyFromPreview(def ToolDefinition, preview automation.Preview) automation.WhitelistKey {
	target := preview.Target
	if target == "" {
		target = stringInput(preview.Input, "target")
	}
	return whitelistKey(def, preview.DeviceID, target, preview.CallerScope, preview.InputFingerprint)
}

func callerScope(caller Caller) string {
	if caller.Scope != "" {
		return caller.Scope
	}
	if caller.ID != "" && caller.Type != "" {
		return caller.Type + ":" + caller.ID
	}
	return caller.Type
}

func stringParameters(input map[string]any) map[string]string {
	if input == nil {
		return nil
	}
	params := map[string]string{}
	for key, value := range input {
		text, ok := value.(string)
		if ok {
			params[key] = text
		}
	}
	if len(params) == 0 {
		return nil
	}
	return params
}

func cloneInput(input map[string]any) map[string]any {
	if input == nil {
		return nil
	}
	cloned := make(map[string]any, len(input))
	for key, value := range input {
		cloned[key] = cloneInputValue(value)
	}
	return cloned
}

func cloneInputValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cloned := make(map[string]any, len(typed))
		for key, nested := range typed {
			cloned[key] = cloneInputValue(nested)
		}
		return cloned
	case []any:
		cloned := make([]any, len(typed))
		for index, nested := range typed {
			cloned[index] = cloneInputValue(nested)
		}
		return cloned
	case map[string]string:
		cloned := make(map[string]string, len(typed))
		for key, nested := range typed {
			cloned[key] = nested
		}
		return cloned
	case []string:
		return append([]string(nil), typed...)
	default:
		return value
	}
}

func fillReceiptDefaults(receipt automation.Receipt, preview automation.Preview, now time.Time) automation.Receipt {
	if receipt.ID == "" {
		receipt.ID = fmt.Sprintf("automation-%d", now.UnixNano())
	}
	if receipt.Status == "" {
		receipt.Status = "success"
	}
	if receipt.PreviewID == "" {
		receipt.PreviewID = preview.ID
	}
	if receipt.Action == "" {
		receipt.Action = preview.Action
	}
	if receipt.Target == "" {
		receipt.Target = preview.Target
	}
	if receipt.DeviceID == "" {
		receipt.DeviceID = preview.DeviceID
	}
	if receipt.Summary == "" {
		receipt.Summary = preview.Summary
	}
	if receipt.Risk == "" {
		receipt.Risk = preview.Risk
	}
	if receipt.CreatedAt.IsZero() {
		receipt.CreatedAt = now
	}
	return receipt
}

func auditEntry(receipt automation.Receipt, preview automation.Preview) automation.AuditEntry {
	return automation.AuditEntry{
		ID:               receipt.ID,
		PreviewID:        preview.ID,
		Action:           preview.Action,
		ToolName:         preview.ToolName,
		Target:           preview.Target,
		DeviceID:         preview.DeviceID,
		Risk:             preview.Risk,
		Status:           receipt.Status,
		Summary:          receipt.Summary,
		Error:            receipt.Error,
		Params:           preview.Parameters,
		InputFingerprint: preview.InputFingerprint,
		CallerType:       preview.CallerType,
		CallerID:         preview.CallerID,
		CallerScope:      preview.CallerScope,
		CreatedAt:        receipt.CreatedAt,
	}
}

func toolError(err ToolError) *ToolError {
	return &err
}
