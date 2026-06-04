package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agent"
	"github.com/ruzenie/lazy-tool/internal/agentcatalog"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/search"
)

// discussionIDCounter disambiguates session IDs created within the same
// timestamp resolution window. A timestamp alone can collide under rapid
// creation, which would let two sessions share one store entry.
var discussionIDCounter uint64

const (
	// maxDiscussionParticipants bounds how many agents one round can fan out to,
	// since each participant triggers an LLM call (and Room.runRound spawns one
	// goroutine per participant). This caps per-round cost and concurrency.
	maxDiscussionParticipants = 16
	// maxDiscussionBodyBytes bounds request bodies so a client cannot submit an
	// arbitrarily large payload (e.g. a huge participant list or topic).
	maxDiscussionBodyBytes = 1 << 20 // 1 MiB
)

// decodeDiscussionBody decodes a JSON request body with a size limit applied.
func decodeDiscussionBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxDiscussionBodyBytes)
	return json.NewDecoder(r.Body).Decode(dst)
}

func newDiscussionID() string {
	n := atomic.AddUint64(&discussionIDCounter, 1)
	return fmt.Sprintf("discussion-%s-%d", time.Now().UTC().Format("20060102150405.000000000"), n)
}

type StartDiscussionRequest struct {
	Topic            string                         `json:"topic"`
	Participants     []discussion.Participant       `json:"participants"`
	MaxRounds        int                            `json:"max_rounds"`
	PresetID         string                         `json:"preset_id"`
	AgentIDs         []string                       `json:"agent_ids"`
	AgentModels      map[string]AgentModelSelection `json:"agent_models"`
	Provider         string                         `json:"provider"`
	Model            string                         `json:"model"`
	StageMode        string                         `json:"stage_mode"`
	StartImmediately *bool                          `json:"start_immediately"`
}

type AgentModelSelection struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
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
	ArtifactType string         `json:"artifact_type"`
	Content      string         `json:"content"`
	ContentJSON  map[string]any `json:"content_json"`
	AgentID      string         `json:"agent_id"`
	AgentName    string         `json:"agent_name"`
}

type DiscussionMessageRequest struct {
	Content string `json:"content"`
	Mode    string `json:"mode"`
}

type DiscussionMessageResponse struct {
	SessionID       string   `json:"session_id"`
	MessageID       string   `json:"message_id"`
	Classification  string   `json:"classification"`
	Confidence      float64  `json:"confidence"`
	TargetAgentIDs  []string `json:"target_agent_ids"`
	SuggestedAction string   `json:"suggested_action"`
	Reason          string   `json:"reason"`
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
	if err := decodeDiscussionBody(w, r, &req); err != nil {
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
		ID:               newDiscussionID(),
		ConsensusReached: result.ConsensusReached,
		ConsensusScore:   result.ConsensusScore,
		RoundsUsed:       result.RoundsUsed,
		FinalPlan:        result.FinalPlan,
		History:          result.History,
	})
}

func (s *Server) StreamDiscussion(w http.ResponseWriter, r *http.Request) {
	var req StartDiscussionRequest
	if err := decodeDiscussionBody(w, r, &req); err != nil {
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

	id := newDiscussionID()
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
	session, err := s.createDiscussionSession(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), statusForCreateDiscussionSessionError(err))
		return
	}

	writeJSON(w, http.StatusCreated, session)
}

func (s *Server) createDiscussionSession(ctx context.Context, req StartDiscussionRequest) (discussion.DiscussionSession, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return discussion.DiscussionSession{}, err
	}
	topic := strings.TrimSpace(req.Topic)
	if topic == "" {
		return discussion.DiscussionSession{}, errString("topic is required")
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		return discussion.DiscussionSession{}, errString("no LLM providers configured")
	}

	participants, err := s.resolveDiscussionParticipants(req, llmClient)
	if err != nil {
		return discussion.DiscussionSession{}, err
	}
	if len(participants) == 0 {
		return discussion.DiscussionSession{}, errString("discussion participants are required")
	}

	now := time.Now().UTC()
	id := newDiscussionID()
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
	if err := ctx.Err(); err != nil {
		return discussion.DiscussionSession{}, err
	}
	session = s.discussionStore().Save(session)

	if req.StartImmediately != nil && *req.StartImmediately {
		if err := ctx.Err(); err != nil {
			return discussion.DiscussionSession{}, err
		}
		resp, ok, err := s.runDiscussionStageAction(session.ID, DiscussionStageActionRequest{Action: "run_round"})
		if err != nil {
			return discussion.DiscussionSession{}, err
		}
		if !ok {
			return discussion.DiscussionSession{}, errString("failed to start discussion")
		}
		session, _ = s.discussionStore().Get(resp.SessionID)
	}

	return session, nil
}

func (s *Server) ListDiscussionSessions(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.discussionStore().List())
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

func (s *Server) DeleteDiscussionSession(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		http.Error(w, "discussion session id is required", http.StatusBadRequest)
		return
	}
	if !s.discussionStore().Delete(id) {
		http.Error(w, "discussion session not found", http.StatusNotFound)
		return
	}
	s.deleteSearchDocument(search.SourceApp, "lazytool://discussions/"+id)
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "id": id})
}

