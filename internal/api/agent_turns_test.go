package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestAgentTurnStreamEmitsV2Events(t *testing.T) {
	server := &Server{cfg: &config.Config{Agent: config.AgentConfig{RuntimeVersion: "v2", RuntimeV2Enabled: true}}}
	body := bytes.NewBufferString(`{"protocol_version":"v2","message":"agent 如何落地"}`)
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/turns/stream", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sawRoute, sawDone bool
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var event contract.AgentTurnEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("decode event %q: %v", line, err)
		}
		if event.ProtocolVersion != contract.ProtocolVersionV2 {
			t.Fatalf("protocol version = %q", event.ProtocolVersion)
		}
		if event.Type == contract.EventRouteDecided {
			sawRoute = true
		}
		if event.Type == contract.EventTurnCompleted {
			sawDone = true
		}
	}
	if !sawRoute || !sawDone {
		t.Fatalf("sawRoute=%v sawDone=%v body=%s", sawRoute, sawDone, rec.Body.String())
	}
}
