package handlers

import (
	"context"
	"strconv"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

const (
	discussionProposalType        = "discussion.start"
	discussionSessionArtifactType = "discussion.session"
	discussionConfirmedEvent      = "discussion.user_confirmed"
	discussionSessionEvent        = "discussion.session.created"
)

type DiscussionSessionStartRequest struct {
	Topic     string
	PresetID  string
	AgentIDs  []string
	MaxRounds int
}

type DiscussionSessionStarter interface {
	StartDiscussionSession(context.Context, DiscussionSessionStartRequest) (discussion.DiscussionSession, error)
}

type DiscussionHandler struct {
	starter DiscussionSessionStarter
}

func NewDiscussionHandler(starter DiscussionSessionStarter) DiscussionHandler {
	return DiscussionHandler{starter: starter}
}

func (h DiscussionHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if emit != nil {
		emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindDiscussion), "handler": "discussion_confirmation"})
	}
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	if turn.Request.ControlAction == contract.ControlStartDiscussion {
		return h.startDiscussion(ctx, turn, emit)
	}
	return h.createProposal(ctx, turn, emit)
}

func (h DiscussionHandler) createProposal(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	params := contract.DiscussionProposalParams{
		ProposalID: discussionProposalID(turn.Request.TurnID),
		Topic:      strings.TrimSpace(turn.Route.Query),
		Status:     contract.DiscussionProposalCreated,
	}
	if err := params.Validate(); err != nil {
		return contract.AgentTurnResult{
			Message: "无法创建讨论提议。",
			Error:   &contract.AgentError{Code: "discussion_proposal_invalid", Message: err.Error()},
			Trace:   []contract.TraceItem{{Component: "discussion", Message: "discussion proposal invalid", Data: map[string]any{"error": err.Error()}}},
		}, nil
	}
	proposal := contract.AgentProposal{
		Type:    discussionProposalType,
		ID:      params.ProposalID,
		Title:   "开始讨论",
		Payload: params.ToMap(),
	}
	if emit != nil {
		emit(contract.EventDiscussionProposal, map[string]any{"proposal": proposal})
		emit(contract.EventProposalCreated, map[string]any{"proposal": proposal})
	}
	return contract.AgentTurnResult{
		Message:   "我可以为这个主题创建一个讨论室，确认后开始多角色推演。",
		Proposals: []contract.AgentProposal{proposal},
		Trace: []contract.TraceItem{{
			Component: "discussion",
			Message:   "discussion proposal created",
			Data:      params.ToMap(),
		}},
	}, nil
}

func (h DiscussionHandler) startDiscussion(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	params := discussionStartParamsForTurn(turn)
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	if err := params.Validate(); err != nil {
		return discussionStartErrorResult("discussion_start_invalid", err, params, []contract.TraceItem{{
			Component: "discussion",
			Message:   "discussion start params invalid",
			Data:      map[string]any{"error": err.Error()},
		}}), nil
	}
	if h.starter == nil {
		return discussionStartErrorResult("discussion_start_failed", discussionErrorString("server is not configured"), params, []contract.TraceItem{{
			Component: "discussion",
			Message:   "discussion server missing",
		}}), nil
	}
	if emit != nil {
		emit(discussionConfirmedEvent, map[string]any{"params": confirmedDiscussionStartPayload(params)})
	}
	session, err := h.starter.StartDiscussionSession(ctx, DiscussionSessionStartRequest{
		Topic:     params.Topic,
		PresetID:  params.PresetID,
		AgentIDs:  params.AgentIDs,
		MaxRounds: params.MaxRounds,
	})
	if err != nil {
		return discussionStartErrorResult("discussion_start_failed", err, params, []contract.TraceItem{
			{Component: "discussion", Message: "discussion start confirmed", Data: confirmedDiscussionStartPayload(params)},
			{Component: "discussion", Message: "discussion session creation failed", Data: map[string]any{"error": err.Error()}},
		}), nil
	}
	payload := confirmedDiscussionStartPayload(params)
	payload["session_id"] = session.ID
	payload["status"] = string(contract.DiscussionSessionCreated)
	payload["stage"] = string(session.Stage)
	payload["session_status"] = string(session.Status)
	payload["stream_url"] = session.StreamURL
	artifact := contract.AgentArtifact{
		Type:    discussionSessionArtifactType,
		ID:      session.ID,
		Title:   session.Topic,
		Payload: payload,
	}
	if emit != nil {
		emit(discussionSessionEvent, map[string]any{"artifact": artifact})
		emit(contract.EventArtifactCreated, map[string]any{"artifact": artifact})
	}
	return contract.AgentTurnResult{
		Message:   "讨论室已创建。",
		Artifacts: []contract.AgentArtifact{artifact},
		Trace: []contract.TraceItem{
			{Component: "discussion", Message: "discussion start confirmed", Data: confirmedDiscussionStartPayload(params)},
			{Component: "discussion", Message: "discussion session created", Data: payload},
		},
	}, nil
}