func (s *Server) PostDiscussionMessage(w http.ResponseWriter, r *http.Request) {
	var req DiscussionMessageRequest
	if err := decodeDiscussionBody(w, r, &req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		http.Error(w, "content is required", http.StatusBadRequest)
		return
	}
	id := chi.URLParam(r, "id")
	session, ok := s.discussionStore().Get(id)
	if !ok {
		http.Error(w, "discussion session not found", http.StatusNotFound)
		return
	}
	classification := classifyDiscussionMessage(req.Mode, content, session)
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
		session.SuggestedNextAction = classification.SuggestedAction
		return nil
	})
	if err != nil {
		http.Error(w, err.Error(), statusForStageActionError(err))
		return
	}
	writeJSON(w, http.StatusOK, DiscussionMessageResponse{
		SessionID:       id,
		MessageID:       messageID,
		Classification:  classification.Type,
		Confidence:      classification.Confidence,
		TargetAgentIDs:  classification.TargetAgentIDs,
		SuggestedAction: classification.SuggestedAction,
		Reason:          classification.Reason,
	})
}

func (s *Server) PostDiscussionStageAction(w http.ResponseWriter, r *http.Request) {
	var req DiscussionStageActionRequest
	if err := decodeDiscussionBody(w, r, &req); err != nil {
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
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	encoder := json.NewEncoder(w)
	flusher, _ := w.(http.Flusher)
	sent := 0
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		events := s.discussionStore().GetRun(id, runID)
		for sent < len(events) {
			event := events[sent]
			if err := encoder.Encode(event); err != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
			sent++
			if event.Type == "final" || event.Type == "error" {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-deadline.C:
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) CreateDiscussionArtifact(w http.ResponseWriter, r *http.Request) {
	var req DiscussionArtifactRequest
	if err := decodeDiscussionBody(w, r, &req); err != nil {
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
	contentJSON := structuredArtifactContent(artifactType, content)

	writeJSON(w, http.StatusOK, DiscussionArtifactResponse{
		ArtifactType: artifactType,
		Content:      artifactDisplayContent(artifactType, contentJSON, content),
		ContentJSON:  contentJSON,
		AgentID:      agentID,
		AgentName:    participant.Name,
	})
}

func (s *Server) runDiscussionStageAction(sessionID string, req DiscussionStageActionRequest) (DiscussionStageActionResponse, bool, error) {
	action := strings.TrimSpace(req.Action)
	if action == "" {
		return DiscussionStageActionResponse{}, true, errString("action is required")
	}
	if !isSupportedDiscussionStageAction(action) {
		return DiscussionStageActionResponse{}, true, errString("unsupported discussion stage action")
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
	runID := "run-" + time.Now().UTC().Format("20060102150405.000000000")
	prevRunID := session.ActiveRunID
	session, err := s.discussionStore().Update(sessionID, func(session *discussion.DiscussionSession) error {
		if action == "pause" {
			session.Status = discussion.StatusWaitingUser
			session.ActiveRunID = ""
			session.SuggestedNextAction = suggestedNextStageAction(session.Stage)
			return nil
		}
		// Atomic check-and-set: the running guard must live inside the mutation
		// closure (under the store lock) so two concurrent run requests cannot
		// both observe Idle and both spawn a background run.
		if session.Status == discussion.StatusRunning {
			return errString("discussion session is already running")
		}
		session.Status = discussion.StatusRunning
		session.ActiveRunID = runID
		return nil
	})
	if err != nil {
		return DiscussionStageActionResponse{}, true, err
	}
	// Pause must actually stop the in-flight run, not just flip status.
	if action == "pause" {
		s.cancelRun(prevRunID)
	}

	resp := DiscussionStageActionResponse{
		SessionID: sessionID,
		RunID:     runID,
		Stage:     string(session.Stage),
		Status:    string(session.Status),
		StreamURL: discussionSessionStreamURL(sessionID, runID),
	}
	started := discussion.DiscussionRunEvent{Type: "started", ID: session.ID, RunID: runID, Stage: session.Stage, Status: session.Status}
	s.discussionStore().SaveRun(sessionID, runID, []discussion.DiscussionRunEvent{started})
	s.discussionStore().SaveReplay(sessionID, action, req.ClientRequestID, discussion.StageActionReplay{
		RunID:     resp.RunID,
		Stage:     session.Stage,
		Status:    session.Status,
		StreamURL: resp.StreamURL,
	})
	if action == "pause" {
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "stage_changed", Stage: session.Stage, Status: discussion.StatusWaitingUser})
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "final", Stage: session.Stage, Status: discussion.StatusWaitingUser})
		return resp, true, nil
	}
	go s.completeDiscussionStageAction(sessionID, runID, action, req.ClientRequestID)
	return resp, true, nil
}

func (s *Server) completeDiscussionStageAction(sessionID, runID, action, clientRequestID string) {
	ctx, cleanup := s.registerRunContext(runID)
	defer cleanup()

	// This runs in a background goroutine outside chi's Recoverer middleware, so
	// a panic here would crash the whole server. Recover, mark the session
	// failed, and emit an error event instead.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[discussion] run=%s session=%s action=%s panic: %v", runID, sessionID, action, r)
			failed, _ := s.discussionStore().Update(sessionID, func(session *discussion.DiscussionSession) error {
				session.Status = discussion.StatusFailed
				session.ActiveRunID = ""
				return nil
			})
			s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{
				Type:   "error",
				Stage:  failed.Stage,
				Status: failed.Status,
				Text:   fmt.Sprintf("internal error: %v", r),
			})
		}
	}()

	log.Printf("[discussion] run=%s session=%s action=%s started", runID, sessionID, action)
	var err error
	switch action {
	case "run_round":
		err = s.runSessionRound(ctx, sessionID, runID)
	case "generate_solution":
		err = s.createSessionArtifact(ctx, sessionID, runID, discussion.ArtifactSolutionDraft, discussion.StageSolution)
	case "decompose_plan":
		err = s.createSessionArtifact(ctx, sessionID, runID, discussion.ArtifactPlanDraft, discussion.StagePlan)
	case "draft_dispatch":
		err = s.createSessionArtifact(ctx, sessionID, runID, discussion.ArtifactDispatchDraft, discussion.StageDispatch)
	}
	if err != nil {
		log.Printf("[discussion] run=%s session=%s action=%s failed: %v", runID, sessionID, action, err)
		failed, _ := s.discussionStore().Update(sessionID, func(session *discussion.DiscussionSession) error {
			session.Status = discussion.StatusFailed
			session.ActiveRunID = ""
			return nil
		})
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{
			Type:   "error",
			Stage:  failed.Stage,
			Status: failed.Status,
			Text:   err.Error(),
		})
		return
	}
	finalSession, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return
	}
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "final", Stage: finalSession.Stage, Status: finalSession.Status})
	s.discussionStore().SaveReplay(sessionID, action, clientRequestID, discussion.StageActionReplay{
		RunID:     runID,
		Stage:     finalSession.Stage,
		Status:    finalSession.Status,
		StreamURL: discussionSessionStreamURL(sessionID, runID),
	})
	log.Printf("[discussion] run=%s session=%s action=%s completed stage=%s status=%s", runID, sessionID, action, finalSession.Stage, finalSession.Status)
}

