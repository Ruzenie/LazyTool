package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type StartDiscussionRequest struct {
	Topic            string                   `json:"topic"`
	Participants     []discussion.Participant `json:"participants"`
	MaxRounds        int                      `json:"max_rounds"`
	PresetID         string                   `json:"preset_id"`
	AgentIDs         []string                 `json:"agent_ids"`
	Provider         string                   `json:"provider"`
	Model            string                   `json:"model"`
	StageMode        string                   `json:"stage_mode"`
	StartImmediately *bool                    `json:"start_immediately"`
}

type DiscussionResponse struct {
	ID               string                    `json:"id"`
	ConsensusReached bool                      `json:"consensus_reached"`
	ConsensusScore   float64                   `json:"consensus_score"`
	RoundsUsed       int                       `json:"rounds_used"`
	FinalPlan        string                    `json:"final_plan"`
	History          []discussion.RoundMessage `json:"history"`
}

type DiscussionStreamEvent struct {
	Type             string  `json:"type"`
	ID               string  `json:"id,omitempty"`
	Participant      string  `json:"participant,omitempty"`
	Content          string  `json:"content,omitempty"`
	Round            int     `json:"round,omitempty"`
	ConsensusReached bool    `json:"consensus_reached,omitempty"`
	ConsensusScore   float64 `json:"consensus_score,omitempty"`
	RoundsUsed       int     `json:"rounds_used,omitempty"`
	FinalPlan        string  `json:"final_plan,omitempty"`
	Message          string  `json:"message,omitempty"`
}

type DiscussionArtifactRequest struct {
	Topic         string                    `json:"topic"`
	ArtifactType  string                    `json:"artifact_type"`
	Summary       string                    `json:"summary"`
	SolutionDraft string                    `json:"solution_draft"`
	PlanDraft     string                    `json:"plan_draft"`
	Messages      []discussion.RoundMessage `json:"messages"`
	Provider      string                    `json:"provider"`
	Model         string                    `json:"model"`
}

type DiscussionArtifactResponse struct {
	ArtifactType string `json:"artifact_type"`
	Content      string `json:"content"`
	AgentID      string `json:"agent_id"`
	AgentName    string `json:"agent_name"`
}

type DiscussionMessageRequest struct {
	Content string `json:"content"`
	Mode    string `json:"mode"`
}

type DiscussionMessageResponse struct {
	SessionID       string `json:"session_id"`
	MessageID       string `json:"message_id"`
	Classification  string `json:"classification"`
	SuggestedAction string `json:"suggested_action"`
}

type DiscussionStageActionRequest struct {
	Action          string `json:"action"`
	ClientRequestID string `json:"client_request_id"`
}

type DiscussionStageActionResponse struct {
	SessionID string `json:"session_id"`
	RunID     string `json:"run_id"`
	Stage     string `json:"stage"`
	Status    string `json:"status"`
	StreamURL string `json:"stream_url"`
}

func (s *Server) StartDiscussion(w http.ResponseWriter, r *http.Request) {
	var req StartDiscussionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if req.StartImmediately != nil || strings.TrimSpace(req.StageMode) != "" {
		s.CreateDiscussionSession(w, r, req)
		return
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		http.Error(w, "no LLM providers configured", 503)
		return
	}

	maxRounds := req.MaxRounds
	if maxRounds == 0 {
		maxRounds = s.discussionCfg.MaxRounds
	}

	room := discussion.NewRoom(discussion.RoomConfig{
		MaxRounds:        maxRounds,
		MaxTokensPerTurn: s.discussionCfg.MaxTokensPerTurn,
		ConsensusThresh:  s.discussionCfg.ConsensusThresh,
	}, llmClient)

	participants, err := s.resolveDiscussionParticipants(req, llmClient)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for _, p := range participants {
		room.AddParticipant(p)
	}

	result, err := room.Run(r.Context(), req.Topic)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(DiscussionResponse{
		ID:               "discussion-" + time.Now().Format("20060102150405.000000000"),
		ConsensusReached: result.ConsensusReached,
		ConsensusScore:   result.ConsensusScore,
		RoundsUsed:       result.RoundsUsed,
		FinalPlan:        result.FinalPlan,
		History:          result.History,
	})
}

