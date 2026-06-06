package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type fakeDiscussionBackend struct {
	runReq         discussion.StartRequest
	runResp        discussion.Response
	runErr         error
	runCalled      bool
	sessionReq     discussion.StartRequest
	session        discussion.DiscussionSession
	sessionErr     error
	sessionCalled  bool
	streamReq      discussion.StartRequest
	streamEvents   []discussion.StreamEvent
	streamErr      error
	streamCalled   bool
	artifactReq    discussion.ArtifactRequest
	artifactResp   discussion.ArtifactResponse
	artifactErr    error
	artifactCalled bool
}

func (b *fakeDiscussionBackend) RunDiscussion(ctx context.Context, req discussion.StartRequest) (discussion.Response, error) {
	b.runReq = req
	b.runCalled = true
	return b.runResp, b.runErr
}

func (b *fakeDiscussionBackend) CreateDiscussionSession(ctx context.Context, req discussion.StartRequest) (discussion.DiscussionSession, error) {
	b.sessionReq = req
	b.sessionCalled = true
	return b.session, b.sessionErr
}

func (b *fakeDiscussionBackend) StreamDiscussion(ctx context.Context, req discussion.StartRequest, emit func(discussion.StreamEvent)) error {
	b.streamReq = req
	b.streamCalled = true
	for _, event := range b.streamEvents {
		emit(event)
	}
	return b.streamErr
}

func (b *fakeDiscussionBackend) CreateDiscussionArtifact(ctx context.Context, req discussion.ArtifactRequest) (discussion.ArtifactResponse, error) {
	b.artifactReq = req
	b.artifactCalled = true
	return b.artifactResp, b.artifactErr
}

func TestStartDiscussionHandlerRunsImmediateDiscussion(t *testing.T) {
	backend := &fakeDiscussionBackend{
		runResp: discussion.Response{ID: "discussion-run-1", FinalPlan: "ship it"},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/discussions", strings.NewReader(`{"topic":"agent 落地"}`))

	StartDiscussionHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !backend.runCalled || backend.runReq.Topic != "agent 落地" {
		t.Fatalf("run call = called:%v req:%#v", backend.runCalled, backend.runReq)
	}
	if backend.sessionCalled {
		t.Fatalf("unexpected session creation")
	}
	var response discussion.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.ID != "discussion-run-1" || response.FinalPlan != "ship it" {
		t.Fatalf("response = %#v", response)
	}
}

func TestStartDiscussionHandlerCreatesSessionForStagedRequest(t *testing.T) {
	backend := &fakeDiscussionBackend{
		session: discussion.DiscussionSession{ID: "discussion-1", Topic: "agent 落地"},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/discussions", strings.NewReader(`{"topic":"agent 落地","stage_mode":"proposal"}`))

	StartDiscussionHandler(backend)(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !backend.sessionCalled || backend.sessionReq.StageMode != "proposal" {
		t.Fatalf("session call = called:%v req:%#v", backend.sessionCalled, backend.sessionReq)
	}
	if backend.runCalled {
		t.Fatalf("unexpected immediate run")
	}
}

func TestStreamDiscussionHandlerWritesEventsAndBackendError(t *testing.T) {
	backend := &fakeDiscussionBackend{
		streamEvents: []discussion.StreamEvent{{Type: "started", Message: "discussion started"}},
		streamErr:    errors.New("model stopped"),
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/stream", strings.NewReader(`{"topic":"agent 落地"}`))

	StreamDiscussionHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); contentType != "application/x-ndjson" {
		t.Fatalf("content-type = %q", contentType)
	}
	body := rec.Body.String()
	if !backend.streamCalled || backend.streamReq.Topic != "agent 落地" {
		t.Fatalf("stream call = called:%v req:%#v", backend.streamCalled, backend.streamReq)
	}
	if !strings.Contains(body, `"type":"started"`) || !strings.Contains(body, `"type":"error"`) || !strings.Contains(body, `"message":"model stopped"`) {
		t.Fatalf("body = %s", body)
	}
}

func TestCreateDiscussionArtifactHandlerDelegatesRequest(t *testing.T) {
	backend := &fakeDiscussionBackend{
		artifactResp: discussion.ArtifactResponse{
			ArtifactType: "solution",
			Content:      "proposal",
			AgentID:      "solution_writer",
			AgentName:    "Solution Writer",
		},
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/discussions/artifacts", strings.NewReader(`{"topic":"agent 落地","artifact_type":"solution"}`))

	CreateDiscussionArtifactHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !backend.artifactCalled || backend.artifactReq.Topic != "agent 落地" || backend.artifactReq.ArtifactType != "solution" {
		t.Fatalf("artifact call = called:%v req:%#v", backend.artifactCalled, backend.artifactReq)
	}
	var response discussion.ArtifactResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.ArtifactType != "solution" || response.AgentID != "solution_writer" {
		t.Fatalf("response = %#v", response)
	}
}