func (s *Server) runSessionRound(ctx context.Context, sessionID, runID string) error {
	session, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return errString("discussion session not found")
	}
	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		return errString("no LLM providers configured")
	}
	round := currentSessionRound(session) + 1
	// Enforce the round cap so a client cannot drive unbounded LLM token cost.
	if maxRounds := sessionMaxRounds(session, s.discussionCfg.MaxRounds); round > maxRounds {
		return errString(fmt.Sprintf("discussion already reached the maximum of %d rounds", maxRounds))
	}
	participants := participantsForSessionRound(session)
	for _, participant := range participants {
		system := fmt.Sprintf("You are %s (role: %s). %s Keep responses concise.", participant.Name, participant.Role, participant.System)
		prompt := buildSessionRoundPrompt(session, participant, round)
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{
			Type:   "heartbeat",
			Stage:  discussion.StageDiscussion,
			Status: discussion.StatusRunning,
			Text:   fmt.Sprintf("%s思考中", participant.Name),
		})
		startedAt := time.Now()
		log.Printf("[discussion] run=%s session=%s round=%d agent=%s provider=%s model=%s start", runID, sessionID, round, participant.ID, participant.Provider, participant.Model)
		messageID := fmt.Sprintf("%s-msg-%d", session.ID, len(session.Messages)+1)
		startMessage := discussion.DiscussionMessage{
			ID:         messageID,
			SenderType: discussion.SenderAgent,
			SenderID:   participant.ID,
			Round:      round,
			Stage:      discussion.StageDiscussion,
			CreatedAt:  time.Now().UTC(),
		}
		startMessageCopy := startMessage
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "message_start", Stage: discussion.StageDiscussion, Status: discussion.StatusRunning, Message: &startMessageCopy})
		content, err := s.chatDiscussionParticipant(ctx, llmClient, participant, system, prompt, runID, sessionID, messageID)
		if err != nil {
			log.Printf("[discussion] run=%s session=%s round=%d agent=%s error after=%s: %v", runID, sessionID, round, participant.ID, time.Since(startedAt).Round(time.Millisecond), err)
			content = fmt.Sprintf("[error: %v]", err)
		} else {
			log.Printf("[discussion] run=%s session=%s round=%d agent=%s done after=%s chars=%d", runID, sessionID, round, participant.ID, time.Since(startedAt).Round(time.Millisecond), len(strings.TrimSpace(content)))
		}
		var message discussion.DiscussionMessage
		_, err = s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
			message = discussion.DiscussionMessage{
				ID:         messageID,
				SenderType: discussion.SenderAgent,
				SenderID:   participant.ID,
				Content:    strings.TrimSpace(content),
				Round:      round,
				Stage:      discussion.StageDiscussion,
				CreatedAt:  time.Now().UTC(),
			}
			session.Messages = append(session.Messages, message)
			return nil
		})
		if err != nil {
			return err
		}
		var workingNote discussion.DiscussionArtifact
		updated, err := s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
			workingNote = upsertWorkingNoteArtifact(session)
			return nil
		})
		if err != nil {
			return err
		}
		messageCopy := message
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "message", Stage: discussion.StageDiscussion, Status: discussion.StatusRunning, Message: &messageCopy})
		workingNoteCopy := workingNote
		s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "artifact_updated", Stage: updated.Stage, Status: updated.Status, Artifact: &workingNoteCopy})
		session = updated
	}
	// After all participants have spoken this round, score how much they agree.
	// This drives the consensus progress indicator. It costs one extra judge LLM
	// call per round and honors the cancelable run context (pause aborts it).
	consensus := s.evaluateSessionConsensus(ctx, llmClient, session, round)
	updated, err := s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
		session.Stage = discussion.StageDiscussion
		session.Status = discussion.StatusWaitingUser
		session.ActiveRunID = ""
		session.SuggestedNextAction = "generate_solution"
		session.ConsensusScore = consensus.Score
		session.ConsensusReached = consensus.Reached
		return nil
	})
	if err != nil {
		return err
	}
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{
		Type:             "consensus",
		Stage:            updated.Stage,
		Status:           updated.Status,
		ConsensusScore:   consensus.Score,
		ConsensusReached: consensus.Reached,
	})
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "suggestion", Stage: updated.Stage, Status: updated.Status, SuggestedAction: updated.SuggestedNextAction, Text: "可以进入生成方案。"})
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "stage_changed", Stage: updated.Stage, Status: updated.Status})
	return nil
}

