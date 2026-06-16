package api

import (
	"context"
	"io"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

func (s *Server) PreviewAutomation(ctx context.Context, intent automation.Intent) (automation.Preview, *tools.ToolError, error) {
	if preview, handled, toolErr := s.previewAutomationTool(intent); handled {
		if toolErr != nil {
			return automation.Preview{}, toolErr, nil
		}
		return preview, nil, nil
	}
	if s == nil || s.automationBridge == nil {
		return automation.Preview{}, nil, automation.ErrBridgeNotConfigured
	}
	if err := ctx.Err(); err != nil {
		return automation.Preview{}, nil, err
	}
	preview, err := s.automationBridge.Preview(intent)
	return preview, nil, err
}

func (s *Server) RunAutomation(ctx context.Context, req automation.ExecuteRequest) (automation.Receipt, *tools.ToolError, error) {
	if resp, handled, toolErr := s.executeAutomationTool(ctx, req); handled {
		if toolErr != nil {
			return resp.Receipt, toolErr, nil
		}
		if s.hub != nil {
			s.hub.Broadcast(WSMessage{Type: "automation.executed", Data: resp.Receipt})
		}
		return resp.Receipt, nil, nil
	}
	if s == nil || s.automationBridge == nil {
		return automation.Receipt{}, nil, automation.ErrBridgeNotConfigured
	}
	receipt, err := s.automationBridge.Execute(ctx, req)
	if s.hub != nil {
		s.hub.Broadcast(WSMessage{Type: "automation.executed", Data: receipt})
	}
	return receipt, nil, err
}

func (s *Server) AutomationPermissions() []automation.PermissionStatus {
	if s == nil || s.automationBridge == nil {
		return []automation.PermissionStatus{}
	}
	return s.automationBridge.Permissions()
}

func (s *Server) AutomationAudit(limit int) ([]automation.AuditEntry, error) {
	if s == nil || s.automationBridge == nil {
		return nil, automation.ErrBridgeNotConfigured
	}
	return s.automationBridge.Audit(limit)
}

func (s *Server) HandleOCRCallback(ctx context.Context, body io.Reader) error {
	if s == nil || s.screenCaptureAdapter == nil {
		return automation.ErrBridgeNotConfigured
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.screenCaptureAdapter.HandleHelperCallback(body)
}
