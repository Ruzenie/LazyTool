package api

import "testing"

func TestNormalizeAgentActionsAllowsAutomationRequest(t *testing.T) {
	actions := normalizeAgentActions([]AgentAction{
		{
			Type: "automation_request",
			Payload: map[string]string{
				"capability": "browser.open_url",
				"url":        "https://example.com",
				"target":     "Google Chrome",
			},
		},
	})
	if len(actions) != 1 {
		t.Fatalf("expected one action, got %#v", actions)
	}
	if actions[0].Type != "automation_request" {
		t.Fatalf("bad type %s", actions[0].Type)
	}
	if actions[0].Payload["capability"] != "browser.open_url" {
		t.Fatalf("bad capability payload %#v", actions[0].Payload)
	}
	if actions[0].Payload["url"] != "https://example.com" {
		t.Fatalf("bad url payload %#v", actions[0].Payload)
	}
	if actions[0].Payload["target"] != "Google Chrome" {
		t.Fatalf("bad target payload %#v", actions[0].Payload)
	}
}

func TestHeuristicAgentResponseForOpenURL(t *testing.T) {
	resp := heuristicAgentResponse("用浏览器打开 https://example.com")
	found := false
	for _, action := range resp.Actions {
		if action.Type == "automation_request" && action.Payload["capability"] == "browser.open_url" {
			found = true
			if action.Payload["url"] != "https://example.com" {
				t.Fatalf("bad url payload %#v", action.Payload)
			}
		}
	}
	if !found {
		t.Fatalf("missing browser automation action: %#v", resp.Actions)
	}
}