// evaluateSessionConsensus scores agreement among the latest agent positions in
// the given round using the consensus judge. It returns a zero result (Score 0,
// not Reached) if there are too few positions or the context was canceled.
func (s *Server) evaluateSessionConsensus(ctx context.Context, llmClient discussion.LLMClient, session discussion.DiscussionSession, round int) discussion.ConsensusResult {
	if ctx.Err() != nil {
		return discussion.ConsensusResult{}
	}
	positions := latestRoundPositions(session, round)
	if len(positions) < 2 {
		// A single voice cannot diverge; treat as full agreement so the indicator
		// is not misleadingly stuck at 0 for solo sessions.
		return discussion.ConsensusResult{Score: 1.0, Reached: true}
	}
	provider, model := sessionConsensusJudge(session)
	threshold := s.discussionCfg.ConsensusThresh
	if threshold <= 0 {
		threshold = 0.8
	}
	return discussion.CheckConsensus(ctx, llmClient, positions, threshold, provider, model)
}

// latestRoundPositions returns the most recent agent message per participant in
// the given round, mirroring how Room.getLastPositions feeds the judge.
func latestRoundPositions(session discussion.DiscussionSession, round int) []discussion.RoundMessage {
	latest := map[string]discussion.DiscussionMessage{}
	for _, msg := range session.Messages {
		if msg.Round != round || msg.SenderType != discussion.SenderAgent {
			continue
		}
		latest[msg.SenderID] = msg
	}
	positions := make([]discussion.RoundMessage, 0, len(latest))
	for _, msg := range latest {
		positions = append(positions, discussion.RoundMessage{
			Participant: msg.SenderID,
			Content:     msg.Content,
			Round:       msg.Round,
		})
	}
	return positions
}

// sessionConsensusJudge picks the first participant with a configured provider
// to act as the judge model, falling back to empty (server default).
func sessionConsensusJudge(session discussion.DiscussionSession) (string, string) {
	for _, p := range session.Participants {
		if strings.TrimSpace(p.Provider) != "" {
			return p.Provider, p.Model
		}
	}
	return "", ""
}

func (s *Server) chatDiscussionParticipant(ctx context.Context, llmClient discussion.LLMClient, participant discussion.Participant, system, prompt, runID, sessionID, messageID string) (string, error) {
	if streaming, ok := llmClient.(discussion.StreamingLLMClient); ok {
		return streaming.ChatStream(ctx, participant.Provider, participant.Model, system, prompt, s.maxDiscussionTokens(), func(delta string) error {
			delta = strings.TrimRight(delta, "\x00")
			if delta == "" {
				return nil
			}
			s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{
				Type:   "message_delta",
				Stage:  discussion.StageDiscussion,
				Status: discussion.StatusRunning,
				Message: &discussion.DiscussionMessage{
					ID:         messageID,
					SenderType: discussion.SenderAgent,
					SenderID:   participant.ID,
					Content:    "",
					Stage:      discussion.StageDiscussion,
				},
				Text: delta,
			})
			return nil
		})
	}
	return llmClient.Chat(ctx, participant.Provider, participant.Model, system, prompt, s.maxDiscussionTokens())
}

func (s *Server) createSessionArtifact(ctx context.Context, sessionID, runID string, artifactType discussion.ArtifactType, stage discussion.DiscussionStage) error {
	session, ok := s.discussionStore().Get(sessionID)
	if !ok {
		return errString("discussion session not found")
	}
	if !canRunArtifactAction(session.Stage, artifactType) {
		return fmt.Errorf("cannot create %s from stage %s", artifactType, session.Stage)
	}
	agentID := artifactAgentForType(artifactType)
	defaults := discussion.ParticipantDefaults{}
	if len(session.Participants) > 0 {
		defaults.Provider = session.Participants[0].Provider
		defaults.Model = session.Participants[0].Model
	}
	participants, err := discussion.ParticipantsFromAgents([]string{agentID}, defaults)
	if err != nil {
		return err
	}
	participant := participants[0]
	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()
	if llmClient == nil {
		return errString("no LLM providers configured")
	}
	req := artifactRequestFromSession(session, artifactType)
	prompt := buildDiscussionArtifactPrompt(req)
	system := fmt.Sprintf("You are %s (role: %s). %s Keep output concise and structured.", participant.Name, participant.Role, participant.System)
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{
		Type:   "heartbeat",
		Stage:  stage,
		Status: discussion.StatusRunning,
		Text:   fmt.Sprintf("正在生成 %s", artifactType),
	})
	startedAt := time.Now()
	log.Printf("[discussion] run=%s session=%s artifact=%s agent=%s provider=%s model=%s start", runID, sessionID, artifactType, participant.ID, participant.Provider, participant.Model)
	content, err := llmClient.Chat(ctx, participant.Provider, participant.Model, system, prompt, s.maxDiscussionTokens())
	if err != nil {
		log.Printf("[discussion] run=%s session=%s artifact=%s agent=%s error after=%s: %v", runID, sessionID, artifactType, participant.ID, time.Since(startedAt).Round(time.Millisecond), err)
		return err
	}
	log.Printf("[discussion] run=%s session=%s artifact=%s agent=%s done after=%s chars=%d", runID, sessionID, artifactType, participant.ID, time.Since(startedAt).Round(time.Millisecond), len(strings.TrimSpace(content)))
	contentJSON := structuredArtifactContent(string(artifactRequestType(artifactType)), content)
	displayContent := artifactDisplayContent(string(artifactRequestType(artifactType)), contentJSON, content)
	sourceIDs := make([]string, 0, len(session.Messages))
	for _, message := range session.Messages {
		sourceIDs = append(sourceIDs, message.ID)
	}
	var artifact discussion.DiscussionArtifact
	updated, err := s.discussionStore().Update(session.ID, func(session *discussion.DiscussionSession) error {
		artifact = upsertSessionArtifact(session, artifactType, stage, displayContent, contentJSON, sourceIDs)
		session.Stage = stage
		session.Status = discussion.StatusWaitingUser
		session.ActiveRunID = ""
		session.SuggestedNextAction = suggestedNextStageAction(stage)
		return nil
	})
	if err != nil {
		return err
	}
	artifactCopy := artifact
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "artifact_updated", Stage: updated.Stage, Status: updated.Status, Artifact: &artifactCopy})
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "suggestion", Stage: updated.Stage, Status: updated.Status, SuggestedAction: updated.SuggestedNextAction})
	s.appendDiscussionRunEvent(sessionID, runID, discussion.DiscussionRunEvent{Type: "stage_changed", Stage: updated.Stage, Status: updated.Status})
	return nil
}

