package contract

import (
	"encoding/json"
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
