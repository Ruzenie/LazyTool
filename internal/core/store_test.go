package core

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStore_SaveAndGetDevice(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	dev := Device{
		ID:       "mac-001",
		Name:     "MacBook Pro",
		Platform: "macos",
		Status:   "online",
		LastSeen: time.Now(),
	}
	if err := store.SaveDevice(dev); err != nil {
		t.Fatal(err)
	}

	got, err := store.GetDevice("mac-001")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "MacBook Pro" {
		t.Fatalf("expected MacBook Pro, got %s", got.Name)
	}
}

func TestStore_ListDevices(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	store.SaveDevice(Device{ID: "d1", Name: "Dev1", Platform: "macos", Status: "online", LastSeen: time.Now()})
	store.SaveDevice(Device{ID: "d2", Name: "Dev2", Platform: "android", Status: "offline", LastSeen: time.Now()})

	devices, err := store.ListDevices()
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devices))
	}
}

func TestStore_SaveTaskResult(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	r := TaskResult{
		TaskID:   "t-001",
		Output:   "all tests passed",
		Status:   "success",
		Duration: 5 * time.Second,
	}
	if err := store.SaveTaskResult(r); err != nil {
		t.Fatal(err)
	}

	results, err := store.ListTaskResults(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "success" {
		t.Fatalf("unexpected results: %+v", results)
	}
}

func TestStore_DeleteTaskResult(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.SaveTaskResult(TaskResult{TaskID: "t-del", Output: "x", Status: "success"}); err != nil {
		t.Fatal(err)
	}

	deleted, err := store.DeleteTaskResult("t-del")
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("expected task to be deleted")
	}

	results, err := store.ListTaskResults(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 0 {
		t.Fatalf("expected no results after delete, got %+v", results)
	}

	// Deleting a non-existent task reports not-found without error.
	deleted, err = store.DeleteTaskResult("missing")
	if err != nil {
		t.Fatal(err)
	}
	if deleted {
		t.Fatal("expected deleted=false for missing task")
	}
}

func TestStore_SaveListGetDeleteWorkflowRecord(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	older := WorkflowRecord{
		ID:        "workflow-older",
		Name:      "Older Workflow",
		Status:    "draft",
		Payload:   `{"id":"workflow-older","name":"Older Workflow"}`,
		CreatedAt: time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC),
	}
	newer := WorkflowRecord{
		ID:        "workflow-newer",
		Name:      "Newer Workflow",
		Status:    "enabled",
		Payload:   `{"id":"workflow-newer","name":"Newer Workflow"}`,
		CreatedAt: time.Date(2026, 6, 1, 2, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC),
	}
	if err := store.SaveWorkflowRecord(older); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWorkflowRecord(newer); err != nil {
		t.Fatal(err)
	}

	records, err := store.ListWorkflowRecords()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 workflow records, got %d", len(records))
	}
	if records[0].ID != "workflow-newer" || records[1].ID != "workflow-older" {
		t.Fatalf("records not ordered by updated_at desc: %#v", records)
	}

	got, ok, err := store.GetWorkflowRecord("workflow-older")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected workflow record to be found")
	}
	if got.Name != older.Name || got.Payload != older.Payload {
		t.Fatalf("unexpected workflow record: %#v", got)
	}

	deleted, err := store.DeleteWorkflowRecord("workflow-older")
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("expected workflow record to be deleted")
	}
	_, ok, err = store.GetWorkflowRecord("workflow-older")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected deleted workflow to be missing")
	}
	deleted, err = store.DeleteWorkflowRecord("workflow-missing")
	if err != nil {
		t.Fatal(err)
	}
	if deleted {
		t.Fatal("expected deleted=false for missing workflow")
	}
}

func TestStore_SaveListGetWorkflowRunRecord(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	older := WorkflowRunRecord{
		ID:         "run-older",
		WorkflowID: "workflow-1",
		Status:     "queued",
		Payload:    `{"id":"run-older","workflow_id":"workflow-1","status":"queued"}`,
		CreatedAt:  time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC),
		UpdatedAt:  time.Date(2026, 6, 1, 1, 0, 0, 0, time.UTC),
	}
	newer := WorkflowRunRecord{
		ID:         "run-newer",
		WorkflowID: "workflow-1",
		Status:     "succeeded",
		Payload:    `{"id":"run-newer","workflow_id":"workflow-1","status":"succeeded"}`,
		CreatedAt:  time.Date(2026, 6, 1, 2, 0, 0, 0, time.UTC),
		UpdatedAt:  time.Date(2026, 6, 1, 3, 0, 0, 0, time.UTC),
	}
	otherWorkflow := WorkflowRunRecord{
		ID:         "run-other-workflow",
		WorkflowID: "workflow-2",
		Status:     "failed",
		Payload:    `{"id":"run-other-workflow","workflow_id":"workflow-2","status":"failed"}`,
		CreatedAt:  time.Date(2026, 6, 1, 4, 0, 0, 0, time.UTC),
		UpdatedAt:  time.Date(2026, 6, 1, 4, 0, 0, 0, time.UTC),
	}
	if err := store.SaveWorkflowRunRecord(older); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWorkflowRunRecord(newer); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveWorkflowRunRecord(otherWorkflow); err != nil {
		t.Fatal(err)
	}

	got, ok, err := store.GetWorkflowRunRecord("run-older")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected workflow run record to be found")
	}
	if got.WorkflowID != older.WorkflowID || got.Status != older.Status || got.Payload != older.Payload {
		t.Fatalf("unexpected workflow run record: %#v", got)
	}

	records, err := store.ListWorkflowRunRecords("workflow-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("expected 2 workflow run records, got %d", len(records))
	}
	if records[0].ID != "run-newer" || records[1].ID != "run-older" {
		t.Fatalf("records not ordered by updated_at desc: %#v", records)
	}
}

func TestStoreOpensAbsolutePathWithSpaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Application Support", "LazyTool", "lazy-tool.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if err := store.SaveTaskResult(TaskResult{TaskID: "space-path", Output: "ok", Status: "success"}); err != nil {
		t.Fatal(err)
	}
	results, err := store.ListTaskResults(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].TaskID != "space-path" {
		t.Fatalf("unexpected results from space path db: %#v", results)
	}
}