func (s *Server) resolveDiscussionParticipants(req StartDiscussionRequest, llmClient discussion.LLMClient) ([]discussion.Participant, error) {
	if len(req.Participants) > maxDiscussionParticipants {
		return nil, fmt.Errorf("too many participants: %d (max %d)", len(req.Participants), maxDiscussionParticipants)
	}
	agentModelOverrides, err := resolveAgentModelSelections(req.AgentModels, llmClient)
	if err != nil {
		return nil, err
	}
	if len(req.Participants) > 0 {
		participants := append([]discussion.Participant(nil), req.Participants...)
		defaults := discussion.ParticipantDefaults{}
		if llmClient != nil {
			defaults, err = discussionParticipantDefaults(req, llmClient)
			if err != nil {
				return nil, err
			}
		}
		for index := range participants {
			effectiveDefaults := defaults
			if override, ok := agentModelOverrides[strings.TrimSpace(participants[index].ID)]; ok {
				effectiveDefaults = override
			}
			if strings.TrimSpace(participants[index].Provider) == "" {
				participants[index].Provider = effectiveDefaults.Provider
			}
			if strings.TrimSpace(participants[index].Model) == "" {
				participants[index].Model = effectiveDefaults.Model
			}
		}
		return participants, nil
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
	if len(agentIDs) > maxDiscussionParticipants {
		return nil, fmt.Errorf("too many participants: %d (max %d)", len(agentIDs), maxDiscussionParticipants)
	}

	defaults, err := discussionParticipantDefaults(req, llmClient)
	if err != nil {
		return nil, err
	}
	return s.participantsFromAgentCatalog(agentIDs, defaults, agentModelOverrides)
}

func (s *Server) participantsFromAgentCatalog(agentIDs []string, defaults discussion.ParticipantDefaults, agentModelOverrides map[string]discussion.ParticipantDefaults) ([]discussion.Participant, error) {
	participants := make([]discussion.Participant, 0, len(agentIDs))
	for _, id := range agentIDs {
		item, ok, err := s.agentCatalogStore().Find(id)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("unknown agent: %s", id)
		}
		if !item.Enabled {
			return nil, fmt.Errorf("agent is disabled: %s", id)
		}
		effectiveDefaults := defaults
		if override, ok := agentModelOverrides[strings.TrimSpace(id)]; ok {
			effectiveDefaults = override
		}
		provider := agent.FirstNonEmpty(effectiveDefaults.Provider, item.DefaultProvider, defaults.Provider)
		model := agent.FirstNonEmpty(effectiveDefaults.Model, item.DefaultModel, defaults.Model)
		systemAgent := agentcatalog.ToSystemAgent(item)
		participants = append(participants, discussion.Participant{
			ID:               item.ID,
			Name:             item.Name,
			Role:             item.Role,
			Provider:         provider,
			Model:            model,
			System:           agent.SystemPrompt(systemAgent),
			AvatarSymbol:     item.AvatarSymbol,
			AvatarAccent:     item.AvatarAccent,
			AvatarBackground: item.AvatarBackground,
			AvatarImage:      item.AvatarImage,
		})
	}
	return participants, nil
}