func (s *Server) StreamDiscussion(w http.ResponseWriter, r *http.Request) {
	var req StartDiscussionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		http.Error(w, "no LLM providers configured", http.StatusServiceUnavailable)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	maxRounds := req.MaxRounds
	if maxRounds == 0 {
		maxRounds = s.discussionCfg.MaxRounds
	}

	room := discussion.NewRoom(discussion.RoomConfig{
		MaxRounds:        maxRounds,
		MaxTokensPerTurn: s.discussionCfg.MaxTokensPerTurn,
		ConsensusThresh:  s.discussionCfg.ConsensusThresh,
	}, llmClient)

	participants, err := s.resolveDiscussionParticipants(req, llmClient)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for _, p := range participants {
		room.AddParticipant(p)
	}

	id := "discussion-" + time.Now().Format("20060102150405.000000000")
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	encoder := json.NewEncoder(w)
	writeEvent := func(event DiscussionStreamEvent) {
		event.ID = id
		_ = encoder.Encode(event)
		flusher.Flush()
	}

	writeEvent(DiscussionStreamEvent{Type: "started", Message: "discussion started"})
	result, err := room.RunStream(r.Context(), req.Topic, discussion.RoomStreamCallbacks{
		OnMessage: func(message discussion.RoundMessage) {
			writeEvent(DiscussionStreamEvent{
				Type:        "message",
				Participant: message.Participant,
				Content:     message.Content,
				Round:       message.Round,
			})
		},
		OnHeartbeat: func() {
			writeEvent(DiscussionStreamEvent{Type: "heartbeat"})
		},
	})
	if err != nil {
		writeEvent(DiscussionStreamEvent{Type: "error", Message: err.Error()})
		return
	}

	writeEvent(DiscussionStreamEvent{
		Type:             "final",
		ConsensusReached: result.ConsensusReached,
		ConsensusScore:   result.ConsensusScore,
		RoundsUsed:       result.RoundsUsed,
		FinalPlan:        result.FinalPlan,
	})
}

func (s *Server) CreateDiscussionSession(w http.ResponseWriter, r *http.Request, req StartDiscussionRequest) {
	topic := strings.TrimSpace(req.Topic)
	if topic == "" {
		http.Error(w, "topic is required", http.StatusBadRequest)
		return
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		http.Error(w, "no LLM providers configured", http.StatusServiceUnavailable)
		return
	}

	participants, err := s.resolveDiscussionParticipants(req, llmClient)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(participants) == 0 {
		http.Error(w, "discussion participants are required", http.StatusBadRequest)
		return
	}

	now := time.Now().UTC()
	id := "discussion-" + now.Format("20060102150405.000000000")
	maxRounds := req.MaxRounds
	if maxRounds <= 0 {
		maxRounds = s.discussionCfg.MaxRounds
	}
	if maxRounds <= 0 {
		maxRounds = 1
	}
	session := discussion.DiscussionSession{
		ID:           id,
		Topic:        topic,
		PresetID:     strings.TrimSpace(req.PresetID),
		Stage:        discussion.StageDiscussion,
		Status:       discussion.StatusIdle,
		Participants: participants,
		MaxRounds:    maxRounds,
		StreamURL:    discussionSessionStreamURL(id, ""),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	session = s.discussionStore().Save(session)

	if req.StartImmediately != nil && *req.StartImmediately {
		resp, ok, err := s.runDiscussionStageAction(session.ID, DiscussionStageActionRequest{Action: "run_round"})
		if err != nil {
			http.Error(w, err.Error(), statusForStageActionError(err))
			return
		}
		if !ok {
			http.Error(w, "failed to start discussion", http.StatusInternalServerError)
			return
		}
		session, _ = s.discussionStore().Get(resp.SessionID)
	}

	writeJSON(w, http.StatusCreated, session)
}

func (s *Server) GetDiscussionSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	session, ok := s.discussionStore().Get(id)
	if !ok {
		http.Error(w, "discussion session not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, session)
}

func (s *Server) PostDiscussionMessage(w http.ResponseWriter, r *http.Request) {
	var req DiscussionMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		http.Error(w, "content is required", http.StatusBadRequest)
		return
	}
	id := chi.URLParam(r, "id")
	classification := classifyDiscussionMessage(req.Mode, content)
	var messageID string
	_, err := s.discussionStore().Update(id, func(session *discussion.DiscussionSession) error {
		if session.Status == discussion.StatusRunning {
			return errString("discussion session is running")
		}
		messageID = fmt.Sprintf("%s-msg-%d", session.ID, len(session.Messages)+1)
		session.Messages = append(session.Messages, discussion.DiscussionMessage{
			ID:         messageID,
			SenderType: discussion.SenderUser,
			SenderID:   "user",
			Content:    content,
			Round:      currentSessionRound(*session),
			Stage:      session.Stage,
			CreatedAt:  time.Now().UTC(),
		})
		session.Status = discussion.StatusWaitingUser
		session.SuggestedNextAction = suggestedActionForMessage(classification)
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), statusForStageActionError(err))
		return
	}
	writeJSON(w, http.StatusOK, DiscussionMessageResponse{
		SessionID:       id,
		MessageID:       messageID,
		Classification:  classification,
		SuggestedAction: suggestedActionForMessage(classification),
	})
}