func discussionStartParamsForTurn(turn pipeline.Turn) contract.DiscussionStartParams {
	params := contract.DiscussionStartParams{
		ProposalID: firstNonEmptyDiscussionValue(discussionTurnParam(turn, "proposal_id"), discussionProposalIDFromRoute(turn)),
		Topic:      firstNonEmptyDiscussionValue(discussionTurnParam(turn, "topic"), turn.Route.Query, previousDiscussionRouteQuery(turn), turn.Request.Message),
		PresetID:   discussionTurnParam(turn, "preset_id"),
		AgentIDs:   discussionTurnStringSliceParam(turn, "agent_ids"),
		MaxRounds:  discussionTurnIntParam(turn, "max_rounds"),
	}
	return params
}

func discussionStartErrorResult(code string, err error, params contract.DiscussionStartParams, trace []contract.TraceItem) contract.AgentTurnResult {
	if err == nil {
		err = discussionErrorString("discussion start failed")
	}
	result := contract.AgentTurnResult{
		Message: "无法开始讨论。",
		Error:   &contract.AgentError{Code: code, Message: err.Error()},
		Trace:   trace,
	}
	if strings.TrimSpace(params.ProposalID) != "" || strings.TrimSpace(params.Topic) != "" {
		proposalPayload := contract.DiscussionProposalParams{
			ProposalID: params.ProposalID,
			Topic:      params.Topic,
			Status:     contract.DiscussionProposalCreated,
		}.ToMap()
		result.Proposals = []contract.AgentProposal{{
			Type:    discussionProposalType,
			ID:      strings.TrimSpace(params.ProposalID),
			Title:   "开始讨论",
			Payload: proposalPayload,
		}}
	}
	return result
}

func confirmedDiscussionStartPayload(params contract.DiscussionStartParams) map[string]any {
	payload := params.ToMap()
	payload["status"] = string(contract.DiscussionUserConfirmed)
	return payload
}

func discussionTurnParam(turn pipeline.Turn, key string) string {
	if value := discussionStringMapValue(turn.Route.Params, key); value != "" {
		return value
	}
	if turn.Request.Context != nil {
		return discussionStringMapValue(turn.Request.Context.Params, key)
	}
	return ""
}

func discussionTurnIntParam(turn pipeline.Turn, key string) int {
	if value := discussionIntMapValue(turn.Route.Params, key); value > 0 {
		return value
	}
	if turn.Request.Context != nil {
		return discussionIntMapValue(turn.Request.Context.Params, key)
	}
	return 0
}

func discussionTurnStringSliceParam(turn pipeline.Turn, key string) []string {
	if values := discussionStringSliceMapValue(turn.Route.Params, key); len(values) > 0 {
		return values
	}
	if turn.Request.Context != nil {
		return discussionStringSliceMapValue(turn.Request.Context.Params, key)
	}
	return nil
}

func discussionStringMapValue(raw map[string]any, key string) string {
	value, ok := raw[key]
	if !ok || value == nil {
		return ""
	}
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(text)
}

func discussionIntMapValue(raw map[string]any, key string) int {
	value, ok := raw[key]
	if !ok || value == nil {
		return 0
	}
	switch typed := value.(type) {
	case int:
		if typed > 0 {
			return typed
		}
	case int64:
		if typed > 0 {
			return int(typed)
		}
	case float64:
		if typed > 0 {
			return int(typed)
		}
	case jsonNumber:
		value, err := typed.Int64()
		if err == nil && value > 0 {
			return int(value)
		}
	case string:
		value, err := strconv.Atoi(strings.TrimSpace(typed))
		if err == nil && value > 0 {
			return value
		}
	}
	return 0
}

func discussionStringSliceMapValue(raw map[string]any, key string) []string {
	value, ok := raw[key]
	if !ok || value == nil {
		return nil
	}
	switch typed := value.(type) {
	case []string:
		return trimmedNonEmptyDiscussionStrings(typed)
	case []any:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if ok {
				values = append(values, text)
			}
		}
		return trimmedNonEmptyDiscussionStrings(values)
	default:
		return nil
	}
}

type jsonNumber interface {
	Int64() (int64, error)
}

func trimmedNonEmptyDiscussionStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func previousDiscussionRouteQuery(turn pipeline.Turn) string {
	if turn.Request.Context == nil || turn.Request.Context.PreviousRoute == nil {
		return ""
	}
	route := turn.Request.Context.PreviousRoute
	if route.Kind != contract.IntentKindDiscussion {
		return ""
	}
	return strings.TrimSpace(route.Query)
}

func discussionProposalIDFromRoute(turn pipeline.Turn) string {
	if turn.Request.Context == nil || turn.Request.Context.PreviousRoute == nil {
		return ""
	}
	value := discussionStringMapValue(turn.Request.Context.PreviousRoute.Params, "proposal_id")
	if value != "" {
		return value
	}
	return ""
}

func discussionProposalID(turnID string) string {
	turnID = strings.TrimSpace(turnID)
	if turnID == "" {
		return "discussion-proposal"
	}
	return turnID + "-discussion-proposal"
}

func firstNonEmptyDiscussionValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

type discussionErrorString string

func (e discussionErrorString) Error() string {
	return string(e)
}
