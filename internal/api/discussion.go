package api

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type StartDiscussionRequest struct {
	Topic        string                   `json:"topic"`
	Participants []discussion.Participant `json:"participants"`
	MaxRounds    int                      `json:"max_rounds"`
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

	for _, p := range req.Participants {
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

	for _, p := range req.Participants {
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