func (s *Server) PostDiscussionStageAction(w http.ResponseWriter, r *http.Request) {
	var req DiscussionStageActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	resp, ok, err := s.runDiscussionStageAction(chi.URLParam(r, "id"), req)
	if err != nil {
		http.Error(w, err.Error(), statusForStageActionError(err))
		return
	}
	if !ok {
		http.Error(w, "discussion session not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) StreamDiscussionSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	session, ok := s.discussionStore().Get(id)
	if !ok {
		http.Error(w, "discussion session not found", http.StatusNotFound)
		return
	}
	runID := strings.TrimSpace(r.URL.Query().Get("run_id"))
	if runID == "" {
		runID = session.ActiveRunID
	}
	events := s.discussionStore().GetRun(id, runID)
	if len(events) == 0 {
		events = []discussion.DiscussionRunEvent{
			{Type: "started", ID: session.ID, RunID: runID, Stage: session.Stage, Status: session.Status},
			{Type: "final", ID: session.ID, RunID: runID, Stage: session.Stage, Status: session.Status},
		}
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	encoder := json.NewEncoder(w)
	for _, event := range events {
		_ = encoder.Encode(event)
	}
}

func (s *Server) CreateDiscussionArtifact(w http.ResponseWriter, r *http.Request) {
	var req DiscussionArtifactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	artifactType := strings.TrimSpace(req.ArtifactType)
	agentID, ok := discussionArtifactAgentID(artifactType)
	if !ok {
		http.Error(w, "unsupported discussion artifact type", http.StatusBadRequest)
		return
	}
	topic := strings.TrimSpace(req.Topic)
	if topic == "" {
		http.Error(w, "topic is required", http.StatusBadRequest)
		return
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		http.Error(w, "no LLM providers configured", http.StatusServiceUnavailable)
		return
	}

	defaults, err := discussionParticipantDefaults(StartDiscussionRequest{
		Provider: req.Provider,
		Model:    req.Model,
	}, llmClient)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	participants, err := discussion.ParticipantsFromAgents([]string{agentID}, defaults)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	participant := participants[0]
	prompt := buildDiscussionArtifactPrompt(req)
	maxTokens := s.discussionCfg.MaxTokensPerTurn
	if maxTokens <= 0 {
		maxTokens = 1200
	}
	system := fmt.Sprintf("You are %s (role: %s). %s Keep output concise and structured.", participant.Name, participant.Role, participant.System)
	content, err := llmClient.Chat(r.Context(), participant.Provider, participant.Model, system, prompt, maxTokens)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, DiscussionArtifactResponse{
		ArtifactType: artifactType,
		Content:      strings.TrimSpace(content),
		AgentID:      agentID,
		AgentName:    participant.Name,
	})
}

func (s *Server) runDiscussionStageAction(sessionID string, req DiscussionStageActionRequest) (DiscussionStageActionResponse, bool, error) {
	action := strings.TrimSpace(req.Action)
	if action == "" {
		return DiscussionStageActionResponse{}, true, errString("action is required")
	}
	if replay, ok := s.discussionStore().GetReplay(sessionID, action, req.ClientRequestID); ok {
		return DiscussionStageActionResponse{
			SessionID: sessionID,
			RunID:     replay.RunID,
			Stage:     string(replay.Stage),
			Status:    string(replay.Status),
			StreamURL: replay.StreamURL,
		}, true, nil
	}

	session, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return DiscussionStageActionResponse{}, false, nil
	}
	if session.Status == discussion.StatusRunning && action != "pause" {
		return DiscussionStageActionResponse{}, true, errString("discussion session is already running")
	}
	runID := "run-" + time.Now().UTC().Format("20060102150405.000000000")
	session, err := s.discussionStore().Update(sessionID, func(session *discussion.DiscussionSession) error {
		if action == "pause" {
			session.Status = discussion.StatusWaitingUser
			session.ActiveRunID = ""
			session.SuggestedNextAction = suggestedNextStageAction(session.Stage)
			return nil
		}
		session.Status = discussion.StatusRunning
		session.ActiveRunID = runID
		return nil
	})
	if err != nil {
		return DiscussionStageActionResponse{}, true, err
	}

	var events []discussion.DiscussionRunEvent
	events = append(events, discussion.DiscussionRunEvent{Type: "started", ID: session.ID, RunID: runID, Stage: session.Stage, Status: session.Status})
	switch action {
	case "run_round":
		events, err = s.runSessionRound(session.ID, runID, events)
	case "generate_solution":
		events, err = s.createSessionArtifact(session.ID, runID, discussion.ArtifactSolutionDraft, discussion.StageSolution, events)
	case "decompose_plan":
		events, err = s.createSessionArtifact(session.ID, runID, discussion.ArtifactPlanDraft, discussion.StagePlan, events)
	case "draft_dispatch":
		events, err = s.createSessionArtifact(session.ID, runID, discussion.ArtifactDispatchDraft, discussion.StageDispatch, events)
	case "pause":
		events = append(events, discussion.DiscussionRunEvent{Type: "stage_changed", ID: session.ID, RunID: runID, Stage: session.Stage, Status: discussion.StatusWaitingUser})
	default:
		err = errString("unsupported discussion stage action")
	}
	if err != nil {
		_, _ = s.discussionStore().Update(sessionID, func(session *discussion.DiscussionSession) error {
			session.Status = discussion.StatusFailed
			session.ActiveRunID = ""
			return nil
		})
		return DiscussionStageActionResponse{}, true, err
	}
	finalSession, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return DiscussionStageActionResponse{}, false, nil
	}
	events = append(events, discussion.DiscussionRunEvent{Type: "final", ID: sessionID, RunID: runID, Stage: finalSession.Stage, Status: finalSession.Status})
	s.discussionStore().SaveRun(sessionID, runID, events)
	resp := DiscussionStageActionResponse{
		SessionID: sessionID,
		RunID:     runID,
		Stage:     string(finalSession.Stage),
		Status:    string(finalSession.Status),
		StreamURL: discussionSessionStreamURL(sessionID, runID),
	}
	s.discussionStore().SaveReplay(sessionID, action, req.ClientRequestID, discussion.StageActionReplay{
		RunID:     resp.RunID,
		Stage:     finalSession.Stage,
		Status:    finalSession.Status,
		StreamURL: resp.StreamURL,
	})
	return resp, true, nil
}

