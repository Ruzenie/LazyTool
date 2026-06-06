package router

import (
	"context"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

func TestForcedSkillRouteCarriesSkillID(t *testing.T) {
	r := New(nil)
	req := contract.AgentTurnRequest{
		Message:   "帮我跑一下汇总技能",
		ForceKind: contract.IntentKindSkill,
		Context:   &contract.AgentTurnContext{Params: map[string]any{"skill_id": "summarize_local_docs"}},
	}
	route := r.Route(context.Background(), req)
	if route.Kind != contract.IntentKindSkill {
		t.Fatalf("kind = %s, want skill", route.Kind)
	}
	if route.Name != contract.IntentNameRunSkill {
		t.Fatalf("name = %s, want run_skill", route.Name)
	}
	id, _ := route.Params["skill_id"].(string)
	if id != "summarize_local_docs" {
		t.Fatalf("skill_id = %q, want summarize_local_docs", id)
	}
}

func TestForcedSkillRouteHonoursNetworkDeclaration(t *testing.T) {
	r := New(nil)
	req := contract.AgentTurnRequest{
		Message:      "联网技能",
		ForceKind:    contract.IntentKindSkill,
		ForceScope:   contract.ScopeNetwork,
		AllowNetwork: true,
		Context:      &contract.AgentTurnContext{Params: map[string]any{"skill_id": "web_thing"}},
	}
	route := r.Route(context.Background(), req)
	// Skills keep their declared network scope rather than being clamped like
	// the default sanitize path, which would strip a network scope.
	if route.Scope != contract.ScopeNetwork {
		t.Fatalf("scope = %q, want network preserved for skill", route.Scope)
	}
	if !route.AllowNetwork {
		t.Fatal("allow_network should be preserved for a network skill")
	}
}

func TestForcedSkillRouteWithoutSkillID(t *testing.T) {
	r := New(nil)
	req := contract.AgentTurnRequest{
		Message:   "无 id 的技能调用",
		ForceKind: contract.IntentKindSkill,
	}
	route := r.Route(context.Background(), req)
	if route.Kind != contract.IntentKindSkill || route.Name != contract.IntentNameRunSkill {
		t.Fatalf("unexpected route: %#v", route)
	}
	if _, ok := route.Params["skill_id"]; ok {
		t.Fatal("expected no skill_id param when none supplied")
	}
}
