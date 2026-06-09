// Package logbuffer keeps a bounded, in-memory ring of recent log records and
// exposes them as a slog.Handler. The macOS client reads the snapshot through
// GET /api/logs so the running backend's logs are visible inside the app.
package logbuffer

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// defaultCapacity is how many recent entries the shared ring retains.
const defaultCapacity = 500

// Entry is a single captured log record, serialised to the client as JSON.
type Entry struct {
	Time    time.Time `json:"time"`
	Level   string    `json:"level"`
	Message string    `json:"message"`
}

// Ring is a fixed-capacity, concurrency-safe buffer of the most recent entries.
type Ring struct {
	mu      sync.Mutex
	entries []Entry
	cap     int
}

// NewRing returns a ring retaining the most recent capacity entries. A
// non-positive capacity falls back to defaultCapacity.
func NewRing(capacity int) *Ring {
	if capacity <= 0 {
		capacity = defaultCapacity
	}
	return &Ring{cap: capacity}
}

// Append records an entry, evicting the oldest once capacity is exceeded.
func (r *Ring) Append(e Entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = append(r.entries, e)
	if len(r.entries) > r.cap {
		r.entries = r.entries[len(r.entries)-r.cap:]
	}
}

// Snapshot returns the most recent entries at or above minLevel, newest last,
// capped at limit. A non-positive limit returns every matching entry.
func (r *Ring) Snapshot(minLevel string, limit int) []Entry {
	threshold := levelRank(minLevel)

	r.mu.Lock()
	matched := make([]Entry, 0, len(r.entries))
	for _, e := range r.entries {
		if levelRank(e.Level) >= threshold {
			matched = append(matched, e)
		}
	}
	r.mu.Unlock()

	if limit > 0 && len(matched) > limit {
		matched = matched[len(matched)-limit:]
	}
	return matched
}

var (
	defaultRing     *Ring
	defaultRingOnce sync.Once
)

// Default returns the process-wide shared ring, lazily initialised.
func Default() *Ring {
	defaultRingOnce.Do(func() {
		defaultRing = NewRing(defaultCapacity)
	})
	return defaultRing
}

// Handler is a slog.Handler that records each entry into a Ring while
// delegating to an underlying handler so existing log destinations (stderr and
// the /tmp log file) keep working.
type Handler struct {
	ring *Ring
	next slog.Handler
}

// NewHandler wraps next so every record is also appended to ring. The wrapping
// handler honours next's enabled level.
func NewHandler(ring *Ring, next slog.Handler) *Handler {
	if ring == nil {
		ring = Default()
	}
	return &Handler{ring: ring, next: next}
}

func (h *Handler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *Handler) Handle(ctx context.Context, record slog.Record) error {
	h.ring.Append(Entry{
		Time:    record.Time,
		Level:   strings.ToLower(record.Level.String()),
		Message: record.Message,
	})
	return h.next.Handle(ctx, record)
}

func (h *Handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &Handler{ring: h.ring, next: h.next.WithAttrs(attrs)}
}

func (h *Handler) WithGroup(name string) slog.Handler {
	return &Handler{ring: h.ring, next: h.next.WithGroup(name)}
}

// levelRank maps a textual level to an ordering used for filtering. Unknown
// levels rank as info so they are not silently hidden.
func levelRank(level string) int {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return 0
	case "warn", "warning":
		return 2
	case "error":
		return 3
	default: // info and anything unrecognised
		return 1
	}
}