func (s *Server) runSessionRound(sessionID, runID string, events []discussion.DiscussionRunEvent) ([]discussion.DiscussionRunEvent, error) {
	session, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return events, errString("discussion session not found")
	}
	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		return events, errString("no LLM providers configured")
	}
	round := currentSessionRound(session) + 1
	participants := participantsForSessionRound(session)
	for _, participant := range participants {
		system := fmt.Sprintf("You are %s (role: %s). %s Keep responses concise.", participant.Name, participant.Role, participant.System)
		prompt := buildSessionRoundPrompt(session, participant, round)
		content, err := llmClient.Chat(context.Background(), participant.Provider, participant.Model, system, prompt, s.maxDiscussionTokens())
		if err != nil {
			content = fmt.Sprintf("[error: %v]", err)
		}
		message := discussion.DiscussionMessage{
			ID:         fmt.Sprintf("%s-msg-%d", session.ID, len(session.Messages)+len(events)+1),
			SenderType: discussion.SenderAgent,
			SenderID:   participant.ID,
			Content:    strings.TrimSpace(content),
			Round:      round,
			Stage:      discussion.StageDiscussion,
			CreatedAt:  time.Now().UTC(),
		}
		messageCopy := message
		events = append(events, discussion.DiscussionRunEvent{Type: "message", ID: session.ID, RunID: runID, Stage: discussion.StageDiscussion, Status: discussion.StatusRunning, Message: &messageCopy})
		_, err = s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
			session.Messages = append(session.Messages, message)
			return nil
		})
		if err != nil {
			return events, err
		}
	}
	updated, err := s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
		session.Stage = discussion.StageDiscussion
		session.Status = discussion.StatusWaitingUser
		session.ActiveRunID = ""
		session.SuggestedNextAction = "generate_solution"
		return nil
	})
	if err != nil {
		return events, err
	}
	events = append(events,
		discussion.DiscussionRunEvent{Type: "suggestion", ID: session.ID, RunID: runID, Stage: updated.Stage, Status: updated.Status, SuggestedAction: updated.SuggestedNextAction, Text: "可以进入生成方案。"},
		discussion.DiscussionRunEvent{Type: "stage_changed", ID: session.ID, RunID: runID, Stage: updated.Stage, Status: updated.Status},
	)
	return events, nil
}