func resolveAgentModelSelections(selections map[string]AgentModelSelection, llmClient discussion.LLMClient) (map[string]discussion.ParticipantDefaults, error) {
	if len(selections) == 0 {
		return nil, nil
	}
	overrides := make(map[string]discussion.ParticipantDefaults, len(selections))
	for id, selection := range selections {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		provider := strings.TrimSpace(selection.Provider)
		model := strings.TrimSpace(selection.Model)
		if provider == "" && model == "" {
			continue
		}
		defaults, err := discussionParticipantDefaults(StartDiscussionRequest{
			Provider: provider,
			Model:    model,
		}, llmClient)
		if err != nil {
			return nil, fmt.Errorf("agent %s model selection: %w", id, err)
		}
		overrides[id] = defaults
	}
	return overrides, nil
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
		sb.WriteString("请生成结构化方案。只返回 JSON，不要 Markdown。字段：background_goal:string,constraints:[]string,recommended_solution:string,alternatives:[]string,risks:[]string,acceptance_criteria:[]string,open_questions:[]string。")
	case "plan":
		sb.WriteString("请把方案拆成可执行计划。只返回 JSON，不要 Markdown。字段：milestones:[]string,tasks:[{title:string,goal:string,files:[]string,validation:string}],dependencies:[]string,test_strategy:[]string,rollback_points:[]string。")
	case "dispatch":
		sb.WriteString("请整理成可下发任务单草案，但不要执行。只返回 JSON，不要 Markdown。字段：task_title:string,objective:string,suggested_agent:string,input_context:string,verification_commands:[]string,risks:[]string。")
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

// discussionRunTimeout bounds a single background run so a hung provider cannot
// pin a session in StatusRunning forever.
const discussionRunTimeout = 10 * time.Minute

// registerRunContext creates a cancelable, time-bounded context for a run and
// records its cancel func so pause can stop it. The returned cleanup removes the
// registry entry and releases the context.
func (s *Server) registerRunContext(runID string) (context.Context, func()) {
	ctx, cancel := context.WithTimeout(context.Background(), discussionRunTimeout)
	s.runCancelMu.Lock()
	if s.runCancels == nil {
		s.runCancels = map[string]context.CancelFunc{}
	}
	s.runCancels[runID] = cancel
	s.runCancelMu.Unlock()
	cleanup := func() {
		s.runCancelMu.Lock()
		delete(s.runCancels, runID)
		s.runCancelMu.Unlock()
		cancel()
	}
	return ctx, cleanup
}

// cancelRun stops an in-flight run if one is registered for runID.
func (s *Server) cancelRun(runID string) {
	if strings.TrimSpace(runID) == "" {
		return
	}
	s.runCancelMu.Lock()
	cancel := s.runCancels[runID]
	delete(s.runCancels, runID)
	s.runCancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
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

func isSupportedDiscussionStageAction(action string) bool {
	switch action {
	case "run_round", "generate_solution", "decompose_plan", "draft_dispatch", "pause":
		return true
	default:
		return false
	}
}

func (s *Server) appendDiscussionRunEvent(sessionID, runID string, event discussion.DiscussionRunEvent) {
	event.ID = sessionID
	event.RunID = runID
	// High-frequency, ephemeral events (per-token deltas and "thinking"
	// heartbeats) are kept in memory for live stream consumers but not persisted
	// to disk, since persisting each would rewrite the entire store per token.
	// The durable message_start/message/final events still capture the result.
	switch event.Type {
	case "message_delta", "heartbeat":
		s.discussionStore().AppendRunEventTransient(sessionID, runID, event)
	default:
		s.discussionStore().AppendRunEvent(sessionID, runID, event)
	}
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

// sessionMaxRounds resolves the effective round cap for a session, falling back
// to the configured default and finally a hard floor.
func sessionMaxRounds(session discussion.DiscussionSession, configDefault int) int {
	if session.MaxRounds > 0 {
		return session.MaxRounds
	}
	if configDefault > 0 {
		return configDefault
	}
	return 3
}

type discussionInputClassification struct {
	Type            string
	Confidence      float64
	TargetAgentIDs  []string
	SuggestedAction string
	Reason          string
}

func classifyDiscussionMessage(mode, content string, session discussion.DiscussionSession) discussionInputClassification {
	normalizedMode := strings.TrimSpace(mode)
	if normalizedMode == "auto" {
		normalizedMode = ""
	}
	if normalizedMode != "" {
		result := classifyDiscussionMessage("", content, session)
		result.Type = normalizedMode
		result.Confidence = 1
		result.Reason = "user selected input mode"
		if normalizedMode == "mention" && len(result.TargetAgentIDs) == 0 {
			result.TargetAgentIDs = mentionedAgentIDs(content, session)
		}
		if normalizedMode == "all" {
			result.TargetAgentIDs = participantIDs(session.Participants)
		}
		result.SuggestedAction = suggestedActionForMessage(result.Type)
		return result
	}
	targets := mentionedAgentIDs(content, session)
	if len(targets) > 0 {
		return discussionInputClassification{
			Type:            "mention",
			Confidence:      0.92,
			TargetAgentIDs:  targets,
			SuggestedAction: "run_round",
			Reason:          "matched @ mention to participant",
		}
	}
	if looksLikeAll(content) {
		return discussionInputClassification{
			Type:            "all",
			Confidence:      0.84,
			TargetAgentIDs:  participantIDs(session.Participants),
			SuggestedAction: "run_round",
			Reason:          "matched all-participants cue",
		}
	}
	if action, reason := stageCommandAction(content); action != "" {
		return discussionInputClassification{
			Type:            "command",
			Confidence:      0.88,
			SuggestedAction: action,
			Reason:          reason,
		}
	}
	return discussionInputClassification{
		Type:            "opinion",
		Confidence:      0.66,
		SuggestedAction: "run_round",
		Reason:          "treated as user opinion for discussion context",
	}
}

func suggestedActionForMessage(classification string) string {
	switch classification {
	case "command":
		return "generate_solution"
	default:
		return "run_round"
	}
}

func mentionedAgentIDs(content string, session discussion.DiscussionSession) []string {
	var ids []string
	for _, participant := range session.Participants {
		if participant.ID != "" && strings.Contains(content, participant.ID) {
			ids = append(ids, participant.ID)
			continue
		}
		if participant.Name != "" && strings.Contains(content, "@"+participant.Name) {
			ids = append(ids, participant.ID)
		}
	}
	return ids
}

func participantIDs(participants []discussion.Participant) []string {
	ids := make([]string, 0, len(participants))
	for _, participant := range participants {
		if strings.TrimSpace(participant.ID) != "" {
			ids = append(ids, participant.ID)
		}
	}
	return ids
}

func looksLikeAll(content string) bool {
	return strings.Contains(content, "大家") || strings.Contains(content, "全员") || strings.Contains(strings.ToLower(content), "everyone")
}

func stageCommandAction(content string) (string, string) {
	if strings.Contains(content, "任务单") || strings.Contains(content, "下发") {
		return "draft_dispatch", "matched 任务单/下发 command cue"
	}
	if strings.Contains(content, "拆") || strings.Contains(content, "计划") {
		return "decompose_plan", "matched 拆分/计划 command cue"
	}
	if strings.Contains(content, "方案") || strings.Contains(content, "总结") {
		return "generate_solution", "matched 方案/总结 command cue"
	}
	if strings.Contains(content, "暂停") || strings.Contains(content, "停止") || strings.Contains(strings.ToLower(content), "stop") {
		return "pause", "matched pause command cue"
	}
	return "", ""
}

func legacyClassifyDiscussionMessage(mode, content string) string {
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
	if workingNote := sessionArtifactContent(session, discussion.ArtifactWorkingNote); workingNote != "" {
		fmt.Fprintf(&sb, "Working note for this discussion:\n%s\n\n", workingNote)
		recent := recentPromptMessages(session, participant.ID, 2)
		if len(recent) > 0 {
			sb.WriteString("Recent source messages only:\n")
			for _, message := range recent {
				fmt.Fprintf(&sb, "[%s][round %d] %s\n", message.SenderID, message.Round, trimForPrompt(message.Content, 700))
			}
			sb.WriteString("\n")
		}
		if round <= 1 {
			sb.WriteString("Give your proposal from your role, update the working note mentally, and avoid repeating settled points.")
		} else {
			sb.WriteString("Respond to the latest user input using the working note as the shared context. Avoid repeating settled points.")
		}
		return sb.String()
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

func sessionArtifactContent(session discussion.DiscussionSession, artifactType discussion.ArtifactType) string {
	for _, artifact := range session.Artifacts {
		if artifact.Type == artifactType && artifact.Status == discussion.ArtifactReady {
			return strings.TrimSpace(artifact.Content)
		}
	}
	return ""
}

func recentPromptMessages(session discussion.DiscussionSession, participantID string, limit int) []discussion.DiscussionMessage {
	if limit <= 0 {
		return nil
	}
	result := make([]discussion.DiscussionMessage, 0, limit)
	for index := len(session.Messages) - 1; index >= 0 && len(result) < limit; index-- {
		message := session.Messages[index]
		if message.SenderType == discussion.SenderAgent && message.SenderID == participantID {
			continue
		}
		result = append(result, message)
	}
	for left, right := 0, len(result)-1; left < right; left, right = left+1, right-1 {
		result[left], result[right] = result[right], result[left]
	}
	return result
}

func trimForPrompt(content string, limit int) string {
	content = strings.TrimSpace(content)
	if limit <= 0 || len([]rune(content)) <= limit {
		return content
	}
	runes := []rune(content)
	return string(runes[:limit]) + "..."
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

func structuredArtifactContent(artifactType, raw string) map[string]any {
	raw = strings.TrimSpace(raw)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil && parsed != nil {
		return normalizeArtifactSchema(artifactType, parsed, raw)
	}
	return normalizeArtifactSchema(artifactType, map[string]any{"raw_text": raw}, raw)
}

func normalizeArtifactSchema(artifactType string, parsed map[string]any, raw string) map[string]any {
	switch artifactType {
	case "solution":
		return map[string]any{
			"background_goal":      stringValue(parsed["background_goal"], raw),
			"constraints":          stringList(parsed["constraints"]),
			"recommended_solution": stringValue(parsed["recommended_solution"], raw),
			"alternatives":         stringList(parsed["alternatives"]),
			"risks":                stringList(parsed["risks"]),
			"acceptance_criteria":  stringList(parsed["acceptance_criteria"]),
			"open_questions":       stringList(parsed["open_questions"]),
		}
	case "plan":
		return map[string]any{
			"milestones":      stringList(parsed["milestones"]),
			"tasks":           taskList(parsed["tasks"]),
			"dependencies":    stringList(parsed["dependencies"]),
			"test_strategy":   stringList(parsed["test_strategy"]),
			"rollback_points": stringList(parsed["rollback_points"]),
		}
	case "dispatch":
		return map[string]any{
			"task_title":            stringValue(parsed["task_title"], "讨论任务"),
			"objective":             stringValue(parsed["objective"], raw),
			"suggested_agent":       stringValue(parsed["suggested_agent"], ""),
			"input_context":         stringValue(parsed["input_context"], raw),
			"verification_commands": stringList(parsed["verification_commands"]),
			"risks":                 stringList(parsed["risks"]),
		}
	default:
		return map[string]any{"raw_text": raw}
	}
}

func artifactDisplayContent(artifactType string, contentJSON map[string]any, raw string) string {
	switch artifactType {
	case "solution":
		return stringValue(contentJSON["recommended_solution"], raw)
	case "plan":
		if milestones := stringList(contentJSON["milestones"]); len(milestones) > 0 {
			return strings.Join(milestones, "\n")
		}
	case "dispatch":
		title := stringValue(contentJSON["task_title"], "")
		objective := stringValue(contentJSON["objective"], raw)
		if title != "" && objective != "" {
			return title + "\n" + objective
		}
	}
	return strings.TrimSpace(raw)
}

func upsertWorkingNoteArtifact(session *discussion.DiscussionSession) discussion.DiscussionArtifact {
	contentJSON := buildWorkingNoteContent(session)
	content := renderWorkingNoteContent(contentJSON)
	sourceIDs := make([]string, 0, len(session.Messages))
	for _, message := range session.Messages {
		sourceIDs = append(sourceIDs, message.ID)
	}
	return upsertSessionArtifact(session, discussion.ArtifactWorkingNote, discussion.StageDiscussion, content, contentJSON, sourceIDs)
}

func buildWorkingNoteContent(session *discussion.DiscussionSession) map[string]any {
	notes := map[string][]string{
		"key_points":     {},
		"constraints":    {},
		"risks":          {},
		"open_questions": {},
		"next_steps":     {},
	}
	for _, message := range session.Messages {
		if message.SenderType == discussion.SenderUser {
			addUniqueNote(notes, "key_points", "用户补充："+trimForPrompt(message.Content, 180))
			continue
		}
		for _, line := range normalizedNoteLines(message.Content) {
			category := workingNoteCategory(line)
			addUniqueNote(notes, category, trimForPrompt(line, 180))
		}
	}
	return map[string]any{
		"topic":          strings.TrimSpace(session.Topic),
		"key_points":     capStringList(notes["key_points"], 8),
		"constraints":    capStringList(notes["constraints"], 6),
		"risks":          capStringList(notes["risks"], 6),
		"open_questions": capStringList(notes["open_questions"], 6),
		"next_steps":     capStringList(notes["next_steps"], 5),
		"message_count":  len(session.Messages),
	}
}

func renderWorkingNoteContent(contentJSON map[string]any) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "主题：%s\n\n", stringValue(contentJSON["topic"], ""))
	writeWorkingNoteSection(&sb, "关键结论", stringList(contentJSON["key_points"]))
	writeWorkingNoteSection(&sb, "约束", stringList(contentJSON["constraints"]))
	writeWorkingNoteSection(&sb, "风险", stringList(contentJSON["risks"]))
	writeWorkingNoteSection(&sb, "待确认", stringList(contentJSON["open_questions"]))
	writeWorkingNoteSection(&sb, "下一步", stringList(contentJSON["next_steps"]))
	return strings.TrimSpace(sb.String())
}

func writeWorkingNoteSection(sb *strings.Builder, title string, values []string) {
	if len(values) == 0 {
		return
	}
	fmt.Fprintf(sb, "## %s\n", title)
	for _, value := range values {
		fmt.Fprintf(sb, "- %s\n", value)
	}
	sb.WriteString("\n")
}

func normalizedNoteLines(content string) []string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	result := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		line = strings.TrimLeft(line, "-*•0123456789.、)） \t")
		if line == "" || line == "---" || strings.HasPrefix(line, "```") {
			continue
		}
		if len([]rune(line)) > 220 {
			sentences := strings.FieldsFunc(line, func(r rune) bool {
				return r == '。' || r == '；' || r == ';'
			})
			for _, sentence := range sentences {
				sentence = strings.TrimSpace(sentence)
				if sentence != "" {
					result = append(result, sentence)
				}
			}
			continue
		}
		result = append(result, line)
	}
	return result
}

func workingNoteCategory(line string) string {
	lower := strings.ToLower(line)
	switch {
	case strings.Contains(line, "待确认") || strings.Contains(line, "需要确认") || strings.Contains(line, "问题") || strings.Contains(line, "？") || strings.Contains(line, "?"):
		return "open_questions"
	case strings.Contains(line, "风险") || strings.Contains(line, "回滚") || strings.Contains(line, "不建议") || strings.Contains(line, "瓶颈") || strings.Contains(line, "失败"):
		return "risks"
	case strings.Contains(line, "约束") || strings.Contains(line, "必须") || strings.Contains(line, "限制") || strings.Contains(lower, "must"):
		return "constraints"
	case strings.Contains(line, "下一步") || strings.Contains(line, "建议") || strings.Contains(line, "执行") || strings.Contains(line, "验证"):
		return "next_steps"
	default:
		return "key_points"
	}
}

func addUniqueNote(notes map[string][]string, category, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	for _, existing := range notes[category] {
		if existing == value {
			return
		}
	}
	notes[category] = append(notes[category], value)
}

func capStringList(values []string, limit int) []string {
	if limit <= 0 || len(values) <= limit {
		return append([]string(nil), values...)
	}
	return append([]string(nil), values[len(values)-limit:]...)
}

func stringValue(value any, fallback string) string {
	if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
		return strings.TrimSpace(text)
	}
	return strings.TrimSpace(fallback)
}

func stringList(value any) []string {
	if typed, ok := value.([]string); ok {
		return append([]string(nil), typed...)
	}
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(list))
	for _, item := range list {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			result = append(result, strings.TrimSpace(text))
		}
	}
	return result
}

