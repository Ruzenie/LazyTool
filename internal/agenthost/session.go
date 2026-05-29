package agenthost

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	// maxTranscriptBytes caps the in-memory transcript so long-running sessions
	// do not grow without bound. Only the most recent bytes are retained.
	maxTranscriptBytes = 256 * 1024
	// outputFlushInterval coalesces high-frequency PTY output (TUI spinners,
	// progress bars) into at most one event per interval.
	outputFlushInterval = 40 * time.Millisecond

	// defaultPTYRows/Cols define the terminal size the agent CLI renders into.
	// These MUST stay in sync with the frontend TerminalScreenRenderer grid
	// (rowCount=80, columnCount=160) or the TUI will render misaligned.
	defaultPTYRows = 80
	defaultPTYCols = 160
)

type SessionStatus string

const (
	StatusStarting  SessionStatus = "starting"
	StatusRunning   SessionStatus = "running"
	StatusCompleted SessionStatus = "completed"
	StatusFailed    SessionStatus = "failed"
	StatusCancelled SessionStatus = "cancelled"
)

// SessionMode selects how a session communicates with the underlying CLI.
type SessionMode string

const (
	// ModeTerminal runs the CLI in a PTY and streams raw terminal bytes (the
	// original interactive behavior).
	ModeTerminal SessionMode = "terminal"
	// ModeHeadless runs the CLI in structured JSON mode, one process per turn,
	// and emits normalized chat/tool messages.
	ModeHeadless SessionMode = "headless"
)

const (
	EventStarted      = "agent.started"
	EventOutput       = "agent.output"
	EventInput        = "agent.input"
	EventWaitingInput = "agent.waiting_input"
	EventCompleted    = "agent.completed"
	EventFailed       = "agent.failed"
	EventCancelled    = "agent.cancelled"
	// EventMessage carries one normalized structured message (headless mode).
	EventMessage = "agent.message"
)

type StartRequest struct {
	Executor string
	Workdir  string
	Prompt   string
	// Mode selects terminal (PTY) or headless (structured JSON). Empty defaults
	// to terminal for backward compatibility.
	Mode SessionMode
}

type CommandSpec struct {
	Name string
	Args []string
}

type CommandResolver func(StartRequest) (CommandSpec, error)

type Event struct {
	Type      string          `json:"type"`
	SessionID string          `json:"session_id"`
	Chunk     string          `json:"chunk,omitempty"`
	Input     string          `json:"input,omitempty"`
	Message   *Message        `json:"message,omitempty"`
	Session   SessionSnapshot `json:"session"`
	Timestamp time.Time       `json:"timestamp"`
}

type SessionSnapshot struct {
	ID           string        `json:"id"`
	Executor     string        `json:"executor"`
	Mode         SessionMode   `json:"mode"`
	Workdir      string        `json:"workdir"`
	Status       SessionStatus `json:"status"`
	PID          int           `json:"pid"`
	Transcript   string        `json:"transcript"`
	Messages     []Message     `json:"messages,omitempty"`
	Error        string        `json:"error,omitempty"`
	WaitingInput bool          `json:"waiting_input"`
	// Processing is true while a headless turn's process is running, so the UI
	// can show a "thinking" indicator between the user's message and the reply.
	Processing   bool       `json:"processing"`
	LastPrompt   string     `json:"last_prompt,omitempty"`
	StartedAt    time.Time  `json:"started_at"`
	LastActivity time.Time  `json:"last_activity"`
	EndedAt      *time.Time `json:"ended_at,omitempty"`
}

type Options struct {
	Resolver CommandResolver
	OnEvent  func(Event)
	// HeadlessCommandBuilder overrides how headless turns are launched. Used in
	// tests to substitute a fake CLI. When nil, buildHeadlessCommand is used.
	HeadlessCommandBuilder func(executor, prompt, resume string) (CommandSpec, string)
}

type Manager struct {
	mu            sync.RWMutex
	sessions      map[string]*Session
	resolver      CommandResolver
	onEvent       func(Event)
	headlessBuild func(executor, prompt, resume string) (CommandSpec, string)
}

