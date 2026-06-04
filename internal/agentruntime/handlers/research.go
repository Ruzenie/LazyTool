package handlers

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
)

const researchRunCreatedEvent = "research.run.created"

var (
	researchFileRefPattern       = regexp.MustCompile(`(?i)file://[^\s]+`)
	researchHomeRefPattern       = regexp.MustCompile(`(^|[\s"'(\[{=,;])~[/\\][^\s"']+`)
	researchUnixAbsPathPattern   = regexp.MustCompile(`(^|[\s"'(\[{=,;])/[^\s"']+`)
	researchWindowsPathPattern   = regexp.MustCompile(`(?i)(^|[\s"'(\[{=,;])[a-z]:[\\/][^\s"']+`)
	researchMacHomePathPattern   = regexp.MustCompile(`(^|[\s"'(\[{=,;])/(Users|home)/[^\s"']+`)
	researchKnownLocalDirPattern = regexp.MustCompile(`(^|[\s"'(\[{=,;])/(private|tmp|var)/[^\s"']+`)
)

type ResearchRunStartRequest struct {
	SessionID string
	Query     string
	History   []contract.AgentMessage
}

type ResearchRunRef struct {
	ID     string
	Status string
}

type ResearchRunStarter interface {
	StartResearchRun(context.Context, ResearchRunStartRequest) (ResearchRunRef, error)
}

type ResearchRunEvent struct {
	ID        string
	RunID     string
	Type      string
	Sequence  uint64
	CreatedAt time.Time
	Payload   map[string]any
}

type ResearchHandler struct {
	starter ResearchRunStarter
}

func NewResearchHandler(starter ResearchRunStarter) ResearchHandler {
	return ResearchHandler{starter: starter}
}

func (h ResearchHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if err := ctx.Err(); err != nil {
		return contract.AgentTurnResult{}, err
	}
	if h.starter == nil {
		return contract.AgentTurnResult{}, fmt.Errorf("research handler starter is nil")
	}

	emitResearchEvent(emit, contract.EventPipelineStarted, map[string]any{
		"kind":    string(contract.IntentKindResearch),
		"handler": "network_research",
	})

	rawQuery := firstNonEmptyResearchValue(turn.Route.Query, turn.Request.Message)
	query := SanitizeResearchQuery(rawQuery)
	runRef, err := h.starter.StartResearchRun(ctx, ResearchRunStartRequest{
		SessionID: strings.TrimSpace(turn.Request.SessionID),
		Query:     query,
		History:   turn.Request.History,
	})
	if err != nil {
		return contract.AgentTurnResult{}, err
	}

	runParams := contract.ResearchRunParams{
		ResearchRunID: runRef.ID,
		StreamURL:     "/api/research/runs/" + url.PathEscape(runRef.ID) + "/events",
		Status:        runRef.Status,
	}
	runPayload := runParams.ToMap()
	emitResearchEvent(emit, researchRunCreatedEvent, runPayload)

	escalation := researchEscalationForTurn(turn)
	traceData := mergeResearchMaps(runParams.ToMap(), escalation.ToTraceData())
	traceData["query_sanitized"] = query != strings.TrimSpace(rawQuery)

	artifact := contract.AgentArtifact{
		Type:    "research.run",
		ID:      runRef.ID,
		Title:   "联网研究",
		Payload: runParams.ToMap(),
	}
	proposal := contract.AgentProposal{
		Type:    "research.follow_run",
		ID:      researchProposalID(turn.Request.TurnID, "research-follow-run"),
		Title:   "查看联网研究进度",
		Payload: runParams.ToMap(),
	}
	emitResearchEvent(emit, contract.EventArtifactCreated, map[string]any{"artifact": artifact})
	emitResearchEvent(emit, contract.EventProposalCreated, map[string]any{"proposal": proposal})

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

func emitResearchEvent(emit pipeline.EventSink, eventType string, payload map[string]any) {
	if emit != nil {
		emit(eventType, payload)
	}
}

func ProjectResearchEventToAgentTurnEvent(turnID string, event ResearchRunEvent) contract.AgentTurnEvent {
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

func researchEscalationForTurn(turn pipeline.Turn) contract.ResearchEscalationReason {
	reason := strings.TrimSpace(turn.Route.Reason)
	if reason == "" {
		reason = "research route selected"
	}
	if turn.Request.ForceKind == contract.IntentKindResearch || turn.Request.ControlAction == contract.ControlSupplementWithResearch || turn.Request.AllowNetwork {
		return contract.UserResearchEscalation(reason, true)
	}
	return contract.SmartResearchEscalation(reason, turn.Route.AllowNetwork)
}

func mergeResearchMaps(left, right map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range left {
		out[key] = value
	}
	for key, value := range right {
		out[key] = value
	}
	return out
}

func researchProposalID(turnID, suffix string) string {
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

func SanitizeResearchQuery(query string) string {
	query = strings.TrimSpace(query)
	if query == "" {
		return "联网研究"
	}
	query = stripResearchLocalReferences(query)
	parts := strings.Fields(query)
	safe := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.Trim(part, " \t\r\n\"'()[]{}<>，。；;:,")
		if part == "" || unsafeResearchToken(part) {
			continue
		}
		safe = append(safe, part)
	}
	if len(safe) == 0 {
		return "联网研究"
	}
	return strings.Join(safe, " ")
}

func stripResearchLocalReferences(query string) string {
	query = researchFileRefPattern.ReplaceAllString(query, "")
	query = researchHomeRefPattern.ReplaceAllString(query, "$1")
	query = researchUnixAbsPathPattern.ReplaceAllString(query, "$1")
	query = researchWindowsPathPattern.ReplaceAllString(query, "$1")
	query = researchMacHomePathPattern.ReplaceAllString(query, "$1")
	query = researchKnownLocalDirPattern.ReplaceAllString(query, "$1")
	return strings.Join(strings.Fields(query), " ")
}

func unsafeResearchToken(token string) bool {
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
