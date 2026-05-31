package discussion

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type DiscussionStage string

const (
	StageDiscussion DiscussionStage = "discussion"
	StageSolution   DiscussionStage = "solution"
	StagePlan       DiscussionStage = "plan"
	StageDispatch   DiscussionStage = "dispatch"
)

type DiscussionStatus string

const (
	StatusIdle        DiscussionStatus = "idle"
	StatusRunning     DiscussionStatus = "running"
	StatusWaitingUser DiscussionStatus = "waiting_user"
	StatusFailed      DiscussionStatus = "failed"
	StatusCompleted   DiscussionStatus = "completed"
)

type MessageSenderType string

const (
	SenderUser   MessageSenderType = "user"
	SenderAgent  MessageSenderType = "agent"
	SenderSystem MessageSenderType = "system"
)

type ArtifactType string

const (
	ArtifactConsensus     ArtifactType = "consensus"
	ArtifactDivergence    ArtifactType = "divergence"
	ArtifactQuestions     ArtifactType = "questions"
	ArtifactWorkingNote   ArtifactType = "working_note"
	ArtifactSolutionDraft ArtifactType = "solution_draft"
	ArtifactPlanDraft     ArtifactType = "plan_draft"
	ArtifactDispatchDraft ArtifactType = "dispatch_draft"
)

type ArtifactStatus string

const (
	ArtifactDrafting ArtifactStatus = "drafting"
	ArtifactReady    ArtifactStatus = "ready"
	ArtifactFailed   ArtifactStatus = "failed"
)

type DiscussionSession struct {
	ID                  string               `json:"id"`
	Topic               string               `json:"topic"`
	PresetID            string               `json:"preset_id,omitempty"`
	Stage               DiscussionStage      `json:"stage"`
	Status              DiscussionStatus     `json:"status"`
	Participants        []Participant        `json:"participants"`
	Messages            []DiscussionMessage  `json:"messages"`
	Artifacts           []DiscussionArtifact `json:"artifacts"`
	SuggestedNextAction string               `json:"suggested_next_action,omitempty"`
	ActiveRunID         string               `json:"active_run_id,omitempty"`
	StreamURL           string               `json:"stream_url,omitempty"`
	MaxRounds           int                  `json:"max_rounds,omitempty"`
	ConsensusScore      float64              `json:"consensus_score,omitempty"`
	ConsensusReached    bool                 `json:"consensus_reached,omitempty"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
}

type DiscussionMessage struct {
	ID         string            `json:"id"`
	SenderType MessageSenderType `json:"sender_type"`
	SenderID   string            `json:"sender_id"`
	Content    string            `json:"content"`
	Round      int               `json:"round"`
	Stage      DiscussionStage   `json:"stage"`
	CreatedAt  time.Time         `json:"created_at"`
}

type DiscussionArtifact struct {
	ID               string          `json:"id"`
	Type             ArtifactType    `json:"type"`
	Stage            DiscussionStage `json:"stage"`
	Status           ArtifactStatus  `json:"status"`
	Version          int             `json:"version"`
	Content          string          `json:"content"`
	ContentJSON      map[string]any  `json:"content_json,omitempty"`
	SourceMessageIDs []string        `json:"source_message_ids"`
	Error            string          `json:"error,omitempty"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type DiscussionRunEvent struct {
	Type             string              `json:"type"`
	ID               string              `json:"id,omitempty"`
	RunID            string              `json:"run_id,omitempty"`
	Stage            DiscussionStage     `json:"stage,omitempty"`
	Status           DiscussionStatus    `json:"status,omitempty"`
	Message          *DiscussionMessage  `json:"message,omitempty"`
	Artifact         *DiscussionArtifact `json:"artifact,omitempty"`
	Classification   string              `json:"classification,omitempty"`
	SuggestedAction  string              `json:"suggested_action,omitempty"`
	ConsensusScore   float64             `json:"consensus_score,omitempty"`
	ConsensusReached bool                `json:"consensus_reached,omitempty"`
	Text             string              `json:"message_text,omitempty"`
}

type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]*DiscussionSession
	runs     map[string][]DiscussionRunEvent
	replays  map[string]StageActionReplay
	path     string
}

type StageActionReplay struct {
	RunID     string
	Stage     DiscussionStage
	Status    DiscussionStatus
	StreamURL string
}

func NewSessionStore() *SessionStore {
	return &SessionStore{
		sessions: map[string]*DiscussionSession{},
		runs:     map[string][]DiscussionRunEvent{},
		replays:  map[string]StageActionReplay{},
	}
}

