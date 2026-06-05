package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

// SkillResult is the output produced by a SkillRunner. It is intentionally
// contract-neutral so the api layer can adapt its skill execution response
// without leaking api types into agentruntime.
type SkillResult struct {
	Answer   string
	Evidence []contract.AgentEvidence
}

// SkillRunner executes a named skill and returns its result. The concrete
// implementation lives in internal/api and is injected so this package never
// imports the skills package directly.
type SkillRunner interface {
	RunSkill(ctx context.Context, skillID string, turn pipeline.Turn) (SkillResult, error)
}

// SkillHandler is the pipeline handler for skill-routed turns. It resolves the
// target skill ID from the route params (or falls back to the route name) and
// delegates execution to the injected SkillRunner.
type SkillHandler struct {
	runner SkillRunner
}

func NewSkillHandler(runner SkillRunner) SkillHandler {
	return SkillHandler{runner: runner}
}

func (h SkillHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	skillID := skillIDForTurn(turn)

	if emit != nil {
		emit(contract.EventPipelineStarted, map[string]any{"kind": "skill", "skill_id": skillID})
	}

	if h.runner == nil {
		return contract.AgentTurnResult{}, fmt.Errorf("skill runner is nil")
	}

	result, err := h.runner.RunSkill(ctx, skillID, turn)
	if err != nil {
		return contract.AgentTurnResult{
			Message: "暂时无法执行该技能，请稍后再试。",
			Trace: []contract.TraceItem{{
				Component: "skill",
				Message:   "skill runner failed",
				Data:      map[string]any{"skill_id": skillID, "error": err.Error()},
			}},
		}, err
	}

	message := strings.TrimSpace(result.Answer)
	if message == "" {
		message = "暂时无法执行该技能，请稍后再试。"
	}

	return contract.AgentTurnResult{
		Message:  message,
		Evidence: result.Evidence,
		Trace: []contract.TraceItem{
			{Component: "router", Message: "skill route selected", Data: map[string]any{"kind": "skill", "name": turn.Route.Name, "skill_id": skillID}},
			{Component: "skill", Message: "skill executed", Data: map[string]any{"skill_id": skillID, "evidence_count": len(result.Evidence)}},
		},
	}, nil
}

// skillIDForTurn extracts the skill ID from the route params, falling back to
// the route name if the param is absent or empty.
func skillIDForTurn(turn pipeline.Turn) string {
	if id, ok := turn.Route.Params["skill_id"]; ok {
		if s, ok := id.(string); ok {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				return trimmed
			}
		}
	}
	return strings.TrimSpace(turn.Route.Name)
}