func (s *Server) createSessionArtifact(sessionID, runID string, artifactType discussion.ArtifactType, stage discussion.DiscussionStage, events []discussion.DiscussionRunEvent) ([]discussion.DiscussionRunEvent, error) {
	session, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return events, errString("discussion session not found")
	}
	if !canRunArtifactAction(session.Stage, artifactType) {
		return events, fmt.Errorf("cannot create %s from stage %s", artifactType, session.Stage)
	}
	agentID := artifactAgentForType(artifactType)
	defaults := discussion.ParticipantDefaults{}
	if len(session.Participants) > 0 {
		defaults.Provider = session.Participants[0].Provider
		defaults.Model = session.Participants[0].Model
	}
	participants, err := discussion.ParticipantsFromAgents([]string{agentID}, defaults)
	if err != nil {
		return events, err
	}
	participant := participants[0]
	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		return events, errString("no LLM providers configured")
	}
	req := artifactRequestFromSession(session, artifactType)
	prompt := buildDiscussionArtifactPrompt(req)
	system := fmt.Sprintf("You are %s (role: %s). %s Keep output concise and structured.", participant.Name, participant.Role, participant.System)
	content, err := llmClient.Chat(context.Background(), participant.Provider, participant.Model, system, prompt, s.maxDiscussionTokens())
	if err != nil {
		return events, err
	}
	sourceIDs := make([]string, 0, len(session.Messages))
	for _, message := range session.Messages {
		sourceIDs = append(sourceIDs, message.ID)
	}
	var artifact discussion.DiscussionArtifact
	updated, err := s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
		artifact = upsertSessionArtifact(session, artifactType, stage, strings.TrimSpace(content), sourceIDs)
		session.Stage = stage
		session.Status = discussion.StatusWaitingUser
		session.ActiveRunID = ""
		session.SuggestedNextAction = suggestedNextStageAction(stage)
		return nil
	})
	if err != nil {
		return events, err
	}
	artifactCopy := artifact
	events = append(events,
		discussion.DiscussionRunEvent{Type: "artifact_updated", ID: session.ID, RunID: runID, Stage: updated.Stage, Status: updated.Status, Artifact: &artifactCopy},
		discussion.DiscussionRunEvent{Type: "suggestion", ID: session.ID, RunID: runID, Stage: updated.Stage, Status: updated.Status, SuggestedAction: updated.SuggestedNextAction},
		discussion.DiscussionRunEvent{Type: "stage_changed", ID: session.ID, RunID: runID, Stage: updated.Stage, Status: updated.Status},
	)
	return events, nil
}

