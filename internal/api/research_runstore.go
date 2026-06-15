package api

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/ruzenie/lazy-tool/internal/researchrun"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type ResearchRunStore struct {
	mu      sync.RWMutex
	runs    map[string]*researchRunState
	counter uint64
	path    string
}
type researchRunState struct {
	run      researchrun.Run
	events   []researchrun.Event
	done     chan struct{}
	cancel   context.CancelFunc
	cancelMu sync.Mutex
}

func NewResearchRunStore() *ResearchRunStore {
	return &ResearchRunStore{runs: map[string]*researchRunState{}}
}
func NewPersistentResearchRunStore(path string) (*ResearchRunStore, error) {
	store := NewResearchRunStore()
	store.path = strings.TrimSpace(path)
	if store.path == "" {
		return store, nil
	}
	data, err := os.ReadFile(store.path)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return nil, err
	}
	var snapshot researchRunStoreSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	maxSequence := snapshot.Counter
	now := time.Now().UTC()
	for _, item := range snapshot.Runs {
		run := item.Run
		if strings.TrimSpace(run.ID) == "" {
			continue
		}
		events := append([]researchrun.Event(nil), item.Events...)
		for _, event := range events {
			if event.Sequence > maxSequence {
				maxSequence = event.Sequence
			}
		}
		done := researchRunHasTerminalEvent(events)
		if !done {
			maxSequence++
			run.Status = researchrun.StatusError
			run.CompletedAt = &now
			run.Summary = "联网研究已中断：服务重启后无法继续未完成的联网搜索。"
			events = append(events, researchrun.Event{ID: "evt-" + uuid.NewString(), RunID: run.ID, Type: "research.error", CreatedAt: now, Sequence: maxSequence, Payload: map[string]any{"error": "research interrupted by server restart", "reason": "server_restart", "summary": run.Summary, "stats": researchStatsPayload(run.Stats)}})
			done = true
		}
		state := &researchRunState{run: run, events: events, done: make(chan struct{})}
		if done {
			close(state.done)
		}
		store.runs[run.ID] = state
	}
	atomic.StoreUint64(&store.counter, maxSequence)
	_ = store.saveLocked()
	return store, nil
}

type researchRunStoreSnapshot struct {
	Counter uint64                       `json:"counter"`
	Runs    []persistentResearchRunState `json:"runs"`
}
type persistentResearchRunState struct {
	Run    researchrun.Run     `json:"run"`
	Events []researchrun.Event `json:"events"`
}

func (s *ResearchRunStore) Create(req researchrun.CreateRequest) researchrun.Run {
	now := time.Now().UTC()
	run := researchrun.Run{ID: "research-run-" + uuid.NewString(), SessionID: strings.TrimSpace(req.SessionID), MessageID: strings.TrimSpace(req.MessageID), Query: strings.TrimSpace(req.Query), Provider: strings.TrimSpace(req.Provider), Model: strings.TrimSpace(req.Model), Status: researchrun.StatusQueued, Mode: "network_research", StartedAt: now}
	state := &researchRunState{run: run, events: []researchrun.Event{}, done: make(chan struct{})}
	s.mu.Lock()
	s.runs[run.ID] = state
	_ = s.saveLocked()
	s.mu.Unlock()
	return run
}
func (s *ResearchRunStore) SetCancel(runID string, cancel context.CancelFunc) {
	state := s.state(runID)
	if state == nil {
		return
	}
	state.cancelMu.Lock()
	state.cancel = cancel
	state.cancelMu.Unlock()
}
func (s *ResearchRunStore) Cancel(runID string) bool {
	state := s.state(runID)
	if state == nil {
		return false
	}
	state.cancelMu.Lock()
	cancel := state.cancel
	state.cancelMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}
func (s *ResearchRunStore) Get(runID string) (researchrun.Run, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return researchrun.Run{}, false
	}
	return state.run, true
}
func (s *ResearchRunStore) Events(runID string) ([]researchrun.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	events := append([]researchrun.Event(nil), state.events...)
	return events, true
}
func (s *ResearchRunStore) Wait(runID string, after uint64, ctx context.Context) ([]researchrun.Event, bool) {
	state := s.state(runID)
	if state == nil {
		return nil, false
	}
	for {
		events, ok := s.EventsAfter(runID, after)
		if !ok {
			return nil, false
		}
		if len(events) > 0 {
			return events, true
		}
		select {
		case <-ctx.Done():
			return nil, true
		case <-state.done:
			events, ok := s.EventsAfter(runID, after)
			return events, ok
		case <-time.After(120 * time.Millisecond):
		}
	}
}
func (s *ResearchRunStore) EventsAfter(runID string, after uint64) ([]researchrun.Event, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	state, ok := s.runs[runID]
	if !ok {
		return nil, false
	}
	out := []researchrun.Event{}
	for _, event := range state.events {
		if event.Sequence > after {
			out = append(out, event)
		}
	}
	return out, true
}
func (s *ResearchRunStore) Append(runID, eventType string, payload map[string]any) researchrun.Event {
	event := researchrun.Event{ID: "evt-" + uuid.NewString(), RunID: runID, Type: eventType, CreatedAt: time.Now().UTC(), Sequence: atomic.AddUint64(&s.counter, 1), Payload: payload}
	s.mu.Lock()
	if state, ok := s.runs[runID]; ok {
		state.events = append(state.events, event)
		_ = s.saveLocked()
	}
	s.mu.Unlock()
	return event
}
func (s *ResearchRunStore) Update(runID string, update func(*researchrun.Run)) {
	s.mu.Lock()
	if state, ok := s.runs[runID]; ok {
		update(&state.run)
		_ = s.saveLocked()
	}
	s.mu.Unlock()
}
func (s *ResearchRunStore) Finish(runID string) {
	state := s.state(runID)
	if state == nil {
		return
	}
	select {
	case <-state.done:
	default:
		close(state.done)
	}
}
func (s *ResearchRunStore) state(runID string) *researchRunState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.runs[runID]
}
func (s *ResearchRunStore) saveLocked() error {
	if strings.TrimSpace(s.path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	snapshot := researchRunStoreSnapshot{Counter: atomic.LoadUint64(&s.counter), Runs: make([]persistentResearchRunState, 0, len(s.runs))}
	for _, state := range s.runs {
		snapshot.Runs = append(snapshot.Runs, persistentResearchRunState{Run: state.run, Events: append([]researchrun.Event(nil), state.events...)})
	}
	sort.SliceStable(snapshot.Runs, func(i, j int) bool {
		return snapshot.Runs[i].Run.StartedAt.After(snapshot.Runs[j].Run.StartedAt)
	})
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
func researchRunHasTerminalEvent(events []researchrun.Event) bool {
	for _, event := range events {
		if researchRunEventIsTerminal(event.Type) {
			return true
		}
	}
	return false
}
func researchRunEventIsTerminal(eventType string) bool {
	return eventType == "research.done" || eventType == "research.cancelled" || eventType == "research.error"
}