func NewManager(options Options) *Manager {
	resolver := options.Resolver
	if resolver == nil {
		resolver = DefaultCommandResolver
	}
	return &Manager{
		sessions:      make(map[string]*Session),
		resolver:      resolver,
		onEvent:       options.OnEvent,
		headlessBuild: options.HeadlessCommandBuilder,
	}
}

func DefaultCommandResolver(req StartRequest) (CommandSpec, error) {
	executor := strings.TrimSpace(req.Executor)
	if executor == "" {
		executor = "codex"
	}
	switch executor {
	case "codex":
		return CommandSpec{Name: "codex"}, nil
	case "claude", "claude-code":
		return CommandSpec{Name: "claude"}, nil
	case "opencode":
		return CommandSpec{Name: "opencode"}, nil
	default:
		return CommandSpec{}, fmt.Errorf("unsupported hosted agent executor %q", executor)
	}
}

func (m *Manager) Start(req StartRequest) (SessionSnapshot, error) {
	if m == nil {
		return SessionSnapshot{}, errors.New("agent session manager is not configured")
	}
	if req.Mode == ModeHeadless {
		return m.startHeadless(req)
	}
	spec, err := m.resolver(req)
	if err != nil {
		return SessionSnapshot{}, err
	}
	if strings.TrimSpace(spec.Name) == "" {
		return SessionSnapshot{}, errors.New("agent command is empty")
	}
	workdir := strings.TrimSpace(req.Workdir)
	if workdir != "" {
		if info, statErr := os.Stat(workdir); statErr != nil || !info.IsDir() {
			if statErr != nil {
				return SessionSnapshot{}, fmt.Errorf("invalid workdir: %w", statErr)
			}
			return SessionSnapshot{}, fmt.Errorf("invalid workdir %q: not a directory", workdir)
		}
	}

	executor := strings.TrimSpace(req.Executor)
	if executor == "" {
		executor = "codex"
	}
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, spec.Name, spec.Args...)
	if workdir != "" {
		cmd.Dir = workdir
	}
	cmd.Env = os.Environ()
	cmd.Env = append(cmd.Env, "TERM=xterm-256color")

	now := time.Now()
	session := &Session{
		id:           uuid.NewString(),
		executor:     executor,
		workdir:      workdir,
		status:       StatusStarting,
		startedAt:    now,
		lastActivity: now,
		cancel:       cancel,
		cmd:          cmd,
	}

	handle, err := startAttachedProcess(cmd)
	if err != nil {
		cancel()
		return SessionSnapshot{}, err
	}
	session.input = handle.input
	session.output = handle.output
	session.cleanup = handle.cleanup
	if cmd.Process != nil {
		session.pid = cmd.Process.Pid
	}
	session.setStatus(StatusRunning, "")

	m.mu.Lock()
	m.sessions[session.id] = session
	m.mu.Unlock()

	m.emit(Event{Type: EventStarted, SessionID: session.id, Session: session.Snapshot(), Timestamp: time.Now()})

	go m.readLoop(session)
	go m.waitLoop(session)

	// Defer the initial prompt: the TUI is still initializing and would drop
	// input sent now. readLoop injects it once the prompt line appears.
	if prompt := strings.TrimRight(req.Prompt, "\r\n"); strings.TrimSpace(prompt) != "" {
		session.mu.Lock()
		session.pendingPrompt = prompt
		session.mu.Unlock()
	}

	return session.Snapshot(), nil
}

func (m *Manager) List() []SessionSnapshot {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	items := make([]SessionSnapshot, 0, len(m.sessions))
	for _, session := range m.sessions {
		items = append(items, session.Snapshot())
	}
	return items
}

func (m *Manager) Get(id string) (SessionSnapshot, bool) {
	session, ok := m.getSession(id)
	if !ok {
		return SessionSnapshot{}, false
	}
	return session.Snapshot(), true
}

