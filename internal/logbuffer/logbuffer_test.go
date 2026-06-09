package logbuffer

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestRingEvictsOldestBeyondCapacity(t *testing.T) {
	r := NewRing(3)
	for i := 0; i < 5; i++ {
		r.Append(Entry{Level: "info", Message: string(rune('a' + i))})
	}
	got := r.Snapshot("debug", 0)
	if len(got) != 3 {
		t.Fatalf("len = %d, want 3", len(got))
	}
	if got[0].Message != "c" || got[2].Message != "e" {
		t.Fatalf("unexpected retained entries: %+v", got)
	}
}

func TestSnapshotFiltersByLevel(t *testing.T) {
	r := NewRing(10)
	r.Append(Entry{Level: "debug", Message: "d"})
	r.Append(Entry{Level: "info", Message: "i"})
	r.Append(Entry{Level: "warn", Message: "w"})
	r.Append(Entry{Level: "error", Message: "e"})

	got := r.Snapshot("warn", 0)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2 (warn+error)", len(got))
	}
	if got[0].Message != "w" || got[1].Message != "e" {
		t.Fatalf("unexpected entries: %+v", got)
	}
}

func TestSnapshotLimitKeepsNewest(t *testing.T) {
	r := NewRing(10)
	for _, m := range []string{"1", "2", "3", "4"} {
		r.Append(Entry{Level: "info", Message: m})
	}
	got := r.Snapshot("info", 2)
	if len(got) != 2 || got[0].Message != "3" || got[1].Message != "4" {
		t.Fatalf("limit snapshot = %+v, want newest [3 4]", got)
	}
}

func TestHandlerAppendsAndDelegates(t *testing.T) {
	r := NewRing(10)
	var buf bytes.Buffer
	next := slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(NewHandler(r, next))

	logger.Info("hello", "k", "v")

	got := r.Snapshot("debug", 0)
	if len(got) != 1 {
		t.Fatalf("ring len = %d, want 1", len(got))
	}
	if got[0].Level != "info" || got[0].Message != "hello" {
		t.Fatalf("unexpected entry: %+v", got[0])
	}
	if buf.Len() == 0 {
		t.Fatal("expected underlying handler to receive the record")
	}
}

func TestHandlerRespectsEnabledLevel(t *testing.T) {
	r := NewRing(10)
	next := slog.NewTextHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelWarn})
	h := NewHandler(r, next)
	if h.Enabled(context.Background(), slog.LevelInfo) {
		t.Fatal("info should be disabled when underlying level is warn")
	}
	if !h.Enabled(context.Background(), slog.LevelError) {
		t.Fatal("error should be enabled")
	}
}

func TestDefaultIsShared(t *testing.T) {
	if Default() != Default() {
		t.Fatal("Default should return the same shared ring")
	}
}

func TestEntryCarriesTimestamp(t *testing.T) {
	r := NewRing(2)
	now := time.Now()
	r.Append(Entry{Time: now, Level: "info", Message: "x"})
	got := r.Snapshot("info", 0)
	if !got[0].Time.Equal(now) {
		t.Fatalf("time = %v, want %v", got[0].Time, now)
	}
}
