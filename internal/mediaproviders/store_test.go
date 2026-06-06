package mediaproviders

import (
	"testing"
	"time"
)

func TestTaskStoreSavesAndGetsTask(t *testing.T) {
	store := NewTaskStore(t.TempDir())
	task := MediaTask{
		ID:        "task-1",
		RemoteID:  "remote-1",
		Kind:      KindVideo,
		Status:    TaskStatusRunning,
		Provider:  "runway",
		Model:     "gen-3",
		Prompt:    "city lights",
		Progress:  42,
		PollURL:   "https://example.test/poll",
		ResultURL: "https://example.test/result",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	if err := store.Save(task); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Get("task-1")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected task")
	}
	if got.ID != task.ID || got.RemoteID != task.RemoteID || got.Status != task.Status || got.Progress != task.Progress {
		t.Fatalf("unexpected task: %#v", got)
	}

	reloaded := NewTaskStore(t.TempDir())
	if _, ok, err := reloaded.Get("task-1"); err != nil || ok {
		t.Fatalf("empty store should not find task, ok=%v err=%v", ok, err)
	}
}

func TestTaskStorePersistsAcrossInstances(t *testing.T) {
	dir := t.TempDir()
	store := NewTaskStore(dir)
	if err := store.Save(MediaTask{ID: "task-1", Kind: KindImage, Status: TaskStatusSucceeded}); err != nil {
		t.Fatal(err)
	}
	reloaded := NewTaskStore(dir)
	got, ok, err := reloaded.Get("task-1")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got.Kind != KindImage || got.Status != TaskStatusSucceeded {
		t.Fatalf("unexpected persisted task ok=%v task=%#v", ok, got)
	}
}