func (m *Manager) Input(id, text string) error {
	session, ok := m.getSession(id)
	if !ok {
		return fmt.Errorf("agent session %q not found", id)
	}
	session.mu.RLock()
	mode := session.mode
	session.mu.RUnlock()
	if mode == ModeHeadless {
		return m.headlessInput(session, text)
	}
	session.mu.Lock()
	if session.status != StatusRunning {
		session.mu.Unlock()
		return fmt.Errorf("agent session %q is not running", id)
	}
	input := session.input
	session.lastActivity = time.Now()
	session.mu.Unlock()

	if input == nil {
		return fmt.Errorf("agent session %q has no input stream", id)
	}
	if _, err := io.WriteString(input, text); err != nil {
		return err
	}
	session.clearWaitingInput()
	m.emit(Event{Type: EventInput, SessionID: id, Input: text, Session: session.snapshotMeta(), Timestamp: time.Now()})
	return nil
}

func (m *Manager) Stop(id string) error {
	session, ok := m.getSession(id)
	if !ok {
		return fmt.Errorf("agent session %q not found", id)
	}
	session.mu.Lock()
	if session.status != StatusRunning && session.status != StatusStarting {
		session.mu.Unlock()
		return nil
	}
	session.stopRequested = true
	cancel := session.cancel
	var process *os.Process
	if session.cmd != nil {
		process = session.cmd.Process
	}
	headlessIdle := session.mode == ModeHeadless && !session.turnActive
	session.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if process != nil {
		_ = process.Kill()
	}
	// A headless session with no turn in flight has no process to wait on, so
	// settle its status directly.
	if headlessIdle {
		session.setStatus(StatusCancelled, "")
		m.emit(Event{Type: EventCancelled, SessionID: id, Session: session.Snapshot(), Timestamp: time.Now()})
	}
	return nil
}

