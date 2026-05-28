package discussion

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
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

type RoomStreamCallbacks struct {
	OnMessage   func(RoundMessage)
	OnHeartbeat func()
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

func (r *Room) RunStream(ctx context.Context, topic string, callbacks RoomStreamCallbacks) (RoomResult, error) {
	r.history = nil

	for round := 1; round <= r.config.MaxRounds; round++ {
		messages := r.runRoundWithHeartbeat(ctx, round, topic, callbacks.OnHeartbeat)
		r.history = append(r.history, messages...)
		for _, message := range messages {
			if callbacks.OnMessage != nil {
				callbacks.OnMessage(message)
			}
		}

		lastPositions := r.getLastPositions(round)
		consensus := r.checkConsensusWithHeartbeat(ctx, lastPositions, callbacks.OnHeartbeat)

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
	consensus := r.checkConsensusWithHeartbeat(ctx, lastPositions, callbacks.OnHeartbeat)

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

func (r *Room) checkConsensusWithHeartbeat(ctx context.Context, positions []RoundMessage, onHeartbeat func()) ConsensusResult {
	done := make(chan ConsensusResult, 1)
	go func() {
		done <- r.checkConsensus(ctx, positions)
	}()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case result := <-done:
			return result
		case <-ticker.C:
			if onHeartbeat != nil {
				onHeartbeat()
			}
		case <-ctx.Done():
			return ConsensusResult{Score: 0, Reached: false}
		}
	}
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
	participants := append([]Participant(nil), r.participants...)
	messages := make([]RoundMessage, len(participants))
	var wg sync.WaitGroup

	for index, p := range participants {
		wg.Add(1)
		go func(index int, p Participant) {
			defer wg.Done()
			prompt := r.buildPrompt(p, round, topic)
			system := fmt.Sprintf("You are %s (role: %s). %s Keep responses concise.", p.Name, p.Role, p.System)
			resp, err := r.llm.Chat(ctx, p.Provider, p.Model, system, prompt, r.config.MaxTokensPerTurn)
			if err != nil {
				resp = fmt.Sprintf("[error: %v]", err)
			}
			messages[index] = RoundMessage{Participant: p.Name, Content: resp, Round: round}
		}(index, p)
	}
	wg.Wait()
	return messages
}

func (r *Room) runRoundWithHeartbeat(ctx context.Context, round int, topic string, onHeartbeat func()) []RoundMessage {
	done := make(chan []RoundMessage, 1)
	go func() {
		done <- r.runRound(ctx, round, topic)
	}()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case messages := <-done:
			return messages
		case <-ticker.C:
			if onHeartbeat != nil {
				onHeartbeat()
			}
		case <-ctx.Done():
			return nil
		}
	}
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
