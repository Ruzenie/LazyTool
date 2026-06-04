package api

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

const agentTurnResearchRunCreatedEvent = "research.run.created"

var (
	agentTurnResearchFileRefPattern       = regexp.MustCompile(`(?i)file://[^\s]+`)
	agentTurnResearchHomeRefPattern       = regexp.MustCompile(`(^|[\s"'(\[{=,;])~[/\\][^\s"']+`)
	agentTurnResearchUnixAbsPathPattern   = regexp.MustCompile(`(^|[\s"'(\[{=,;])/[^\s"']+`)
	agentTurnResearchWindowsPathPattern   = regexp.MustCompile(`(?i)(^|[\s"'(\[{=,;])[a-z]:[\\/][^\s"']+`)
	agentTurnResearchMacHomePathPattern   = regexp.MustCompile(`(^|[\s"'(\[{=,;])/(Users|home)/[^\s"']+`)
	agentTurnResearchKnownLocalDirPattern = regexp.MustCompile(`(^|[\s"'(\[{=,;])/(private|tmp|var)/[^\s"']+`)
)

type agentTurnResearchHandler struct {
	s *Server
}

func (h agentTurnResearchHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	if h.s == nil {
		return contract.AgentTurnResult{}, fmt.Errorf("research handler server is nil")
	}

	emitAgentTurnResearchEvent(emit, contract.EventPipelineStarted, map[string]any{
		"kind":    string(contract.IntentKindResearch),
		"handler": "network_research",
	})

	rawQuery := firstNonEmptyResearchValue(turn.Route.Query, turn.Request.Message)
	query := sanitizeAgentTurnResearchQuery(rawQuery)
	runReq := ResearchRunCreateRequest{
		SessionID: strings.TrimSpace(turn.Request.SessionID),
		Query:     query,
		History:   agentTurnResearchHistory(turn.Request.History),
	}
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	run := h.s.ensureResearchStore().Create(runReq)
	runCtx, cancel := context.WithCancel(context.Background())
	h.s.researchRuns.SetCancel(run.ID, cancel)
	go h.s.runResearchAsync(runCtx, run.ID, runReq)

	runParams := contract.ResearchRunParams{
		ResearchRunID: run.ID,
		StreamURL:     "/api/research/runs/" + url.PathEscape(run.ID) + "/events",
		Status:        string(run.Status),
	}
	runPayload := runParams.ToMap()
	emitAgentTurnResearchEvent(emit, agentTurnResearchRunCreatedEvent, runPayload)

	escalation := researchEscalationForAgentTurn(turn)
	traceData := mergeAgentTurnResearchMaps(runParams.ToMap(), escalation.ToTraceData())
	traceData["query_sanitized"] = query != strings.TrimSpace(rawQuery)

	artifact := contract.AgentArtifact{
		Type:    "research.run",
		ID:      run.ID,
		Title:   "联网研究",
		Payload: runParams.ToMap(),
	}
	proposal := contract.AgentProposal{
		Type:    "research.follow_run",
		ID:      agentTurnResearchProposalID(turn.Request.TurnID, "research-follow-run"),
		Title:   "查看联网研究进度",
		Payload: runParams.ToMap(),
	}
	emitAgentTurnResearchEvent(emit, contract.EventArtifactCreated, map[string]any{"artifact": artifact})
	emitAgentTurnResearchEvent(emit, contract.EventProposalCreated, map[string]any{"proposal": proposal})

	return contract.AgentTurnResult{
		Message:   "正在进行联网研究。",
		Artifacts: []contract.AgentArtifact{artifact},
		Proposals: []contract.AgentProposal{proposal},
		Trace: []contract.TraceItem{{
			Component: "research",
			Message:   "research run created",
			Data:      traceData,
		}},
	}, nil
}

func emitAgentTurnResearchEvent(emit pipeline.EventSink, eventType string, payload map[string]any) {
	if emit != nil {
		emit(eventType, payload)
	}
}

