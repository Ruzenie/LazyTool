package discussion

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

type RoomConfig struct {
	MaxRounds        int
	MaxTokensPerTurn int
	ConsensusThresh  float64
}

type RoomResult struct {
	ConsensusReached bool
	ConsensusScore   float64
	RoundsUsed       int
	FinalPlan        string
	History          []RoundMessage
	Divergences      []string
}

type Room struct {
	config       RoomConfig
	llm          LLMClient
	participants []Participant
	history      []RoundMessage
}

func NewRoom(config RoomConfig, llm LLMClient) *Room {
	return &Room{config: config, llm: llm}
}

func (r *Room) AddParticipant(p Participant) {
	r.participants = append(r.participants, p)
}

func (r *Room) Run(ctx context.Context, topic string) (RoomResult, error) {
	r.history = nil

	for round := 1; round <= r.config.MaxRounds; round++ {
		messages := r.runRound(ctx, round, topic)
		r.history = append(r.history, messages...)

		lastPositions := r.getLastPositions(round)
		consensus := r.checkConsensus(ctx, lastPositions)

		if consensus.Reached {
			return RoomResult{
				ConsensusReached: true,
				ConsensusScore:   consensus.Score,
				RoundsUsed:       round,
				FinalPlan:        r.summarize(lastPositions),
				History:          r.history,
			}, nil
		}
	}

	lastPositions := r.getLastPositions(r.config.MaxRounds)
	consensus := r.checkConsensus(ctx, lastPositions)

	return RoomResult{
		ConsensusReached: false,
		ConsensusScore:   consensus.Score,
		RoundsUsed:       r.config.MaxRounds,
		FinalPlan:        r.summarize(lastPositions),
		History:          r.history,
		Divergences:      consensus.Divergence,
	}, nil
}

func (r *Room) checkConsensus(ctx context.Context, positions []RoundMessage) ConsensusResult {
	provider, model := r.consensusJudge()
	return CheckConsensus(ctx, r.llm, positions, r.config.ConsensusThresh, provider, model)
}

func (r *Room) consensusJudge() (string, string) {
	for _, participant := range r.participants {
		if strings.TrimSpace(participant.Provider) != "" {
			return participant.Provider, participant.Model
		}
	}
	return "", ""
}

func (r *Room) runRound(ctx context.Context, round int, topic string) []RoundMessage {
	var mu sync.Mutex
	var messages []RoundMessage
	var wg sync.WaitGroup

	for _, p := range r.participants {
		wg.Add(1)
		go func(p Participant) {
			defer wg.Done()
			prompt := r.buildPrompt(p, round, topic)
			system := fmt.Sprintf("You are %s (role: %s). %s Keep responses concise.", p.Name, p.Role, p.System)
			resp, err := r.llm.Chat(ctx, p.Provider, p.Model, system, prompt, r.config.MaxTokensPerTurn)
			if err != nil {
				resp = fmt.Sprintf("[error: %v]", err)
			}
			mu.Lock()
			messages = append(messages, RoundMessage{Participant: p.Name, Content: resp, Round: round})
			mu.Unlock()
		}(p)
	}
	wg.Wait()
	return messages
}

func (r *Room) buildPrompt(p Participant, round int, topic string) string {
	if round == 1 {
		return fmt.Sprintf("Topic: %s\n\nGive your initial proposal.", topic)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Topic: %s\n\nPrevious round responses:\n\n", topic)
	for _, msg := range r.history {
		if msg.Round == round-1 && msg.Participant != p.Name {
			fmt.Fprintf(&sb, "[%s]: %s\n\n", msg.Participant, msg.Content)
		}
	}
	sb.WriteString("Respond with your updated position, incorporating feedback.")
	return sb.String()
}

func (r *Room) getLastPositions(round int) []RoundMessage {
	var positions []RoundMessage
	for _, msg := range r.history {
		if msg.Round == round {
			positions = append(positions, msg)
		}
	}
	return positions
}

func (r *Room) summarize(positions []RoundMessage) string {
	var sb strings.Builder
	for _, p := range positions {
		fmt.Fprintf(&sb, "[%s]: %s\n", p.Participant, p.Content)
	}
	return sb.String()
}
