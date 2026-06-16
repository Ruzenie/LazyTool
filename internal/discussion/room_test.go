package discussion

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

type mockLLM struct {
	mu        sync.Mutex
	responses []string
	callCount int
	fallback  string
}

func (m *mockLLM) Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.callCount >= len(m.responses) {
		if m.fallback != "" {
			return m.fallback, nil
		}
		return "I agree with the proposed approach.", nil
	}
	resp := m.responses[m.callCount]
	m.callCount++
	return resp, nil
}

func (m *mockLLM) ListProviders() []ProviderInfo                            { return nil }
func (m *mockLLM) ListModels(_ context.Context, _ string) ([]string, error) { return nil, nil }
func (m *mockLLM) ChatWithImages(_ context.Context, _, _, _, _ string, _ int, _ []ImageContent) (string, error) {
	return m.Chat(context.Background(), "", "", "", "", 0)
}
func (m *mockLLM) IsMultimodal(provider string) bool { return false }

func TestRoom_RunsToConsensus(t *testing.T) {
	llm := &mockLLM{
		responses: []string{
			"Use repository pattern",
			"Use repository pattern with caching",
			"0.85",
		},
		fallback: "0.85",
	}

	room := NewRoom(RoomConfig{
		MaxRounds:        5,
		MaxTokensPerTurn: 500,
		ConsensusThresh:  0.8,
	}, llm)

	room.AddParticipant(Participant{Name: "Claude", Role: "architect", Provider: "claude", Model: "sonnet"})
	room.AddParticipant(Participant{Name: "GPT", Role: "security", Provider: "openai", Model: "gpt-4o"})

	result, err := room.Run(context.Background(), "How should we structure the data layer?")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("Result: consensus=%v score=%.2f rounds=%d\n",
		result.ConsensusReached, result.ConsensusScore, result.RoundsUsed)
	if result.RoundsUsed > 5 {
		t.Fatalf("exceeded max rounds: %d", result.RoundsUsed)
	}
}

func TestRoom_RespectsMaxRounds(t *testing.T) {
	llm := &mockLLM{
		responses: []string{},
		fallback:  "I agree with the proposed approach.",
	}

	room := NewRoom(RoomConfig{
		MaxRounds:        3,
		MaxTokensPerTurn: 500,
		ConsensusThresh:  0.99,
	}, llm)

	room.AddParticipant(Participant{Name: "A-fan", Role: "dev", Provider: "claude", Model: "sonnet"})
	room.AddParticipant(Participant{Name: "B-fan", Role: "dev", Provider: "openai", Model: "gpt-4o"})

	result, err := room.Run(context.Background(), "A or B?")
	if err != nil {
		t.Fatal(err)
	}
	if result.RoundsUsed > 3 {
		t.Fatalf("should stop at 3 rounds, used %d", result.RoundsUsed)
	}
}
