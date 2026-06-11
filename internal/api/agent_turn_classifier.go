package api

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	agrouter "github.com/ruzenie/lazy-tool/internal/agentruntime/router"
)

// agentTurnClassifier is the concrete router.Classifier for the unified agent
// runtime. It reuses the Server's existing agent LLM, routing prompt, and JSON
// decision schema, then maps the decision onto a contract.AgentRoute. The shared
// router is responsible for normalizing/sanitizing the returned route (name
// defaulting, scope, confidence gating), so this only needs to produce kind +
// query + scope + network + confidence.
type agentTurnClassifier struct {
	s *Server
}

func newAgentTurnClassifier(s *Server) agentTurnClassifier {
	return agentTurnClassifier{s: s}
}

func (c agentTurnClassifier) Classify(ctx context.Context, req contract.AgentTurnRequest, hint agrouter.HeuristicHint) (contract.AgentRoute, bool) {
	if c.s == nil {
		return contract.AgentRoute{}, false
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return contract.AgentRoute{}, false
	}

	c.s.cfgMu.RLock()
	llmClient := c.s.llmClient
	var providerName, model string
	if c.s.cfg != nil {
		providerName, _, model = configuredAgentProvider(c.s.cfg.Agent, c.s.cfg.Providers)
	}
	c.s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return contract.AgentRoute{}, false
	}

	text, err := llmClient.Chat(ctx, providerName, model, buildAgentRouteSystemPrompt(), buildRoutePrompt(message, req.History, hintToPromptText(hint)), 220)
	if err != nil {
		return contract.AgentRoute{}, false
	}
	var decision intentRouteDecision
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &decision); err != nil {
		return contract.AgentRoute{}, false
	}
	kind := contractKindForRoutedIntent(decision.Intent)
	if kind == "" {
		return contract.AgentRoute{}, false
	}
	query := strings.TrimSpace(decision.Query)
	if query == "" {
		query = message
	}
	confidence := decision.Confidence
	if confidence <= 0 {
		// A model that names an intent but omits confidence should be trusted
		// rather than silently downgraded to qa by the router's low-confidence gate.
		confidence = 0.8
	}
	route := contract.AgentRoute{
		Kind:         kind,
		Query:        query,
		Scope:        normalizeContractScope(decision.Scope),
		AllowNetwork: decision.AllowNetwork,
		Confidence:   confidence,
		Reason:       strings.TrimSpace(decision.Reason),
	}
	return route, true
}

// hintToPromptText renders the structural routing hint into the short hint
// string the existing routing prompt expects.
func hintToPromptText(hint agrouter.HeuristicHint) string {
	if hint.Kind == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString(string(hint.Kind))
	if hint.Name != "" {
		b.WriteString("/")
		b.WriteString(hint.Name)
	}
	if hint.Reason != "" {
		b.WriteString("（")
		b.WriteString(hint.Reason)
		b.WriteString("）")
	}
	return b.String()
}

// contractKindForRoutedIntent maps a routed intent string (validated against
// the registered pipelines) to a runtime contract intent kind.
func contractKindForRoutedIntent(value string) contract.IntentKind {
	intent := normalizeRoutedIntent(value)
	switch intent {
	case AgentIntentQA:
		return contract.IntentKindQA
	case AgentIntentSearch:
		return contract.IntentKindSearch
	case AgentIntentResearch:
		return contract.IntentKindResearch
	case AgentIntentAction:
		return contract.IntentKindAction
	case AgentIntentDiscussion:
		return contract.IntentKindDiscussion
	case AgentIntentWorkflow:
		return contract.IntentKindWorkflow
	case AgentIntentMedia:
		return contract.IntentKindMedia
	default:
		return ""
	}
}

func normalizeContractScope(scope string) string {
	switch strings.ToLower(strings.TrimSpace(scope)) {
	case contract.ScopeLocal:
		return contract.ScopeLocal
	case contract.ScopeNetwork:
		return contract.ScopeNetwork
	default:
		return ""
	}
}
