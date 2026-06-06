package api

import (
	"context"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

func (s *Server) PreviewAutomationAction(ctx context.Context, intent automation.Intent) (automation.Preview, error) {
	if s == nil {
		return automation.Preview{}, automation.ErrBridgeNotConfigured
	}
	if preview, handled, toolErr := s.previewAutomationTool(intent); handled {
		if toolErr != nil {
			return automation.Preview{}, toolErr
		}
		return preview, nil
	}
	if s.automationBridge == nil {
		return automation.Preview{}, automation.ErrBridgeNotConfigured
	}
	if err := ctx.Err(); err != nil {
		return automation.Preview{}, err
	}
	return s.automationBridge.Preview(intent)
}

func (s *Server) previewAutomationTool(intent automation.Intent) (automation.Preview, bool, *tools.ToolError) {
	if s == nil || s.toolService == nil {
		return automation.Preview{}, false, nil
	}
	if _, ok := s.toolService.Get(strings.TrimSpace(intent.Capability)); !ok {
		return automation.Preview{}, false, nil
	}
	resp, toolErr := s.toolService.Preview(tools.PreviewRequest{
		ToolName: strings.TrimSpace(intent.Capability),
		Input:    automationIntentInput(intent),
		DeviceID: intent.DeviceID,
	})
	if toolErr != nil {
		return automation.Preview{}, true, toolErr
	}
	return resp.Preview, true, nil
}

func (s *Server) executeAutomationTool(ctx context.Context, req automation.ExecuteRequest) (tools.ExecuteResponse, bool, *tools.ToolError) {
	if s == nil || s.toolService == nil {
		return tools.ExecuteResponse{}, false, nil
	}
	resp, toolErr := s.toolService.Execute(ctx, tools.ExecuteRequest{
		PreviewID:          req.PreviewID,
		Confirmed:          req.Confirmed,
		RememberForLowRisk: req.RememberForLowRisk,
	})
	if toolErr != nil && toolErr.Code == tools.ErrUnsupportedTool.Code {
		return tools.ExecuteResponse{}, false, nil
	}
	return resp, true, toolErr
}

func automationIntentInput(intent automation.Intent) map[string]any {
	input := map[string]any{}
	if strings.TrimSpace(intent.Target) != "" {
		input["target"] = strings.TrimSpace(intent.Target)
	}
	for key, value := range intent.Parameters {
		input[key] = value
	}
	return input
}
