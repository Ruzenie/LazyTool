package contract

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAgentTurnEventDefaultsProtocolVersion(t *testing.T) {
	event := NewEvent("turn-1", 2, EventRouteDecided, map[string]any{"kind": "qa"}, time.Unix(10, 0).UTC())
	if event.ProtocolVersion != ProtocolVersionV2 {
		t.Fatalf("protocol version = %q", event.ProtocolVersion)
	}
	if event.TurnID != "turn-1" || event.Sequence != 2 || event.Type != EventRouteDecided {
		t.Fatalf("bad event: %#v", event)
	}
	if event.EventID != "turn-1-000002" {
		t.Fatalf("event id = %q", event.EventID)
	}
}

func TestKnownIntentNames(t *testing.T) {
	if !KnownIntentName(IntentNameGeneralQA) {
		t.Fatalf("%q should be known", IntentNameGeneralQA)
	}
	if KnownIntentName("unknown_long_name") {
		t.Fatal("unknown name should not be known")
	}
}

func TestActionParamsRoundTrip(t *testing.T) {
	params := ActionParams{
		Capability: "macos.open_app",
		Target:     "飞书",
		DeviceID:   "local-mac",
	}
	raw := params.ToMap()
	decoded, err := DecodeActionParams(raw)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Target != "飞书" || decoded.Capability != "macos.open_app" || decoded.DeviceID != "local-mac" {
		t.Fatalf("decoded params = %#v", decoded)
	}
}

func TestActionPreviewParamsToMapAndValidate(t *testing.T) {
	params := ActionPreviewParams{
		PreviewID:            "preview-1",
		Capability:           "macos.open_app",
		Target:               "飞书",
		Risk:                 "low",
		RequiresConfirmation: true,
	}
	if err := params.Validate(); err != nil {
		t.Fatal(err)
	}
	raw := params.ToMap()
	if raw["preview_id"] != "preview-1" ||
		raw["capability"] != "macos.open_app" ||
		raw["target"] != "飞书" ||
		raw["risk"] != "low" ||
		raw["requires_confirmation"] != true {
		t.Fatalf("raw = %#v", raw)
	}
}

