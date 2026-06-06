package handlers

import (
	"context"
	"errors"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

type fakeSkillRunner struct {
	gotSkillID string
	result     SkillResult
	err        error
}

func (f *fakeSkillRunner) RunSkill(_ context.Context, skillID string, _ pipeline.Turn) (SkillResult, error) {
	f.gotSkillID = skillID
	return f.result, f.err
}

func TestSkillHandlerUsesParamSkillID(t *testing.T) {
	runner := &fakeSkillRunner{result: SkillResult{Answer: "技能结果"}}
	h := NewSkillHandler(runner)
	turn := pipeline.Turn{
		Route: contract.AgentRoute{
			Kind:   contract.IntentKindSkill,
			Name:   contract.IntentNameRunSkill,
			Params: map[string]any{"skill_id": "summarize_local_docs"},
		},
	}
	res, err := h.Handle(context.Background(), turn, nil)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if runner.gotSkillID != "summarize_local_docs" {
		t.Fatalf("expected skill_id from params, got %q", runner.gotSkillID)
	}
	if res.Message != "技能结果" {
		t.Fatalf("expected answer passthrough, got %q", res.Message)
	}
}

func TestSkillHandlerFallsBackToRouteName(t *testing.T) {
	runner := &fakeSkillRunner{result: SkillResult{Answer: "ok"}}
	h := NewSkillHandler(runner)
	turn := pipeline.Turn{
		Route: contract.AgentRoute{Kind: contract.IntentKindSkill, Name: "my_named_skill"},
	}
	if _, err := h.Handle(context.Background(), turn, nil); err != nil {
		t.Fatalf("handle: %v", err)
	}
	if runner.gotSkillID != "my_named_skill" {
		t.Fatalf("expected fallback to route name, got %q", runner.gotSkillID)
	}
}

func TestSkillHandlerRunnerErrorDegrades(t *testing.T) {
	runner := &fakeSkillRunner{err: errors.New("boom")}
	h := NewSkillHandler(runner)
	turn := pipeline.Turn{
		Route: contract.AgentRoute{Kind: contract.IntentKindSkill, Params: map[string]any{"skill_id": "x"}},
	}
	res, err := h.Handle(context.Background(), turn, nil)
	if err == nil {
		t.Fatal("expected error to propagate")
	}
	if res.Message != "暂时无法执行该技能，请稍后再试。" {
		t.Fatalf("expected Chinese degraded message, got %q", res.Message)
	}
}

func TestSkillHandlerEmptyAnswerDegrades(t *testing.T) {
	runner := &fakeSkillRunner{result: SkillResult{Answer: "   "}}
	h := NewSkillHandler(runner)
	turn := pipeline.Turn{
		Route: contract.AgentRoute{Kind: contract.IntentKindSkill, Params: map[string]any{"skill_id": "x"}},
	}
	res, err := h.Handle(context.Background(), turn, nil)
	if err != nil {
		t.Fatalf("handle: %v", err)
	}
	if res.Message != "暂时无法执行该技能，请稍后再试。" {
		t.Fatalf("expected degraded message for empty answer, got %q", res.Message)
	}
}

func TestSkillHandlerNilRunner(t *testing.T) {
	h := NewSkillHandler(nil)
	turn := pipeline.Turn{Route: contract.AgentRoute{Kind: contract.IntentKindSkill}}
	if _, err := h.Handle(context.Background(), turn, nil); err == nil {
		t.Fatal("expected error when runner is nil")
	}
}
