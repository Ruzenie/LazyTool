package discussion

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type ConsensusResult struct {
	Score      float64
	Reached    bool
	Divergence []string
}

func CheckConsensus(ctx context.Context, llm LLMClient, positions []RoundMessage, threshold float64, judgeProvider string, judgeModel string) ConsensusResult {
	if len(positions) < 2 {
		return ConsensusResult{Score: 1.0, Reached: true}
	}

	prompt := buildConsensusPrompt(positions)
	resp, err := llm.Chat(ctx, judgeProvider, judgeModel, consensusSystemPrompt, prompt, 200)
	if err != nil {
		return ConsensusResult{Score: 0, Reached: false}
	}

	score := parseScore(resp)
	return ConsensusResult{
		Score:   score,
		Reached: score >= threshold,
	}
}

const consensusSystemPrompt = `You are a consensus judge. Given multiple participants' positions, rate their agreement from 0.0 (complete disagreement) to 1.0 (full consensus). Respond with ONLY a number like 0.85. Nothing else.`

func buildConsensusPrompt(positions []RoundMessage) string {
	var sb strings.Builder
	sb.WriteString("Rate the consensus between these positions:\n\n")
	for _, p := range positions {
		fmt.Fprintf(&sb, "[%s]: %s\n\n", p.Participant, p.Content)
	}
	return sb.String()
}

func parseScore(resp string) float64 {
	resp = strings.TrimSpace(resp)
	score, err := strconv.ParseFloat(resp, 64)
	if err != nil {
		return 0.5
	}
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}
