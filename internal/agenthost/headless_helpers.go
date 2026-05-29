package agenthost

import "time"

func (m *Manager) appendMessage(session *Session, msg Message) {
	if msg.Timestamp.IsZero() {
		msg.Timestamp = time.Now()
	}
	session.mu.Lock()
	session.messages = append(session.messages, msg)
	if len(session.messages) > maxHeadlessMessages {
		drop := len(session.messages) - maxHeadlessMessages
		session.messages = append([]Message(nil), session.messages[drop:]...)
	}
	session.lastActivity = time.Now()
	session.mu.Unlock()
}

// finishHeadlessTurn settles status after a turn's process exits. A stopped
// session goes to cancelled; a non-zero exit with no prior error goes to failed;
// otherwise the session becomes completed (and can still accept a new turn).
func (m *Manager) finishHeadlessTurn(session *Session, waitErr error) {
	session.mu.Lock()
	stopRequested := session.stopRequested
	// Clear the in-flight flag before emitting the terminal event so the
	// snapshot reports Processing=false (the defer in runHeadlessTurn also
	// clears it, but that runs after this event is sent).
	session.turnActive = false
	session.mu.Unlock()

	status := StatusCompleted
	eventType := EventCompleted
	errText := ""
	if stopRequested {
		status = StatusCancelled
		eventType = EventCancelled
	} else if waitErr != nil {
		// A non-zero exit is reported, but the structured error message (if any)
		// has already been emitted as a MessageError.
		status = StatusFailed
		eventType = EventFailed
		errText = waitErr.Error()
	}
	session.setStatus(status, errText)
	m.emit(Event{Type: eventType, SessionID: session.id, Session: session.Snapshot(), Timestamp: time.Now()})
}

func (m *Manager) failHeadless(session *Session, message string) {
	session.mu.Lock()
	session.turnActive = false
	session.mu.Unlock()
	m.appendMessage(session, Message{Kind: MessageError, IsError: true, Text: message, Timestamp: time.Now()})
	msg := Message{Kind: MessageError, IsError: true, Text: message, Timestamp: time.Now()}
	m.emit(Event{Type: EventMessage, SessionID: session.id, Message: &msg, Session: session.snapshotMeta(), Timestamp: time.Now()})
	session.setStatus(StatusFailed, message)
	m.emit(Event{Type: EventFailed, SessionID: session.id, Session: session.Snapshot(), Timestamp: time.Now()})
}
