package agenthost

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"
)

// maxHeadlessMessages bounds the per-session structured history so long sessions
// do not grow without bound.
const maxHeadlessMessages = 2000

// startHeadless creates a structured (JSON) session and runs its first turn. One
// OS process is spawned per turn; follow-up turns resume via the provider
// session id captured from the stream.
func (m *Manager) startHeadless(req StartRequest) (SessionSnapshot, error) {
	executor := strings.TrimSpace(req.Executor)
	if executor == "" {
		executor = "codex"
	}
	if _, ok := ParserFor(executor); !ok {
		return SessionSnapshot{}, fmt.Errorf("executor %q has no headless parser", executor)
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
	prompt := strings.TrimSpace(req.Prompt)

	now := time.Now()
	session := &Session{
		id:           uuid.NewString(),
		executor:     executor,
		mode:         ModeHeadless,
		workdir:      workdir,
		status:       StatusRunning,
		startedAt:    now,
		lastActivity: now,
	}

	m.mu.Lock()
	m.sessions[session.id] = session
	m.mu.Unlock()

	// When an initial prompt is provided the first turn starts immediately, so
	// mark the turn active before emitting agent.started — its snapshot then
	// carries Processing=true and the thinking indicator shows from the start.
	if prompt != "" {
		session.turnActive = true
	}

	m.emit(Event{Type: EventStarted, SessionID: session.id, Session: session.Snapshot(), Timestamp: time.Now()})

	// With no initial prompt the session is created idle; the first user message
	// drives the first turn. This mirrors terminal sessions, which also start
	// without requiring a prompt.
	if prompt == "" {
		return session.Snapshot(), nil
	}

	// Record the user's prompt as the first message in the transcript.
	m.appendMessage(session, Message{Kind: MessageText, Role: "user", Text: prompt, Timestamp: now})

	go m.runHeadlessTurn(session, prompt)
	return session.Snapshot(), nil
}

// headlessInput runs another turn on an existing headless session, resuming the
// underlying provider conversation.
func (m *Manager) headlessInput(session *Session, text string) error {
	session.mu.Lock()
	if session.turnActive {
		session.mu.Unlock()
		return fmt.Errorf("agent session %q is still processing the previous turn", session.id)
	}
	if session.status == StatusCompleted || session.status == StatusFailed || session.status == StatusCancelled {
		// Re-open an ended session for a follow-up turn.
		session.status = StatusRunning
		session.endedAt = nil
		session.errText = ""
	}
	// Mark the turn active now, before emitting the input event, so that event's
	// snapshot already reports Processing=true and the "thinking" indicator shows
	// immediately — not only once the first reply message arrives.
	session.turnActive = true
	session.mu.Unlock()

	m.appendMessage(session, Message{Kind: MessageText, Role: "user", Text: text, Timestamp: time.Now()})
	m.emit(Event{Type: EventInput, SessionID: session.id, Input: text, Session: session.snapshotMeta(), Timestamp: time.Now()})

	go m.runHeadlessTurn(session, text)
	return nil
}

// runHeadlessTurn spawns one CLI process, streams its JSON output through the
// parser, emits structured message events, and records the provider session id
// for the next turn.
func (m *Manager) runHeadlessTurn(session *Session, prompt string) {
	session.mu.Lock()
	session.turnActive = true
	resume := session.providerSessionID
	executor := session.executor
	workdir := session.workdir
	ctx, cancel := context.WithCancel(context.Background())
	session.cancel = cancel
	session.mu.Unlock()

	defer func() {
		session.mu.Lock()
		session.turnActive = false
		session.cancel = nil
		session.mu.Unlock()
		cancel()
	}()

	parser, _ := ParserFor(executor)
	name, args := m.headlessCommand(executor, prompt, resume)
	if name == "" {
		m.failHeadless(session, fmt.Sprintf("no headless command for executor %q", executor))
		return
	}

	cmd := exec.CommandContext(ctx, name, args...)
	if workdir != "" {
		cmd.Dir = workdir
	}
	cmd.Env = append(os.Environ(), "TERM=dumb")

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.failHeadless(session, err.Error())
		return
	}
	cmd.Stderr = cmd.Stdout // fold stderr into the stream; parsers skip non-JSON

	if err := cmd.Start(); err != nil {
		m.failHeadless(session, err.Error())
		return
	}
	session.mu.Lock()
	if cmd.Process != nil {
		session.pid = cmd.Process.Pid
	}
	session.mu.Unlock()

	m.scanHeadlessOutput(session, executor, parser, stdout)

	waitErr := cmd.Wait()
	m.finishHeadlessTurn(session, waitErr)
}

// headlessCommand returns the binary and args for one turn, honoring a test
// override when configured.
func (m *Manager) headlessCommand(executor, prompt, resume string) (string, []string) {
	if m.headlessBuild != nil {
		spec, _ := m.headlessBuild(executor, prompt, resume)
		return spec.Name, spec.Args
	}
	spec, _ := buildHeadlessCommand(executor, prompt, resume)
	return spec.name, spec.args
}

// scanHeadlessOutput reads JSONL lines, captures the session id, parses each
// line into normalized messages, and emits them.
func (m *Manager) scanHeadlessOutput(session *Session, executor string, parser StreamParser, stdout io.Reader) {
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for scanner.Scan() {
		line := scanner.Bytes()
		if id := sessionIDFromLine(executor, line); id != "" {
			session.mu.Lock()
			if session.providerSessionID == "" {
				session.providerSessionID = id
			}
			session.mu.Unlock()
		}
		msgs, _ := parser.ParseLine(line)
		for _, msg := range msgs {
			// Clamp once so the retained message and the emitted delta match and
			// neither carries a huge tool body.
			msg = clampMessageBody(msg)
			m.appendMessageRaw(session, msg)
			msgCopy := msg
			m.emit(Event{Type: EventMessage, SessionID: session.id, Message: &msgCopy, Session: session.snapshotMeta(), Timestamp: time.Now()})
		}
	}
}
