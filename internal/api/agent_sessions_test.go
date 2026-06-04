package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agenthost"
)

func TestFlattenAgentMessagesDropsToolBodies(t *testing.T) {
	// A huge tool result must NOT appear in the record — only a one-line summary
	// of the tool call (name), plus user/assistant text.
	huge := strings.Repeat("x", 500_000)
	messages := []agenthost.Message{
		{Kind: agenthost.MessageText, Role: "user", Text: "go"},
		{Kind: agenthost.MessageToolCall, ToolName: "shell", ToolInput: huge},
		{Kind: agenthost.MessageToolResult, Text: huge},
		{Kind: agenthost.MessageThinking, Text: huge},
		{Kind: agenthost.MessageText, Role: "assistant", Text: "done"},
	}
	out := flattenAgentMessages(messages)
	if len(out) > 1_000 {
		t.Fatalf("tool bodies should be dropped, got %d chars", len(out))
	}
	if !strings.Contains(out, "User: go") || !strings.Contains(out, "Assistant: done") {
		t.Fatalf("missing user/assistant text: %q", out)
	}
	if !strings.Contains(out, "调用了工具 shell") {
		t.Fatalf("expected one-line tool summary: %q", out)
	}
	if strings.Contains(out, "xxxxx") {
		t.Fatalf("tool body leaked into record")
	}
}

func TestFlattenAgentMessagesSmallPassthrough(t *testing.T) {
	messages := []agenthost.Message{
		{Kind: agenthost.MessageText, Role: "user", Text: "hi"},
		{Kind: agenthost.MessageText, Role: "assistant", Text: "hello"},
	}
	out := flattenAgentMessages(messages)
	if !strings.Contains(out, "User: hi") || !strings.Contains(out, "Assistant: hello") {
		t.Fatalf("unexpected flatten output: %q", out)
	}
	if strings.Contains(out, "截断") {
		t.Fatalf("small output should not be truncated")
	}
}

func TestStopAllAgentSessionsRouteStopsRunningSessions(t *testing.T) {
	manager := agenthost.NewManager(agenthost.Options{
		Resolver: func(agenthost.StartRequest) (agenthost.CommandSpec, error) {
			return agenthost.CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "sleep 30"}}, nil
		},
	})
	sessionA, err := manager.Start(agenthost.StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	sessionB, err := manager.Start(agenthost.StartRequest{Executor: "claude-code"})
	if err != nil {
		t.Fatal(err)
	}

	rec := performAgentSessionRequest(&Server{agentSessions: manager}, http.MethodPost, "/api/agent-sessions/stop-all", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 2 {
		t.Fatalf("count=%d want 2", resp.Count)
	}

	waitForAPI(t, 2*time.Second, func() bool {
		a, _ := manager.Get(sessionA.ID)
		b, _ := manager.Get(sessionB.ID)
		return a.Status == agenthost.StatusCancelled && b.Status == agenthost.StatusCancelled
	})
}

func TestClearEndedAgentSessionsRouteRemovesOnlyEndedSessions(t *testing.T) {
	manager := agenthost.NewManager(agenthost.Options{
		Resolver: func(req agenthost.StartRequest) (agenthost.CommandSpec, error) {
			if req.Executor == "opencode" {
				return agenthost.CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "sleep 30"}}, nil
			}
			return agenthost.CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "printf done"}}, nil
		},
	})
	ended, err := manager.Start(agenthost.StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	running, err := manager.Start(agenthost.StartRequest{Executor: "opencode"})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Stop(running.ID)

	waitForAPI(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(ended.ID)
		return snapshot.Status == agenthost.StatusCompleted
	})

	rec := performAgentSessionRequest(&Server{agentSessions: manager}, http.MethodPost, "/api/agent-sessions/clear-ended", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 1 {
		t.Fatalf("count=%d want 1", resp.Count)
	}
	if _, ok := manager.Get(ended.ID); ok {
		t.Fatal("expected ended session to be removed")
	}
	if _, ok := manager.Get(running.ID); !ok {
		t.Fatal("expected running session to remain")
	}
}

func TestRemoveAgentSessionRouteRejectsRunningAndRemovesEnded(t *testing.T) {
	manager := agenthost.NewManager(agenthost.Options{
		Resolver: func(req agenthost.StartRequest) (agenthost.CommandSpec, error) {
			if req.Executor == "claude-code" {
				return agenthost.CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "sleep 30"}}, nil
			}
			return agenthost.CommandSpec{Name: "/bin/sh", Args: []string{"-lc", "printf done"}}, nil
		},
	})
	ended, err := manager.Start(agenthost.StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	running, err := manager.Start(agenthost.StartRequest{Executor: "claude-code"})
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Stop(running.ID)

	waitForAPI(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(ended.ID)
		return snapshot.Status == agenthost.StatusCompleted
	})

	runningRec := performAgentSessionRequest(&Server{agentSessions: manager}, http.MethodDelete, "/api/agent-sessions/"+running.ID, "")
	if runningRec.Code != http.StatusBadRequest {
		t.Fatalf("running remove status %d body %s", runningRec.Code, runningRec.Body.String())
	}

	endedRec := performAgentSessionRequest(&Server{agentSessions: manager}, http.MethodDelete, "/api/agent-sessions/"+ended.ID, "")
	if endedRec.Code != http.StatusOK {
		t.Fatalf("ended remove status %d body %s", endedRec.Code, endedRec.Body.String())
	}
	var snapshot agenthost.SessionSnapshot
	if err := json.Unmarshal(endedRec.Body.Bytes(), &snapshot); err != nil {
		t.Fatal(err)
	}
	if snapshot.ID != ended.ID {
		t.Fatalf("removed session id=%q want %q", snapshot.ID, ended.ID)
	}
	if _, ok := manager.Get(ended.ID); ok {
		t.Fatal("expected ended session to be removed")
	}
}

func TestSendAgentSessionInputRouteAcceptsEnterKey(t *testing.T) {
	manager := agenthost.NewManager(agenthost.Options{
		Resolver: func(agenthost.StartRequest) (agenthost.CommandSpec, error) {
			return agenthost.CommandSpec{
				Name: "/bin/sh",
				Args: []string{"-lc", "printf 'Press enter '; read answer; printf 'answer:%s\\n' \"$answer\""},
			}, nil
		},
	})
	session, err := manager.Start(agenthost.StartRequest{Executor: "codex"})
	if err != nil {
		t.Fatal(err)
	}

	waitForAPI(t, time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.WaitingInput
	})

	rec := performAgentSessionRequest(&Server{agentSessions: manager}, http.MethodPost, "/api/agent-sessions/"+session.ID+"/input", `{"text":"\n"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	waitForAPI(t, 2*time.Second, func() bool {
		snapshot, _ := manager.Get(session.ID)
		return snapshot.Status == agenthost.StatusCompleted && strings.Contains(snapshot.Transcript, "answer:")
	})
}

func performAgentSessionRequest(server *Server, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)
	return rec
}

func waitForAPI(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("condition was not met before timeout")
}