func NewPersistentSessionStore(path string) (*SessionStore, error) {
	store := NewSessionStore()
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
	var snapshot sessionStoreSnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, err
	}
	for _, session := range snapshot.Sessions {
		cloned := cloneSession(session)
		repairSessionMessageIDs(&cloned)
		// A session persisted as "running" had an in-flight background run whose
		// goroutine did not survive the restart. Leaving it running would wedge
		// the session forever (every stage action except pause is rejected while
		// running). Reset it to waiting so the user can resume; the previously
		// persisted SuggestedNextAction still points at the right next step.
		if cloned.Status == StatusRunning {
			cloned.Status = StatusWaitingUser
			cloned.ActiveRunID = ""
		}
		store.sessions[cloned.ID] = &cloned
	}
	store.runs = map[string][]DiscussionRunEvent{}
	for key, events := range snapshot.Runs {
		store.runs[key] = cloneRunEvents(events)
	}
	store.replays = snapshot.Replays
	if store.replays == nil {
		store.replays = map[string]StageActionReplay{}
	}
	_ = store.saveLocked()
	return store, nil
}

func (s *SessionStore) Save(session DiscussionSession) DiscussionSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	session = cloneSession(session)
	s.sessions[session.ID] = &session
	_ = s.saveLocked()
	return cloneSession(session)
}

func (s *SessionStore) Get(id string) (DiscussionSession, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return DiscussionSession{}, false
	}
	return cloneSession(*session), true
}

func (s *SessionStore) Delete(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sessions[id]; !ok {
		return false
	}
	delete(s.sessions, id)
	prefix := id + "\x00"
	for key := range s.runs {
		if strings.HasPrefix(key, prefix) {
			delete(s.runs, key)
		}
	}
	for key := range s.replays {
		if strings.HasPrefix(key, prefix) {
			delete(s.replays, key)
		}
	}
	_ = s.saveLocked()
	return true
}

func (s *SessionStore) List() []DiscussionSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	sessions := make([]DiscussionSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, cloneSession(*session))
	}
	sort.SliceStable(sessions, func(i, j int) bool {
		left := sessions[i].UpdatedAt
		if left.IsZero() {
			left = sessions[i].CreatedAt
		}
		right := sessions[j].UpdatedAt
		if right.IsZero() {
			right = sessions[j].CreatedAt
		}
		if left.Equal(right) {
			return sessions[i].ID > sessions[j].ID
		}
		return left.After(right)
	})
	return sessions
}

func (s *SessionStore) Update(id string, fn func(*DiscussionSession) error) (DiscussionSession, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session, ok := s.sessions[id]
	if !ok {
		return DiscussionSession{}, fmt.Errorf("discussion session not found: %s", id)
	}
	if err := fn(session); err != nil {
		return DiscussionSession{}, err
	}
	session.UpdatedAt = time.Now().UTC()
	_ = s.saveLocked()
	return cloneSession(*session), nil
}

func (s *SessionStore) SaveRun(sessionID, runID string, events []DiscussionRunEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := runKey(sessionID, runID)
	s.runs[key] = cloneRunEvents(events)
	_ = s.saveLocked()
}

func (s *SessionStore) AppendRunEvent(sessionID, runID string, event DiscussionRunEvent) {
	s.appendRunEvent(sessionID, runID, event, true)
}

// AppendRunEventTransient appends a run event that is kept in memory (so live
// stream consumers still see it) but is NOT persisted to disk. This is used for
// high-frequency events such as per-token message_delta, which otherwise force
// a full-store rewrite per token and cause O(n²) write amplification.
func (s *SessionStore) AppendRunEventTransient(sessionID, runID string, event DiscussionRunEvent) {
	s.appendRunEvent(sessionID, runID, event, false)
}

func (s *SessionStore) appendRunEvent(sessionID, runID string, event DiscussionRunEvent, persist bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := runKey(sessionID, runID)
	s.runs[key] = append(s.runs[key], cloneRunEvents([]DiscussionRunEvent{event})[0])
	if persist {
		_ = s.saveLocked()
	}
}

func (s *SessionStore) GetRun(sessionID, runID string) []DiscussionRunEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneRunEvents(s.runs[runKey(sessionID, runID)])
}

func (s *SessionStore) SaveReplay(sessionID, action, clientRequestID string, replay StageActionReplay) {
	if strings.TrimSpace(clientRequestID) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replays[replayKey(sessionID, action, clientRequestID)] = replay
	_ = s.saveLocked()
}

