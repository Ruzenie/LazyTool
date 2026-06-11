package handlers

import (
	"context"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

const (
	WorkflowDraftArtifactType = "workflow.draft"
	WorkflowSuggestType       = "workflow.suggest"
)

type WorkflowDraftBuilder interface {
	BuildWorkflowDraft(ctx context.Context, turn pipeline.Turn) (map[string]any, error)
}

type WorkflowHandler struct {
	builder WorkflowDraftBuilder
}

func NewWorkflowHandler(builder WorkflowDraftBuilder) WorkflowHandler {
	return WorkflowHandler{builder: builder}
}

func (h WorkflowHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if emit != nil {
		emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindWorkflow), "handler": "workflow_draft"})
	}
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	if h.builder == nil {
		return contract.AgentTurnResult{
			Message: "暂时无法生成工作流草案。",
			Error:   &contract.AgentError{Code: "workflow_builder_missing", Message: "workflow draft builder is not configured"},
		}, nil
	}
	payload, err := h.builder.BuildWorkflowDraft(ctx, turn)
	if err != nil {
		return contract.AgentTurnResult{
			Message: "暂时无法生成工作流草案。",
			Error:   &contract.AgentError{Code: "workflow_draft_failed", Message: err.Error()},
		}, nil
	}
	artifact := contract.AgentArtifact{
		Type:    WorkflowDraftArtifactType,
		ID:      workflowStringValue(payload, "id"),
		Title:   workflowStringValue(payload, "name"),
		Payload: map[string]any{"workflow": payload},
	}
	proposal := contract.AgentProposal{
		Type:    WorkflowDraftArtifactType,
		ID:      artifact.ID,
		Title:   "编辑工作流",
		Payload: map[string]any{"workflow": payload},
	}
	if emit != nil {
		emit(contract.EventArtifactCreated, map[string]any{"artifact": artifact})
		emit(contract.EventProposalCreated, map[string]any{"proposal": proposal})
	}
	return contract.AgentTurnResult{
		Message:   "我生成了一份工作流草案，可以进入画布继续编辑。",
		Artifacts: []contract.AgentArtifact{artifact},
		Proposals: []contract.AgentProposal{proposal},
		Trace: []contract.TraceItem{{
			Component: "workflow",
			Message:   "workflow draft created",
			Data:      map[string]any{"workflow_id": artifact.ID},
		}},
	}, nil
}

func workflowStringValue(payload map[string]any, key string) string {
	value, _ := payload[key].(string)
	return value
}
