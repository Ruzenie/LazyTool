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