func (s *SessionStore) GetReplay(sessionID, action, clientRequestID string) (StageActionReplay, bool) {
	if strings.TrimSpace(clientRequestID) == "" {
		return StageActionReplay{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	replay, ok := s.replays[replayKey(sessionID, action, clientRequestID)]
	return replay, ok
}

func cloneSession(session DiscussionSession) DiscussionSession {
	session.Participants = append([]Participant(nil), session.Participants...)
	session.Messages = append([]DiscussionMessage{}, session.Messages...)
	session.Artifacts = append([]DiscussionArtifact{}, session.Artifacts...)
	for i := range session.Artifacts {
		session.Artifacts[i].SourceMessageIDs = cloneStringSlice(session.Artifacts[i].SourceMessageIDs)
		session.Artifacts[i].ContentJSON = cloneMap(session.Artifacts[i].ContentJSON)
	}
	return session
}

func repairSessionMessageIDs(session *DiscussionSession) {
	if session == nil || len(session.Messages) == 0 {
		return
	}
	seen := map[string]bool{}
	messageIDsByOriginal := map[string][]string{}
	nextCandidate := 1
	uniqueID := func(preferred int) string {
		if preferred > nextCandidate {
			nextCandidate = preferred
		}
		for {
			id := fmt.Sprintf("%s-msg-%d", session.ID, nextCandidate)
			nextCandidate++
			if !seen[id] {
				return id
			}
		}
	}
	for index := range session.Messages {
		originalID := session.Messages[index].ID
		if strings.TrimSpace(originalID) == "" || seen[originalID] {
			session.Messages[index].ID = uniqueID(index + 1)
		}
		seen[session.Messages[index].ID] = true
		if strings.TrimSpace(originalID) != "" {
			messageIDsByOriginal[originalID] = append(messageIDsByOriginal[originalID], session.Messages[index].ID)
		}
	}
	for artifactIndex := range session.Artifacts {
		usedRewrite := map[string]int{}
		for sourceIndex, sourceID := range session.Artifacts[artifactIndex].SourceMessageIDs {
			candidates := messageIDsByOriginal[sourceID]
			if len(candidates) == 0 {
				continue
			}
			used := usedRewrite[sourceID]
			if used < len(candidates) {
				session.Artifacts[artifactIndex].SourceMessageIDs[sourceIndex] = candidates[used]
				usedRewrite[sourceID] = used + 1
			}
		}
	}
}

func cloneRunEvents(events []DiscussionRunEvent) []DiscussionRunEvent {
	cloned := append([]DiscussionRunEvent(nil), events...)
	for i := range cloned {
		if cloned[i].Message != nil {
			message := *cloned[i].Message
			cloned[i].Message = &message
		}
		if cloned[i].Artifact != nil {
			artifact := *cloned[i].Artifact
			artifact.SourceMessageIDs = cloneStringSlice(artifact.SourceMessageIDs)
			artifact.ContentJSON = cloneMap(artifact.ContentJSON)
			cloned[i].Artifact = &artifact
		}
	}
	return cloned
}

func cloneStringSlice(values []string) []string {
	cloned := make([]string, len(values))
	copy(cloned, values)
	return cloned
}

type sessionStoreSnapshot struct {
	Sessions []DiscussionSession             `json:"sessions"`
	Runs     map[string][]DiscussionRunEvent `json:"runs"`
	Replays  map[string]StageActionReplay    `json:"replays"`
}

func (s *SessionStore) saveLocked() error {
	if strings.TrimSpace(s.path) == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	sessions := make([]DiscussionSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		sessions = append(sessions, cloneSession(*session))
	}
	snapshot := sessionStoreSnapshot{
		Sessions: sessions,
		Runs:     map[string][]DiscussionRunEvent{},
		Replays:  map[string]StageActionReplay{},
	}
	for key, events := range s.runs {
		snapshot.Runs[key] = cloneRunEvents(events)
	}
	for key, replay := range s.replays {
		snapshot.Replays[key] = replay
	}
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

func cloneMap(value map[string]any) map[string]any {
	if value == nil {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	var cloned map[string]any
	if err := json.Unmarshal(data, &cloned); err != nil {
		return nil
	}
	return cloned
}

func runKey(sessionID, runID string) string {
	return sessionID + "\x00" + runID
}

func replayKey(sessionID, action, clientRequestID string) string {
	return sessionID + "\x00" + action + "\x00" + clientRequestID
}