func (s *Server) resolveDiscussionParticipants(req StartDiscussionRequest, llmClient discussion.LLMClient) ([]discussion.Participant, error) {
	if len(req.Participants) > 0 {
		return req.Participants, nil
	}

	agentIDs := append([]string(nil), req.AgentIDs...)
	if len(agentIDs) == 0 && strings.TrimSpace(req.PresetID) != "" {
		preset, ok := discussion.FindDiscussionPreset(strings.TrimSpace(req.PresetID))
		if !ok {
			return nil, fmt.Errorf("unknown discussion preset: %s", req.PresetID)
		}
		agentIDs = append(agentIDs, preset.AgentIDs...)
	}
	if len(agentIDs) == 0 {
		return nil, nil
	}

	defaults, err := discussionParticipantDefaults(req, llmClient)
	if err != nil {
		return nil, err
	}
	return discussion.ParticipantsFromAgents(agentIDs, defaults)
}

func discussionArtifactAgentID(artifactType string) (string, bool) {
	switch artifactType {
	case "solution":
		return "solution_writer", true
	case "plan":
		return "plan_decomposer", true
	case "dispatch":
		return "task_dispatcher", true
	default:
		return "", false
	}
}

func buildDiscussionArtifactPrompt(req DiscussionArtifactRequest) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "讨论主题：%s\n\n", strings.TrimSpace(req.Topic))
	if summary := strings.TrimSpace(req.Summary); summary != "" {
		fmt.Fprintf(&sb, "讨论共识摘要：\n%s\n\n", summary)
	}
	if solutionDraft := strings.TrimSpace(req.SolutionDraft); solutionDraft != "" {
		fmt.Fprintf(&sb, "方案草案：\n%s\n\n", solutionDraft)
	}
	if planDraft := strings.TrimSpace(req.PlanDraft); planDraft != "" {
		fmt.Fprintf(&sb, "计划草案：\n%s\n\n", planDraft)
	}
	if len(req.Messages) > 0 {
		sb.WriteString("讨论记录：\n")
		for _, message := range req.Messages {
			participant := strings.TrimSpace(message.Participant)
			if participant == "" {
				participant = "未知"
			}
			fmt.Fprintf(&sb, "[第 %d 轮][%s] %s\n\n", message.Round, participant, strings.TrimSpace(message.Content))
		}
	}
	switch strings.TrimSpace(req.ArtifactType) {
	case "solution":
		sb.WriteString("请生成结构化方案。必须包含：目标、约束、推荐方案、关键取舍、风险、待确认问题、验收标准。")
	case "plan":
		sb.WriteString("请把方案拆成可执行计划。必须包含：阶段、任务、依赖、涉及模块、验证方式、回滚点。")
	case "dispatch":
		sb.WriteString("请整理成可下发任务单草案，但不要执行。必须包含：任务标题、目标、上下文、建议执行者、验证命令、风险提示。")
	}
	return sb.String()
}

func discussionParticipantDefaults(req StartDiscussionRequest, llmClient discussion.LLMClient) (discussion.ParticipantDefaults, error) {
	provider := strings.TrimSpace(req.Provider)
	model := strings.TrimSpace(req.Model)
	if provider == "" && model != "" {
		return discussion.ParticipantDefaults{}, fmt.Errorf("provider is required when model is specified")
	}
	if llmClient == nil {
		return discussion.ParticipantDefaults{}, fmt.Errorf("no LLM providers configured")
	}
	providers := llmClient.ListProviders()
	sort.Slice(providers, func(i, j int) bool {
		return providers[i].Name < providers[j].Name
	})
	if provider != "" {
		for _, info := range providers {
			if info.Name != provider {
				continue
			}
			if !info.Available {
				return discussion.ParticipantDefaults{}, fmt.Errorf("provider is not available: %s", provider)
			}
			if model == "" {
				model = info.DefaultModel
			}
			if model == "" {
				return discussion.ParticipantDefaults{}, fmt.Errorf("no default model configured for provider: %s", provider)
			}
			return discussion.ParticipantDefaults{Provider: provider, Model: model}, nil
		}
		return discussion.ParticipantDefaults{}, fmt.Errorf("provider is not available: %s", provider)
	}
	for _, info := range providers {
		if !info.Available {
			continue
		}
		provider = info.Name
		if model == "" {
			model = info.DefaultModel
		}
		if provider != "" && model != "" {
			return discussion.ParticipantDefaults{Provider: provider, Model: model}, nil
		}
	}
	if provider == "" || model == "" {
		return discussion.ParticipantDefaults{}, fmt.Errorf("no available LLM provider/model configured")
	}
	return discussion.ParticipantDefaults{Provider: provider, Model: model}, nil
}