func (m *Manager) StopAll() int {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	ids := make([]string, 0, len(m.sessions))
	for id, session := range m.sessions {
		snapshot := session.Snapshot()
		if snapshot.Status == StatusRunning || snapshot.Status == StatusStarting {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()
	for _, id := range ids {
		_ = m.Stop(id)
	}
	return len(ids)
}

func (m *Manager) Remove(id string) error {
	session, ok := m.getSession(id)
	if !ok {
		return fmt.Errorf("agent session %q not found", id)
	}
	snapshot := session.Snapshot()
	if snapshot.Status == StatusRunning || snapshot.Status == StatusStarting {
		return fmt.Errorf("agent session %q is still running", id)
	}
	m.mu.Lock()
	delete(m.sessions, id)
	m.mu.Unlock()
	return nil
}

func (m *Manager) ClearEnded() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	removed := 0
	for id, session := range m.sessions {
		snapshot := session.Snapshot()
		if snapshot.Status == StatusCompleted || snapshot.Status == StatusFailed || snapshot.Status == StatusCancelled {
			delete(m.sessions, id)
			removed++
		}
	}
	return removed
}

func (m *Manager) readLoop(session *Session) {
	buffer := make([]byte, 4096)
	var pendingMu sync.Mutex
	var pending strings.Builder
	flushDone := make(chan struct{})
	ticker := time.NewTicker(outputFlushInterval)

	flush := func() {
		pendingMu.Lock()
		if pending.Len() == 0 {
			pendingMu.Unlock()
			return
		}
		chunk := pending.String()
		pending.Reset()
		pendingMu.Unlock()

		// Output events carry only the delta plus a lightweight snapshot (no
		// transcript); clients accumulate the transcript from deltas. This keeps
		// per-chunk work O(delta) instead of O(total transcript).
		m.emit(Event{Type: EventOutput, SessionID: session.id, Chunk: chunk, Session: session.snapshotMeta(), Timestamp: time.Now()})
		m.maybeInjectPendingPrompt(session)
		if prompt, ok := detectWaitingInput(session.transcriptString(), chunk); ok {
			session.setWaitingInput(prompt)
			m.emit(Event{Type: EventWaitingInput, SessionID: session.id, Chunk: prompt, Session: session.snapshotMeta(), Timestamp: time.Now()})
		}
	}

	go func() {
		for {
			select {
			case <-ticker.C:
				flush()
			case <-flushDone:
				ticker.Stop()
				flush()
				return
			}
		}
	}()

	for {
		n, err := session.output.Read(buffer)
		if n > 0 {
			chunk := string(buffer[:n])
			session.appendTranscript(chunk)
			pendingMu.Lock()
			pending.WriteString(chunk)
			pendingMu.Unlock()
		}
		if err != nil {
			close(flushDone)
			return
		}
	}
}

// maybeInjectPendingPrompt sends the deferred initial prompt once the CLI's TUI
// is ready to accept it. Readiness is detected by the prompt-line marker the
// agent CLIs draw ("›"); injecting before this drops the input into an
// initializing screen. Sends exactly once.
func (m *Manager) maybeInjectPendingPrompt(session *Session) {
	session.mu.Lock()
	if session.promptSent || session.pendingPrompt == "" {
		session.mu.Unlock()
		return
	}
	prompt := session.pendingPrompt
	session.mu.Unlock()

	if !strings.Contains(session.transcriptString(), "›") {
		return
	}

	session.mu.Lock()
	if session.promptSent {
		session.mu.Unlock()
		return
	}
	session.promptSent = true
	session.pendingPrompt = ""
	session.mu.Unlock()

	_ = m.Input(session.id, prompt+"\r")
}

func (m *Manager) waitLoop(session *Session) {
	err := session.cmd.Wait()
	if session.cleanup != nil {
		_ = session.cleanup()
	}

	session.mu.Lock()
	stopRequested := session.stopRequested
	session.mu.Unlock()

	status := StatusCompleted
	errText := ""
	eventType := EventCompleted
	if stopRequested {
		status = StatusCancelled
		eventType = EventCancelled
	} else if err != nil {
		status = StatusFailed
		eventType = EventFailed
		errText = err.Error()
	}
	session.setStatus(status, errText)
	m.emit(Event{Type: eventType, SessionID: session.id, Session: session.Snapshot(), Timestamp: time.Now()})
}

func (m *Manager) getSession(id string) (*Session, bool) {
	if m == nil {
		return nil, false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, ok := m.sessions[id]
	return session, ok
}

func (m *Manager) emit(event Event) {
	if m != nil && m.onEvent != nil {
		m.onEvent(event)
	}
}

type Session struct {
	mu            sync.RWMutex
	id            string
	executor      string
	mode          SessionMode
	workdir       string
	status        SessionStatus
	pid           int
	transcript    []byte
	truncated     bool
	errText       string
	startedAt     time.Time
	lastActivity  time.Time
	endedAt       *time.Time
	stopRequested bool
	waitingInput  bool
	lastPrompt    string

	// Terminal-mode deferred prompt: the initial prompt is held until the CLI's
	// TUI signals it is ready to accept input, then sent exactly once.
	pendingPrompt string
	promptSent    bool

	// Headless-mode state.
	messages          []Message
	providerSessionID string
	turnActive        bool

	cmd     *exec.Cmd
	cancel  context.CancelFunc
	input   io.WriteCloser
	output  io.Reader
	cleanup func() error
}

func (s *Session) Snapshot() SessionSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked(true)
}

// snapshotMeta returns a snapshot without the transcript body. Output events use
// it so each delta does not copy and serialize the entire history.
func (s *Session) snapshotMeta() SessionSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked(false)
}

func (s *Session) snapshotLocked(includeTranscript bool) SessionSnapshot {
	snapshot := SessionSnapshot{
		ID:           s.id,
		Executor:     s.executor,
		Mode:         s.mode,
		Workdir:      s.workdir,
		Status:       s.status,
		PID:          s.pid,
		Error:        s.errText,
		WaitingInput: s.waitingInput,
		Processing:   s.turnActive,
		LastPrompt:   s.lastPrompt,
		StartedAt:    s.startedAt,
		LastActivity: s.lastActivity,
		EndedAt:      s.endedAt,
	}
	if includeTranscript {
		snapshot.Transcript = string(s.transcript)
		if len(s.messages) > 0 {
			snapshot.Messages = append([]Message(nil), s.messages...)
		}
	}
	return snapshot
}

func (s *Session) transcriptString() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return string(s.transcript)
}

