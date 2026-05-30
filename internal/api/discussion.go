package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type StartDiscussionRequest struct {
	Topic        string                   `json:"topic"`
	Participants []discussion.Participant `json:"participants"`
	MaxRounds    int                      `json:"max_rounds"`
	PresetID     string                   `json:"preset_id"`
	AgentIDs     []string                 `json:"agent_ids"`
	Provider     string                   `json:"provider"`
	Model        string                   `json:"model"`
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

func (s *Server) StartDiscussion(w http.ResponseWriter, r *http.Request) {
	var req StartDiscussionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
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