func TestActionPreviewParamsRejectsMissingPreviewID(t *testing.T) {
	params := ActionPreviewParams{
		Capability:           "macos.open_app",
		Target:               "飞书",
		Risk:                 "low",
		RequiresConfirmation: true,
	}
	err := params.Validate()
	if err == nil {
		t.Fatal("expected missing preview id error")
	}
	if err.Error() != "preview_id is required" {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestActionExecuteParamsRequiresPreviewIDAndConfirmation(t *testing.T) {
	params := ActionExecuteParams{PreviewID: "preview-1", Confirmed: true}
	if err := params.Validate(); err != nil {
		t.Fatal(err)
	}
	raw := params.ToMap()
	if raw["preview_id"] != "preview-1" || raw["confirmed"] != true {
		t.Fatalf("raw = %#v", raw)
	}

	if err := (ActionExecuteParams{Confirmed: true}).Validate(); err == nil || err.Error() != "preview_id is required" {
		t.Fatalf("missing preview id error = %v", err)
	}
	if err := (ActionExecuteParams{PreviewID: "preview-1"}).Validate(); err == nil || err.Error() != "confirmed must be true" {
		t.Fatalf("missing confirmation error = %v", err)
	}
}

func TestActionRiskParamsToMap(t *testing.T) {
	raw := ActionRiskParams{Risk: "medium", Reason: "requires app focus", RequiresConfirmation: true}.ToMap()
	if raw["risk"] != "medium" || raw["reason"] != "requires app focus" || raw["requires_confirmation"] != true {
		t.Fatalf("raw = %#v", raw)
	}
}

func TestDiscussionProposalParamsToMapAndValidate(t *testing.T) {
	params := DiscussionProposalParams{
		ProposalID: "proposal-1",
		Topic:      "Agent 落地方案",
		Status:     DiscussionProposalCreated,
	}
	if err := params.Validate(); err != nil {
		t.Fatal(err)
	}
	raw := params.ToMap()
	if raw["proposal_id"] != "proposal-1" || raw["topic"] != "Agent 落地方案" || raw["status"] != string(DiscussionProposalCreated) {
		t.Fatalf("raw = %#v", raw)
	}
}

func TestDiscussionStartParamsToMapAndValidate(t *testing.T) {
	params := DiscussionStartParams{
		ProposalID: "proposal-1",
		Topic:      "Agent 落地方案",
		PresetID:   "architecture",
		AgentIDs:   []string{"local-env", "security"},
		MaxRounds:  3,
	}
	if err := params.Validate(); err != nil {
		t.Fatal(err)
	}
	raw := params.ToMap()
	if raw["proposal_id"] != "proposal-1" ||
		raw["topic"] != "Agent 落地方案" ||
		raw["preset_id"] != "architecture" ||
		raw["max_rounds"] != 3 {
		t.Fatalf("raw = %#v", raw)
	}
	agentIDs, ok := raw["agent_ids"].([]string)
	if !ok || len(agentIDs) != 2 || agentIDs[0] != "local-env" || agentIDs[1] != "security" {
		t.Fatalf("agent ids = %#v", raw["agent_ids"])
	}
}

func TestDiscussionStartParamsRejectsBlankTopic(t *testing.T) {
	params := DiscussionStartParams{ProposalID: "proposal-1", Topic: "   "}
	err := params.Validate()
	if err == nil {
		t.Fatal("expected blank topic error")
	}
	if err.Error() != "topic is required" {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestDecodeActionParamsNilInput(t *testing.T) {
	decoded, err := DecodeActionParams(nil)
	if err != nil {
		t.Fatal(err)
	}
	if decoded != (ActionParams{}) {
		t.Fatalf("decoded params = %#v", decoded)
	}
}

func TestDecodeActionParamsRejectsNonStringKnownValue(t *testing.T) {
	_, err := DecodeActionParams(map[string]any{"target": 123})
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "param target must be string" {
		t.Fatalf("error = %q", err.Error())
	}
}

func TestAgentTurnRequestJSONOmitsNilContext(t *testing.T) {
	data, err := json.Marshal(AgentTurnRequest{Message: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["context"]; ok {
		t.Fatalf("context should be omitted: %s", data)
	}
}

func TestAgentTurnRequestJSONIncludesExplicitEmptyContext(t *testing.T) {
	data, err := json.Marshal(AgentTurnRequest{Message: "hello", Context: &AgentTurnContext{}})
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	context, ok := raw["context"]
	if !ok {
		t.Fatalf("context should be present: %s", data)
	}
	if string(context) != "{}" {
		t.Fatalf("context = %s", context)
	}
}

func TestAgentTurnRequestJSONUsesProtocolVersion(t *testing.T) {
	data := []byte(`{"protocol_version":"v2","message":"agent 如何落地","force_kind":"qa"}`)
	var req AgentTurnRequest
	if err := json.Unmarshal(data, &req); err != nil {
		t.Fatal(err)
	}
	if req.ProtocolVersion != ProtocolVersionV2 || req.ForceKind != IntentKindQA {
		t.Fatalf("request = %#v", req)
	}
}

func TestResearchRunParamsToMap(t *testing.T) {
	params := ResearchRunParams{
		ResearchRunID: "research-run-1",
		StreamURL:     "/api/research/runs/research-run-1/events",
		Status:        "running",
	}

	raw := params.ToMap()
	if raw["research_run_id"] != "research-run-1" || raw["stream_url"] != "/api/research/runs/research-run-1/events" || raw["status"] != "running" {
		t.Fatalf("raw = %#v", raw)
	}

	requiredOnly := ResearchRunParams{ResearchRunID: "research-run-2"}.ToMap()
	if _, ok := requiredOnly["stream_url"]; ok {
		t.Fatalf("stream_url should be omitted: %#v", requiredOnly)
	}
	if _, ok := requiredOnly["status"]; ok {
		t.Fatalf("status should be omitted: %#v", requiredOnly)
	}
}

func TestResearchEscalationReasonToMap(t *testing.T) {
	explicit := UserResearchEscalation("user requested current sources", true).ToMap()
	if explicit["reason"] != "user requested current sources" || explicit["mode"] != string(ResearchEscalationUserOverride) || explicit["allow_network"] != true {
		t.Fatalf("explicit = %#v", explicit)
	}

	smart := SmartResearchEscalation("local evidence was stale", false).ToMap()
	if smart["reason"] != "local evidence was stale" || smart["mode"] != string(ResearchEscalationSmart) {
		t.Fatalf("smart = %#v", smart)
	}
	allowNetwork, ok := smart["allow_network"].(bool)
	if !ok || allowNetwork {
		t.Fatalf("allow_network should be present and false: %#v", smart)
	}
}

func TestResearchSourceHintsToMapSanitizesLocalReferences(t *testing.T) {
	hints := ResearchSourceHints{
		SourceHint:    ResearchSourceHintPaper,
		FreshnessHint: "last_30_days",
		SourceTitle:   "file:///Users/ruzenie/private/research-notes.md",
		SourceURI:     "file:///Users/ruzenie/private/research-notes.md",
		Domains:       []string{"arxiv.org", "/Users/ruzenie/private", "file:///tmp/local"},
		Tags:          []string{"paper", "~/.ssh/config"},
	}

	raw := hints.ToMap()
	if raw["source_hint"] != string(ResearchSourceHintPaper) || raw["freshness_hint"] != "last_30_days" {
		t.Fatalf("raw = %#v", raw)
	}
	if raw["source_title"] != "research-notes.md" {
		t.Fatalf("source_title should be sanitized to basename: %#v", raw)
	}
	if _, ok := raw["source_uri"]; ok {
		t.Fatalf("local source_uri should be omitted: %#v", raw)
	}

	assertNoResearchLocalReference(t, raw)
}

func TestResearchParamsToMapSanitizesNestedValues(t *testing.T) {
	params := ResearchParams{
		SourceHint:    "/Users/ruzenie/private/research-notes.md",
		FreshnessHint: "latest",
		BudgetHint: map[string]any{
			"max_queries": 3,
			"note":        "read file:///Users/ruzenie/private/research-notes.md before searching",
			"paths":       []string{"~/secrets.txt", "public-source"},
		},
	}

	raw := params.ToMap()
	if _, ok := raw["source_hint"]; ok {
		t.Fatalf("unsafe source_hint should be omitted: %#v", raw)
	}
	if raw["freshness_hint"] != "latest" {
		t.Fatalf("freshness_hint = %#v", raw)
	}

	assertNoResearchLocalReference(t, raw)
}

func TestResearchParamsToMapSanitizesEmbeddedAbsolutePathsAndTypedContainers(t *testing.T) {
	params := ResearchParams{
		SourceHint:    "docs",
		FreshnessHint: "latest",
		BudgetHint: map[string]any{
			"note":         "read /etc/hosts before searching",
			"windows_note": "open C:/Users/me/secret.txt",
			"typed_map":    map[string]string{"path": "/Users/me/secret.txt", "label": "public-source"},
			"typed_slice":  []string{"/etc/passwd", "public-docs"},
		},
	}

	raw := params.ToMap()
	assertNoResearchLocalReference(t, raw)
	budget, ok := raw["budget_hint"].(map[string]any)
	if !ok {
		t.Fatalf("budget_hint = %#v", raw["budget_hint"])
	}
	if _, ok := budget["note"]; ok {
		t.Fatalf("embedded unix path note should be omitted: %#v", budget)
	}
	if _, ok := budget["windows_note"]; ok {
		t.Fatalf("embedded windows path note should be omitted: %#v", budget)
	}
	typedMap, ok := budget["typed_map"].(map[string]any)
	if !ok || typedMap["label"] != "public-source" {
		t.Fatalf("typed_map should preserve safe values: %#v", budget["typed_map"])
	}
	if _, ok := typedMap["path"]; ok {
		t.Fatalf("typed_map path should be omitted: %#v", typedMap)
	}
	if !researchSliceHasSingleString(budget["typed_slice"], "public-docs") {
		t.Fatalf("typed_slice = %#v", budget["typed_slice"])
	}
}

func TestResearchParamsToMapPreservesSafeExternalURLs(t *testing.T) {
	hints := ResearchSourceHints{
		SourceHint: ResearchSourceHintPaper,
		SourceURI:  "https://arxiv.org/abs/1234.5678",
		Domains:    []string{"arxiv.org"},
	}
	hintMap := hints.ToMap()
	if hintMap["source_uri"] != "https://arxiv.org/abs/1234.5678" {
		t.Fatalf("source_uri should preserve external URL: %#v", hintMap)
	}

	raw := ResearchParams{
		SourceHint: "paper",
		BudgetHint: map[string]any{
			"url": "https://arxiv.org/abs/1234.5678",
		},
	}.ToMap()
	budget, ok := raw["budget_hint"].(map[string]any)
	if !ok || budget["url"] != "https://arxiv.org/abs/1234.5678" {
		t.Fatalf("budget url should preserve external URL: %#v", raw)
	}
}

func researchSliceHasSingleString(value any, want string) bool {
	switch typed := value.(type) {
	case []string:
		return len(typed) == 1 && typed[0] == want
	case []any:
		return len(typed) == 1 && typed[0] == want
	default:
		return false
	}
}

func assertNoResearchLocalReference(t *testing.T, value any) {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, unsafe := range []string{"file://", "/Users/ruzenie", "~/", `:\`, "/etc/", "C:/Users"} {
		if strings.Contains(text, unsafe) {
			t.Fatalf("exported research params should not contain %q: %s", unsafe, text)
		}
	}
}