func (s *Server) discussionStore() *discussion.SessionStore {
	if s.discussionSessions == nil {
		s.discussionSessions = discussion.NewSessionStore()
	}
	return s.discussionSessions
}

func (s *Server) maxDiscussionTokens() int {
	if s.discussionCfg.MaxTokensPerTurn > 0 {
		return s.discussionCfg.MaxTokensPerTurn
	}
	return 1200
}

func discussionSessionStreamURL(sessionID, runID string) string {
	url := "/api/discussions/" + sessionID + "/stream"
	if strings.TrimSpace(runID) != "" {
		url += "?run_id=" + runID
	}
	return url
}

func currentSessionRound(session discussion.DiscussionSession) int {
	round := 0
	for _, message := range session.Messages {
		if message.Round > round {
			round = message.Round
		}
	}
	return round
}

func classifyDiscussionMessage(mode, content string) string {
	switch strings.TrimSpace(mode) {
	case "command", "opinion", "mention", "all":
		return strings.TrimSpace(mode)
	}
	if strings.Contains(content, "@") {
		return "mention"
	}
	lower := strings.ToLower(content)
	if strings.Contains(content, "总结") || strings.Contains(content, "方案") || strings.Contains(content, "停止") || strings.Contains(lower, "stop") {
		return "command"
	}
	return "opinion"
}

func suggestedActionForMessage(classification string) string {
	switch classification {
	case "command":
		return "generate_solution"
	default:
		return "run_round"
	}
}

func suggestedNextStageAction(stage discussion.DiscussionStage) string {
	switch stage {
	case discussion.StageDiscussion:
		return "generate_solution"
	case discussion.StageSolution:
		return "decompose_plan"
	case discussion.StagePlan:
		return "draft_dispatch"
	default:
		return ""
	}
}

func participantsForSessionRound(session discussion.DiscussionSession) []discussion.Participant {
	lastUserMessage := lastUserSessionMessage(session)
	if lastUserMessage == nil || !strings.Contains(lastUserMessage.Content, "@") {
		return append([]discussion.Participant(nil), session.Participants...)
	}
	mentioned := strings.TrimSpace(strings.TrimPrefix(lastUserMessage.Content, "@"))
	for _, participant := range session.Participants {
		if strings.Contains(mentioned, participant.Name) {
			return []discussion.Participant{participant}
		}
	}
	return append([]discussion.Participant(nil), session.Participants...)
}

func lastUserSessionMessage(session discussion.DiscussionSession) *discussion.DiscussionMessage {
	for i := len(session.Messages) - 1; i >= 0; i-- {
		if session.Messages[i].SenderType == discussion.SenderUser {
			return &session.Messages[i]
		}
	}
	return nil
}

func buildSessionRoundPrompt(session discussion.DiscussionSession, participant discussion.Participant, round int) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Topic: %s\n\n", session.Topic)
	if lastUser := lastUserSessionMessage(session); lastUser != nil {
		fmt.Fprintf(&sb, "User input: %s\n\n", lastUser.Content)
	}
	if len(session.Messages) > 0 {
		sb.WriteString("Current discussion context:\n")
		for _, message := range session.Messages {
			if message.SenderType == discussion.SenderAgent && message.SenderID == participant.ID {
				continue
			}
			fmt.Fprintf(&sb, "[%s][round %d] %s\n", message.SenderID, message.Round, strings.TrimSpace(message.Content))
		}
		sb.WriteString("\n")
	}
	if round <= 1 {
		sb.WriteString("Give your initial proposal from your role.")
	} else {
		sb.WriteString("Respond to the latest user input and update your position. Avoid repeating settled points.")
	}
	return sb.String()
}

