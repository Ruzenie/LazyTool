package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agenthost"
)

type fakeAgentSessionsBackend struct {
	sessions     []agenthost.SessionSnapshot
	session      agenthost.SessionSnapshot
	count        int
	err          error
	found        bool
	startRequest agenthost.StartRequest
	inputID      string
	inputText    string
	stopID       string
	removeID     string
}

func (b *fakeAgentSessionsBackend) ListAgentSessionSnapshots() ([]agenthost.SessionSnapshot, error) {
	return append([]agenthost.SessionSnapshot(nil), b.sessions...), b.err
}

func (b *fakeAgentSessionsBackend) StartAgentSessionSnapshot(req agenthost.StartRequest) (agenthost.SessionSnapshot, error) {
	b.startRequest = req
	return b.session, b.err
}

func (b *fakeAgentSessionsBackend) GetAgentSessionSnapshot(string) (agenthost.SessionSnapshot, bool, error) {
	return b.session, b.found, b.err
}

func (b *fakeAgentSessionsBackend) SendAgentSessionInputText(id, text string) (agenthost.SessionSnapshot, error) {
	b.inputID = id
	b.inputText = text
	return b.session, b.err
}

func (b *fakeAgentSessionsBackend) StopAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, error) {
	b.stopID = id
	return b.session, b.err
}

func (b *fakeAgentSessionsBackend) StopAllAgentSessionSnapshots() (int, error) {
	return b.count, b.err
}

func (b *fakeAgentSessionsBackend) RemoveAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, bool, error) {
	b.removeID = id
	return b.session, b.found, b.err
}

func (b *fakeAgentSessionsBackend) ClearEndedAgentSessionSnapshots() (int, error) {
	return b.count, b.err
}

func TestStartAgentSessionHandlerBuildsStartRequest(t *testing.T) {
	backend := &fakeAgentSessionsBackend{session: agenthost.SessionSnapshot{ID: "session-1"}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent-sessions", strings.NewReader(`{"executor":"codex","workdir":"/tmp/project","prompt":"hello","mode":"headless"}`))

	StartAgentSessionHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.startRequest.Executor != "codex" || backend.startRequest.Workdir != "/tmp/project" || backend.startRequest.Prompt != "hello" || backend.startRequest.Mode != agenthost.ModeHeadless {
		t.Fatalf("startRequest = %#v", backend.startRequest)
	}
}

func TestSendAgentSessionInputHandlerRequiresText(t *testing.T) {
	backend := &fakeAgentSessionsBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent-sessions/session-1/input", strings.NewReader(`{"text":""}`))

	SendAgentSessionInputHandler(backend)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRemoveAgentSessionHandlerReturnsNotFound(t *testing.T) {
	backend := &fakeAgentSessionsBackend{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/agent-sessions/session-1", nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", "session-1")
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

	RemoveAgentSessionHandler(backend)(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestStopAllAgentSessionsHandlerWritesCount(t *testing.T) {
	backend := &fakeAgentSessionsBackend{count: 2}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/agent-sessions/stop-all", nil)

	StopAllAgentSessionsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Count != 2 {
		t.Fatalf("count=%d", resp.Count)
	}
}
