package api

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
)

func TestShouldEscalateToResearchForExplicitSupplementControl(t *testing.T) {
	ok, reason := shouldEscalateToResearch(
		contract.AgentRoute{Kind: contract.IntentKindSearch, Scope: contract.ScopeLocal, Tags: []string{contract.TagLocal}},
		nil,
		&config.Config{},
		contract.AgentTurnRequest{ControlAction: contract.ControlSupplementWithResearch},
	)

	if !ok || reason.Mode != contract.ResearchEscalationUserOverride || !reason.AllowNetwork {
		t.Fatalf("escalation = %v %#v", ok, reason)
	}
}

func TestShouldEscalateToResearchForLatestWeakQAWhenEnabled(t *testing.T) {
	ok, reason := shouldEscalateToResearch(
		contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "今天最新 AI 搜索产品动态"},
		nil,
		&config.Config{},
		contract.AgentTurnRequest{Message: "今天最新 AI 搜索产品动态"},
	)

	if !ok || reason.Mode != contract.ResearchEscalationSmart || !reason.AllowNetwork {
		t.Fatalf("escalation = %v %#v", ok, reason)
	}
}

func TestShouldEscalateToResearchBlocksLocalDataQueries(t *testing.T) {
	ok, reason := shouldEscalateToResearch(
		contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "我电脑里最新预算文件在哪"},
		nil,
		&config.Config{},
		contract.AgentTurnRequest{Message: "我电脑里最新预算文件在哪"},
	)

	if ok {
		t.Fatalf("local-data query should not escalate: %#v", reason)
	}
}

func TestShouldEscalateToResearchDisabledByConfig(t *testing.T) {
	cfg := &config.Config{}
	cfg.Agent.SetSmartResearchEscalation(false)
	ok, reason := shouldEscalateToResearch(
		contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "latest agent framework news"},
		nil,
		cfg,
		contract.AgentTurnRequest{Message: "latest agent framework news"},
	)

	if ok {
		t.Fatalf("disabled config should not escalate: %#v", reason)
	}
}

func TestShouldEscalateToResearchBlocksLocalSearchRoutes(t *testing.T) {
	ok, reason := shouldEscalateToResearch(
		contract.AgentRoute{Kind: contract.IntentKindSearch, Name: contract.IntentNameLocalMachineSearch, Query: "最新预算文件", Scope: contract.ScopeLocal, Tags: []string{contract.TagLocal, contract.TagFile}},
		nil,
		&config.Config{},
		contract.AgentTurnRequest{Message: "最新预算文件"},
	)

	if ok {
		t.Fatalf("local search route should not auto-escalate: %#v", reason)
	}
}

func TestAgentTurnQASmartEscalationStartsResearchRun(t *testing.T) {
	runnerCalls := make(chan researchrun.CreateRequest, 1)
	server := &Server{
		cfg:          &config.Config{},
		researchRuns: NewResearchRunStore(),
		researchRunner: func(ctx context.Context, runID string, req researchrun.CreateRequest) {
			runnerCalls <- req
		},
	}
	handler := agentTurnLegacyHandler{s: server}

	result, err := handler.Handle(context.Background(), pipeline.Turn{
		Request: contract.AgentTurnRequest{TurnID: "turn-qa", SessionID: "s1", Message: "今天最新 AI 搜索产品动态"},
		Route:   contract.AgentRoute{Kind: contract.IntentKindQA, Name: contract.IntentNameGeneralQA, Query: "今天最新 AI 搜索产品动态"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	req := receiveAgentTurnResearchRunnerRequest(t, runnerCalls)
	if req.Query != "今天最新 AI 搜索产品动态" {
		t.Fatalf("runner request = %#v", req)
	}
	if result.Message != "正在进行联网研究。" || len(result.Artifacts) != 1 {
		t.Fatalf("result = %#v", result)
	}
	if !agentTurnResearchTraceAllowsNetwork(result.Trace) {
		t.Fatalf("trace missing escalation data: %#v", result.Trace)
	}
}
