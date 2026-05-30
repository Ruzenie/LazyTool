package discussion

import (
	"fmt"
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
	SourceMessageIDs []string        `json:"source_message_ids"`
	Error            string          `json:"error,omitempty"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type DiscussionRunEvent struct {
	Type            string              `json:"type"`
	ID              string              `json:"id,omitempty"`
	RunID           string              `json:"run_id,omitempty"`
	Stage           DiscussionStage     `json:"stage,omitempty"`
	Status          DiscussionStatus    `json:"status,omitempty"`
	Message         *DiscussionMessage  `json:"message,omitempty"`
	Artifact        *DiscussionArtifact `json:"artifact,omitempty"`
	Classification  string              `json:"classification,omitempty"`
	SuggestedAction string              `json:"suggested_action,omitempty"`
	Text            string              `json:"message_text,omitempty"`
}

type SessionStore struct {
	mu       sync.Mutex
	sessions map[string]*DiscussionSession
	runs     map[string][]DiscussionRunEvent
	replays  map[string]StageActionReplay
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

func (s *SessionStore) Save(session DiscussionSession) DiscussionSession {
	s.mu.Lock()
	defer s.mu.Unlock()
	session = cloneSession(session)
	s.sessions[session.ID] = &session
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
	return cloneSession(*session), nil
}

func (s *SessionStore) SaveRun(sessionID, runID string, events []DiscussionRunEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := runKey(sessionID, runID)
	s.runs[key] = cloneRunEvents(events)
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
	session.Messages = append([]DiscussionMessage(nil), session.Messages...)
	session.Artifacts = append([]DiscussionArtifact(nil), session.Artifacts...)
	for i := range session.Artifacts {
		session.Artifacts[i].SourceMessageIDs = append([]string(nil), session.Artifacts[i].SourceMessageIDs...)
	}
	return session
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
			artifact.SourceMessageIDs = append([]string(nil), artifact.SourceMessageIDs...)
			cloned[i].Artifact = &artifact
		}
	}
	return cloned
}

func runKey(sessionID, runID string) string {
	return sessionID + "\x00" + runID
}

func replayKey(sessionID, action, clientRequestID string) string {
	return sessionID + "\x00" + action + "\x00" + clientRequestID
}
