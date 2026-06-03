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
	if event.EventID == "" {
		t.Fatal("event id should be set")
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
	if decoded.Target != "飞书" || decoded.Capability != "macos.open_app" {
		t.Fatalf("decoded params = %#v", decoded)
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
