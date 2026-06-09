package handlers

import (
	"context"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

// QAResult is the answer produced by the QA responder. It is intentionally
// small and contract-neutral so the api layer can adapt its legacy QA response
// onto it without leaking api types into agentruntime.
type QAResult struct {
	Answer   string
	Evidence []contract.AgentEvidence
}

// QAResponder produces a direct answer from the model's own knowledge. The
// concrete implementation lives in internal/api (it wraps the legacy
// llmAgentQAResponse) and is injected so this package never imports api.
type QAResponder interface {
	AnswerQA(ctx context.Context, query string, turn pipeline.Turn) (QAResult, error)
}

// QAHandler is the runtime qa pipeline. It replaces the foundation placeholder with
// a real answer produced through the injected QAResponder.
type QAHandler struct {
	responder QAResponder
}

func NewQAHandler(responder QAResponder) QAHandler {
	return QAHandler{responder: responder}
}

func (h QAHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	query := qaQueryForTurn(turn)
	if emit != nil {
		emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindQA), "handler": "qa"})
	}
	if h.responder == nil {
		return contract.AgentTurnResult{}, fmt.Errorf("qa responder is nil")
	}
	result, err := h.responder.AnswerQA(ctx, query, turn)
	if err != nil {
		return contract.AgentTurnResult{
			Message: "我暂时无法生成回答，请稍后再试。",
			Trace: []contract.TraceItem{{
				Component: "qa",
				Message:   "qa responder failed",
				Data:      map[string]any{"query": query},
			}},
		}, err
	}
	message := strings.TrimSpace(result.Answer)
	if message == "" {
		message = "我暂时无法生成回答，请稍后再试。"
	}
	return contract.AgentTurnResult{
		Message:  message,
		Evidence: result.Evidence,
		Trace: []contract.TraceItem{
			{Component: "router", Message: "qa route selected", Data: map[string]any{"kind": string(contract.IntentKindQA), "name": turn.Route.Name}},
			{Component: "qa", Message: "qa answer generated", Data: map[string]any{"query": query, "evidence_count": len(result.Evidence)}},
		},
	}, nil
}

func qaQueryForTurn(turn pipeline.Turn) string {
	if query := strings.TrimSpace(turn.Route.Query); query != "" {
		return query
	}
	return strings.TrimSpace(turn.Request.Message)
}
