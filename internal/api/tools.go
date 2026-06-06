package api

import (
	"context"
	"errors"

	"github.com/ruzenie/lazy-tool/internal/tools"
)

func (s *Server) ToolDefinitions() ([]tools.PublicDefinition, *tools.ToolError) {
	if s.toolService == nil {
		toolErr := tools.ErrBackendUnavailable
		return nil, &toolErr
	}
	return s.toolService.List(), nil
}

func (s *Server) ToolDefinition(name string) (tools.PublicDefinition, *tools.ToolError) {
	if s.toolService == nil {
		toolErr := tools.ErrBackendUnavailable
		return tools.PublicDefinition{}, &toolErr
	}
	tool, ok := s.toolService.Get(name)
	if !ok {
		toolErr := tools.ErrUnsupportedTool
		return tools.PublicDefinition{}, &toolErr
	}
	return tool, nil
}

func (s *Server) RunToolPreview(req tools.PreviewRequest) (tools.PreviewResponse, *tools.ToolError) {
	if s.toolService == nil {
		toolErr := tools.ErrBackendUnavailable
		return tools.PreviewResponse{}, &toolErr
	}
	resp, toolErr := s.toolService.Preview(req)
	if toolErr != nil {
		return tools.PreviewResponse{}, toolErr
	}
	return resp, nil
}

func (s *Server) RunToolExecute(ctx context.Context, req tools.ExecuteRequest) (tools.ExecuteResponse, *tools.ToolError) {
	if s.toolService == nil {
		toolErr := tools.ErrBackendUnavailable
		return tools.ExecuteResponse{}, &toolErr
	}
	resp, toolErr := s.toolService.Execute(ctx, req)
	if toolErr != nil {
		return resp, toolErr
	}
	return resp, nil
}

func (s *Server) ToolAudit(limit int) ([]tools.AuditEntry, *tools.ToolError) {
	if s.toolService == nil {
		toolErr := tools.ErrBackendUnavailable
		return nil, &toolErr
	}
	entries, err := s.toolService.Audit(limit)
	if err != nil {
		toolErr := toolErrorFromError(err)
		return nil, &toolErr
	}
	return entries, nil
}

func toolErrorFromError(err error) tools.ToolError {
	var toolErr tools.ToolError
	if errors.As(err, &toolErr) {
		return toolErr
	}
	out := tools.ErrExecutionFailed
	out.Message = err.Error()
	return out
}