func (s *Session) appendTranscript(chunk string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.transcript = append(s.transcript, chunk...)
	if len(s.transcript) > maxTranscriptBytes {
		// Drop the oldest bytes, then re-align to a valid UTF-8 boundary so the
		// retained head does not start mid-rune.
		overflow := len(s.transcript) - maxTranscriptBytes
		s.transcript = s.transcript[overflow:]
		for len(s.transcript) > 0 && !utf8.RuneStart(s.transcript[0]) {
			s.transcript = s.transcript[1:]
		}
		s.truncated = true
	}
	s.lastActivity = time.Now()
}

func (s *Session) setWaitingInput(prompt string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waitingInput = true
	s.lastPrompt = prompt
	s.lastActivity = time.Now()
}

func (s *Session) clearWaitingInput() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.waitingInput = false
	s.lastPrompt = ""
	s.lastActivity = time.Now()
}

func (s *Session) setStatus(status SessionStatus, errText string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	s.errText = errText
	s.lastActivity = time.Now()
	if status == StatusCompleted || status == StatusFailed || status == StatusCancelled {
		now := time.Now()
		s.endedAt = &now
		s.waitingInput = false
		s.lastPrompt = ""
	}
}

type processHandle struct {
	input   io.WriteCloser
	output  io.Reader
	cleanup func() error
}

func detectWaitingInput(transcript, chunk string) (string, bool) {
	window := transcript
	if window == "" {
		window = chunk
	}
	if len(window) > 6000 {
		window = window[len(window)-6000:]
	}
	cleanWindow := readablePromptWindow(window)
	lower := strings.ToLower(cleanWindow + "\n" + stripTerminalControlSequences(chunk))
	patterns := []string{
		"(y/n)",
		"[y/n]",
		"yes/no",
		"approve",
		"approval",
		"allow",
		"deny",
		"permission",
		"permissions",
		"run command",
		"execute command",
		"proceed?",
		"continue?",
		"are you sure",
		"do you want to",
		"press enter",
		"waiting for",
		"需要确认",
		"是否继续",
		"是否执行",
		"请确认",
		"确认",
	}
	for _, pattern := range patterns {
		if strings.Contains(lower, pattern) {
			return trimPrompt(cleanWindow, chunk), true
		}
	}
	return "", false
}

func trimPrompt(transcript, chunk string) string {
	prompt := strings.TrimSpace(transcript)
	if prompt == "" {
		prompt = strings.TrimSpace(stripTerminalControlSequences(chunk))
	}
	if len(prompt) > 1800 {
		prompt = prompt[len(prompt)-1800:]
	}
	return strings.TrimSpace(prompt)
}

func readablePromptWindow(text string) string {
	clean := stripTerminalControlSequences(text)
	clean = strings.ReplaceAll(clean, "\r\n", "\n")
	clean = strings.ReplaceAll(clean, "\r", "\n")
	rawLines := strings.Split(clean, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len(line) > 260 {
			line = line[:260] + "…"
		}
		lines = append(lines, line)
	}
	if len(lines) > 18 {
		lines = lines[len(lines)-18:]
	}
	return strings.Join(lines, "\n")
}

func stripTerminalControlSequences(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] == 0x1b {
			i = skipEscapeSequence(text, i)
			continue
		}
		if text[i] == 0x9b {
			i = skipCSISequence(text, i+1)
			continue
		}
		if text[i] < 0x20 && text[i] != '\n' && text[i] != '\r' && text[i] != '\t' {
			continue
		}
		out.WriteByte(text[i])
	}
	return out.String()
}

func skipEscapeSequence(text string, start int) int {
	next := start + 1
	if next >= len(text) {
		return len(text) - 1
	}
	switch text[next] {
	case '[':
		return skipCSISequence(text, next+1)
	case ']':
		for i := next + 1; i < len(text); i++ {
			if text[i] == 0x07 {
				return i
			}
			if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
				return i + 1
			}
		}
		return len(text) - 1
	case '(', ')', '*', '+', '-', '.', '/':
		if next+1 < len(text) {
			return next + 1
		}
		return next
	default:
		return next
	}
}

func skipCSISequence(text string, start int) int {
	for i := start; i < len(text); i++ {
		if text[i] >= 0x40 && text[i] <= 0x7e {
			return i
		}
	}
	return len(text) - 1
}
