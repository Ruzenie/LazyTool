package discussion

import (
	"testing"
	"time"
)

func TestSessionStorePersistsSessionsRunsAndReplays(t *testing.T) {
	path := t.TempDir() + "/discussion_sessions.json"
	store, err := NewPersistentSessionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	session := DiscussionSession{
		ID:        "discussion-1",
		Topic:     "讨论室优化",
		Stage:     StageDiscussion,
		Status:    StatusWaitingUser,
		CreatedAt: now,
		UpdatedAt: now,
		Participants: []Participant{
			{ID: "architecture_engineer", Name: "架构工程师", Role: "设计方案", Provider: "openai", Model: "gpt-4o"},
		},
		Messages: []DiscussionMessage{
			{ID: "m1", SenderType: SenderAgent, SenderID: "architecture_engineer", Content: "先做持久化", Round: 1, Stage: StageDiscussion, CreatedAt: now},
		},
	}
	store.Save(session)
	store.SaveRun("discussion-1", "run-1", []DiscussionRunEvent{
		{Type: "started", ID: "discussion-1", RunID: "run-1", Stage: StageDiscussion, Status: StatusRunning},
		{Type: "final", ID: "discussion-1", RunID: "run-1", Stage: StageDiscussion, Status: StatusWaitingUser},
	})
	store.SaveReplay("discussion-1", "run_round", "request-1", StageActionReplay{
		RunID:     "run-1",
		Stage:     StageDiscussion,
		Status:    StatusWaitingUser,
		StreamURL: "/api/discussions/discussion-1/stream?run_id=run-1",
	})

	reloaded, err := NewPersistentSessionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := reloaded.Get("discussion-1")
	if !ok {
		t.Fatal("expected persisted session")
	}
	if got.Topic != "讨论室优化" || len(got.Messages) != 1 || got.Participants[0].ID != "architecture_engineer" {
		t.Fatalf("session did not persist fully: %#v", got)
	}
	events := reloaded.GetRun("discussion-1", "run-1")
	if len(events) != 2 || events[1].Status != StatusWaitingUser {
		t.Fatalf("run events did not persist: %#v", events)
	}
	replay, ok := reloaded.GetReplay("discussion-1", "run_round", "request-1")
	if !ok || replay.RunID != "run-1" {
		t.Fatalf("replay did not persist: %#v ok=%v", replay, ok)
	}
}