func taskList(value any) []map[string]any {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	tasks := make([]map[string]any, 0, len(list))
	for _, item := range list {
		task, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tasks = append(tasks, map[string]any{
			"title":      stringValue(task["title"], ""),
			"goal":       stringValue(task["goal"], ""),
			"files":      stringList(task["files"]),
			"validation": stringValue(task["validation"], ""),
		})
	}
	return tasks
}

func upsertSessionArtifact(session *discussion.DiscussionSession, artifactType discussion.ArtifactType, stage discussion.DiscussionStage, content string, contentJSON map[string]any, sourceIDs []string) discussion.DiscussionArtifact {
	now := time.Now().UTC()
	artifactID := session.ID + ":" + string(artifactType)
	for i := range session.Artifacts {
		if session.Artifacts[i].Type == artifactType {
			session.Artifacts[i].Stage = stage
			session.Artifacts[i].Status = discussion.ArtifactReady
			session.Artifacts[i].Version++
			session.Artifacts[i].Content = content
			session.Artifacts[i].ContentJSON = contentJSON
			session.Artifacts[i].SourceMessageIDs = append([]string{}, sourceIDs...)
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
		ContentJSON:      contentJSON,
		SourceMessageIDs: append([]string{}, sourceIDs...),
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

func statusForCreateDiscussionSessionError(err error) int {
	if err == nil {
		return http.StatusCreated
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusRequestTimeout
	}
	message := err.Error()
	if strings.Contains(message, "no LLM providers configured") || strings.Contains(message, "no available LLM provider/model configured") {
		return http.StatusServiceUnavailable
	}
	if strings.Contains(message, "failed to start discussion") {
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}