func artifactAgentForType(artifactType discussion.ArtifactType) string {
	switch artifactType {
	case discussion.ArtifactSolutionDraft:
		return "solution_writer"
	case discussion.ArtifactPlanDraft:
		return "plan_decomposer"
	case discussion.ArtifactDispatchDraft:
		return "task_dispatcher"
	default:
		return "solution_writer"
	}
}

func canRunArtifactAction(stage discussion.DiscussionStage, artifactType discussion.ArtifactType) bool {
	switch artifactType {
	case discussion.ArtifactSolutionDraft:
		return stage == discussion.StageDiscussion || stage == discussion.StageSolution || stage == discussion.StagePlan || stage == discussion.StageDispatch
	case discussion.ArtifactPlanDraft:
		return stage == discussion.StageSolution || stage == discussion.StagePlan || stage == discussion.StageDispatch
	case discussion.ArtifactDispatchDraft:
		return stage == discussion.StagePlan || stage == discussion.StageDispatch
	default:
		return false
	}
}

func artifactRequestFromSession(session discussion.DiscussionSession, artifactType discussion.ArtifactType) DiscussionArtifactRequest {
	req := DiscussionArtifactRequest{
		Topic:        session.Topic,
		ArtifactType: artifactRequestType(artifactType),
		Messages:     make([]discussion.RoundMessage, 0, len(session.Messages)),
	}
	for _, artifact := range session.Artifacts {
		switch artifact.Type {
		case discussion.ArtifactSolutionDraft:
			req.SolutionDraft = artifact.Content
		case discussion.ArtifactPlanDraft:
			req.PlanDraft = artifact.Content
		case discussion.ArtifactConsensus:
			req.Summary = artifact.Content
		}
	}
	for _, message := range session.Messages {
		req.Messages = append(req.Messages, discussion.RoundMessage{
			Participant: message.SenderID,
			Content:     message.Content,
			Round:       message.Round,
		})
	}
	if len(session.Participants) > 0 {
		req.Provider = session.Participants[0].Provider
		req.Model = session.Participants[0].Model
	}
	return req
}

func artifactRequestType(artifactType discussion.ArtifactType) string {
	switch artifactType {
	case discussion.ArtifactSolutionDraft:
		return "solution"
	case discussion.ArtifactPlanDraft:
		return "plan"
	case discussion.ArtifactDispatchDraft:
		return "dispatch"
	default:
		return string(artifactType)
	}
}

func upsertSessionArtifact(session *discussion.DiscussionSession, artifactType discussion.ArtifactType, stage discussion.DiscussionStage, content string, sourceIDs []string) discussion.DiscussionArtifact {
	now := time.Now().UTC()
	artifactID := session.ID + ":" + string(artifactType)
	for i := range session.Artifacts {
		if session.Artifacts[i].Type == artifactType {
			session.Artifacts[i].Stage = stage
			session.Artifacts[i].Status = discussion.ArtifactReady
			session.Artifacts[i].Version++
			session.Artifacts[i].Content = content
			session.Artifacts[i].SourceMessageIDs = append([]string(nil), sourceIDs...)
			session.Artifacts[i].Error = ""
			session.Artifacts[i].UpdatedAt = now
			return session.Artifacts[i]
		}
	}
	artifact := discussion.DiscussionArtifact{
		ID:               artifactID,
		Type:             artifactType,
		Stage:            stage,
		Status:           discussion.ArtifactReady,
		Version:          1,
		Content:          content,
		SourceMessageIDs: append([]string(nil), sourceIDs...),
		UpdatedAt:        now,
	}
	session.Artifacts = append(session.Artifacts, artifact)
	return artifact
}

func statusForStageActionError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	message := err.Error()
	if strings.Contains(message, "not found") {
		return http.StatusNotFound
	}
	if strings.Contains(message, "running") {
		return http.StatusConflict
	}
	return http.StatusBadRequest
}
