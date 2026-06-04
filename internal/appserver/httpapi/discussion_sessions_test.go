package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type fakeDiscussionSessionsBackend struct {
	sessions       []discussion.DiscussionSession
	session        discussion.DiscussionSession
	sessionOK      bool
	deletedID      string
	deleted        bool
	deleteErr      error
	messageID      string
	messageReq     discussion.MessageRequest
	messageResp    discussion.MessageResponse
	messageOK      bool
	messageErr     error
	actionID       string
	actionReq      discussion.StageActionRequest
	actionResp     discussion.StageActionResponse
	actionOK       bool
	actionErr      error
	events         []discussion.DiscussionRunEvent
	runRequestedID string
}

func (b *fakeDiscussionSessionsBackend) ListDiscussionSessions() []discussion.DiscussionSession {
	return b.sessions
}

func (b *fakeDiscussionSessionsBackend) GetDiscussionSession(id string) (discussion.DiscussionSession, bool) {
	return b.session, b.sessionOK
}

func (b *fakeDiscussionSessionsBackend) DeleteDiscussionSession(id string) (bool, error) {
	b.deletedID = id
	return b.deleted, b.deleteErr
}

func (b *fakeDiscussionSessionsBackend) PostDiscussionMessage(id string, req discussion.MessageRequest) (discussion.MessageResponse, bool, error) {
	b.messageID = id
	b.messageReq = req
	return b.messageResp, b.messageOK, b.messageErr
}

func (b *fakeDiscussionSessionsBackend) PostDiscussionStageAction(id string, req discussion.StageActionRequest) (discussion.StageActionResponse, bool, error) {
	b.actionID = id
	b.actionReq = req
	return b.actionResp, b.actionOK, b.actionErr
}

func (b *fakeDiscussionSessionsBackend) DiscussionRunEvents(id, runID string) []discussion.DiscussionRunEvent {
	b.runRequestedID = runID
	return b.events
}

func TestListDiscussionSessionsHandlerWritesSessions(t *testing.T) {
	backend := &fakeDiscussionSessionsBackend{
		sessions: []discussion.DiscussionSession{{ID: "discussion-1", Topic: "方案"}},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/discussions", nil)

	ListDiscussionSessionsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var sessions []discussion.DiscussionSession
	if err := json.Unmarshal(rec.Body.Bytes(), &sessions); err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || sessions[0].ID != "discussion-1" {
		t.Fatalf("sessions = %#v", sessions)
	}
}

func TestDeleteDiscussionSessionHandlerDelegatesID(t *testing.T) {
	backend := &fakeDiscussionSessionsBackend{deleted: true}
	rec := httptest.NewRecorder()
	req := discussionSessionRouteRequest(http.MethodDelete, "/api/discussions/discussion-1", "discussion-1", nil)

	DeleteDiscussionSessionHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.deletedID != "discussion-1" {
		t.Fatalf("deletedID = %q", backend.deletedID)
	}
}

func TestPostDiscussionMessageHandlerDelegatesRequest(t *testing.T) {
	backend := &fakeDiscussionSessionsBackend{
		messageOK:   true,
		messageResp: discussion.MessageResponse{SessionID: "discussion-1", MessageID: "msg-1"},
	}
	rec := httptest.NewRecorder()
	req := discussionSessionRouteRequest(http.MethodPost, "/api/discussions/discussion-1/messages", "discussion-1", strings.NewReader(`{"content":"继续","mode":"user"}`))

	PostDiscussionMessageHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.messageID != "discussion-1" || backend.messageReq.Content != "继续" || backend.messageReq.Mode != "user" {
		t.Fatalf("message call = id:%q req:%#v", backend.messageID, backend.messageReq)
	}
}

func TestStreamDiscussionSessionHandlerWritesRunEvents(t *testing.T) {
	backend := &fakeDiscussionSessionsBackend{
		sessionOK: true,
		session:   discussion.DiscussionSession{ID: "discussion-1", ActiveRunID: "run-1"},
		events: []discussion.DiscussionRunEvent{{
			Type:  "final",
			ID:    "discussion-1",
			RunID: "run-1",
			Stage: discussion.StageDiscussion,
		}},
	}
	rec := httptest.NewRecorder()
	req := discussionSessionRouteRequest(http.MethodPost, "/api/discussions/discussion-1/stream", "discussion-1", nil)

	StreamDiscussionSessionHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.runRequestedID != "run-1" {
		t.Fatalf("runRequestedID = %q", backend.runRequestedID)
	}
	if !strings.Contains(rec.Body.String(), `"type":"final"`) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

func discussionSessionRouteRequest(method, target, id string, body *strings.Reader) *http.Request {
	var reader *strings.Reader
	if body != nil {
		reader = body
	} else {
		reader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, target, reader)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", id)
	return req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))
}