func projectResearchEventToAgentTurnEvent(turnID string, event ResearchEvent) contract.AgentTurnEvent {
	payload := map[string]any{
		"research_run_id":     event.RunID,
		"research_event_id":   event.ID,
		"research_sequence":   event.Sequence,
		"research_event_type": event.Type,
	}
	for key, value := range event.Payload {
		payload[key] = value
	}
	eventID := strings.TrimSpace(event.ID)
	if eventID == "" {
		eventID = fmt.Sprintf("research-%06d", event.Sequence)
	}
	turnID = strings.TrimSpace(turnID)
	if turnID != "" {
		eventID = turnID + "-" + eventID
	}
	return contract.AgentTurnEvent{
		ProtocolVersion: contract.ProtocolVersionV2,
		EventID:         eventID,
		TurnID:          turnID,
		Sequence:        event.Sequence,
		CreatedAt:       event.CreatedAt,
		Type:            event.Type,
		Payload:         payload,
	}
}

func agentTurnResearchHistory(messages []contract.AgentMessage) []AgentChatMessage {
	history := make([]AgentChatMessage, 0, len(messages))
	for _, message := range messages {
		role := strings.TrimSpace(message.Role)
		content := strings.TrimSpace(message.Content)
		if role == "" || content == "" {
			continue
		}
		history = append(history, AgentChatMessage{Role: role, Content: content})
	}
	return history
}

func researchEscalationForAgentTurn(turn pipeline.Turn) contract.ResearchEscalationReason {
	reason := strings.TrimSpace(turn.Route.Reason)
	if reason == "" {
		reason = "research route selected"
	}
	if turn.Request.ForceKind == contract.IntentKindResearch || turn.Request.ControlAction == contract.ControlSupplementWithResearch || turn.Request.AllowNetwork {
		return contract.UserResearchEscalation(reason, true)
	}
	return contract.SmartResearchEscalation(reason, turn.Route.AllowNetwork)
}

func mergeAgentTurnResearchMaps(left, right map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range left {
		out[key] = value
	}
	for key, value := range right {
		out[key] = value
	}
	return out
}

func agentTurnResearchProposalID(turnID, suffix string) string {
	turnID = strings.TrimSpace(turnID)
	suffix = strings.TrimSpace(suffix)
	switch {
	case turnID != "" && suffix != "":
		return turnID + "-" + suffix
	case turnID != "":
		return turnID
	default:
		return suffix
	}
}

func firstNonEmptyResearchValue(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func sanitizeAgentTurnResearchQuery(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "联网研究"
	}
	query = stripAgentTurnResearchLocalReferences(query)
	parts := strings.Fields(query)
	safe := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.Trim(part, " \t\r\n\"'()[]{}<>，。；;:,")
		if part == "" || unsafeAgentTurnResearchToken(part) {
			continue
		}
		safe = append(safe, part)
	}
	if len(safe) == 0 {
		return "联网研究"
	}
	return strings.Join(safe, " ")
}

func stripAgentTurnResearchLocalReferences(query string) string {
	query = agentTurnResearchFileRefPattern.ReplaceAllString(query, "")
	query = agentTurnResearchHomeRefPattern.ReplaceAllString(query, "$1")
	query = agentTurnResearchUnixAbsPathPattern.ReplaceAllString(query, "$1")
	query = agentTurnResearchWindowsPathPattern.ReplaceAllString(query, "$1")
	query = agentTurnResearchMacHomePathPattern.ReplaceAllString(query, "$1")
	query = agentTurnResearchKnownLocalDirPattern.ReplaceAllString(query, "$1")
	return strings.Join(strings.Fields(query), " ")
}

func unsafeAgentTurnResearchToken(token string) bool {
	token = strings.TrimSpace(token)
	lower := strings.ToLower(token)
	if strings.Contains(lower, "file://") || strings.Contains(token, "~/") || strings.Contains(token, `~\`) {
		return true
	}
	if strings.HasPrefix(token, "/") || strings.Contains(token, "/Users/") || strings.Contains(token, "/private/") || strings.Contains(token, "/tmp/") || strings.Contains(token, "/var/") {
		return true
	}
	if len(token) >= 3 && unicode.IsLetter(rune(token[0])) && token[1] == ':' && (token[2] == '\\' || token[2] == '/') {
		return true
	}
	return strings.Contains(token, `:\`)
}
