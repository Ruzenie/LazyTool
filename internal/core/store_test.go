package core

import (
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
