package discussion

import (
	"bytes"
	"os"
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

func TestPersistentSessionStoreSerializesEmptyArtifactSourceIDsAsArray(t *testing.T) {
	path := t.TempDir() + "/discussion_sessions.json"
	store, err := NewPersistentSessionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	store.Save(DiscussionSession{
		ID:        "discussion-empty-sources",
		Topic:     "空来源消息",
		Stage:     StageDiscussion,
		Status:    StatusWaitingUser,
		CreatedAt: now,
		UpdatedAt: now,
		Artifacts: []DiscussionArtifact{
			{
				ID:        "discussion-empty-sources:working_note",
				Type:      ArtifactWorkingNote,
				Stage:     StageDiscussion,
				Status:    ArtifactReady,
				Version:   1,
				Content:   "工作文档",
				UpdatedAt: now,
			},
		},
	})

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte(`"source_message_ids": null`)) {
		t.Fatalf("source_message_ids must serialize as an empty array, got: %s", data)
	}
	if !bytes.Contains(data, []byte(`"source_message_ids": []`)) {
		t.Fatalf("source_message_ids empty array missing, got: %s", data)
	}
}

func TestPersistentSessionStoreRepairsDuplicateMessageIDs(t *testing.T) {
	path := t.TempDir() + "/discussion_sessions.json"
	data := []byte(`{
  "sessions": [{
    "id": "discussion-1",
    "topic": "讨论室优化",
    "stage": "discussion",
    "status": "waiting_user",
    "participants": [],
    "messages": [
      {"id":"discussion-1-msg-1","sender_type":"agent","sender_id":"requirements_analyst","content":"需求","round":1,"stage":"discussion","created_at":"2026-05-30T12:00:00Z"},
      {"id":"discussion-1-msg-1","sender_type":"agent","sender_id":"architecture_engineer","content":"架构","round":1,"stage":"discussion","created_at":"2026-05-30T12:00:01Z"}
    ],
    "artifacts": [{
      "id":"discussion-1:working_note",
      "type":"working_note",
      "stage":"discussion",
      "status":"ready",
      "version":2,
      "content":"工作文档",
      "source_message_ids":["discussion-1-msg-1","discussion-1-msg-1"],
      "updated_at":"2026-05-30T12:00:01Z"
    }],
    "created_at": "2026-05-30T12:00:00Z",
    "updated_at": "2026-05-30T12:00:01Z"
  }],
  "runs": {},
  "replays": {}
}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	store, err := NewPersistentSessionStore(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := store.Get("discussion-1")
	if !ok {
		t.Fatal("expected persisted session")
	}
	if got.Messages[0].ID != "discussion-1-msg-1" || got.Messages[1].ID != "discussion-1-msg-2" {
		t.Fatalf("duplicate ids were not repaired: %#v", got.Messages)
	}
	if len(got.Artifacts) != 1 || got.Artifacts[0].SourceMessageIDs[1] != "discussion-1-msg-2" {
		t.Fatalf("artifact source ids were not repaired: %#v", got.Artifacts)
	}
}

func TestSessionStoreListReturnsRecentSessionsFirst(t *testing.T) {
	store := NewSessionStore()
	now := time.Now().UTC()
	store.Save(DiscussionSession{ID: "old", Topic: "旧讨论", CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)})
	store.Save(DiscussionSession{ID: "new", Topic: "新讨论", CreatedAt: now, UpdatedAt: now})

	sessions := store.List()

	if len(sessions) != 2 || sessions[0].ID != "new" || sessions[1].ID != "old" {
		t.Fatalf("sessions not sorted recent first: %#v", sessions)
	}
}
