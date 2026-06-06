package api

import (
	"fmt"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

func (s *Server) ListAgentSessionSnapshots() ([]agenthost.SessionSnapshot, error) {
	if s.agentSessions == nil {
		return nil, errString("agent session manager is not configured")
	}
	return s.agentSessions.List(), nil
}

func (s *Server) StartAgentSessionSnapshot(req agenthost.StartRequest) (agenthost.SessionSnapshot, error) {
	if s.agentSessions == nil {
		return agenthost.SessionSnapshot{}, errString("agent session manager is not configured")
	}
	return s.agentSessions.Start(req)
}

func (s *Server) GetAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, bool, error) {
	if s.agentSessions == nil {
		return agenthost.SessionSnapshot{}, false, errString("agent session manager is not configured")
	}
	session, ok := s.agentSessions.Get(id)
	return session, ok, nil
}

func (s *Server) SendAgentSessionInputText(id, text string) (agenthost.SessionSnapshot, error) {
	if s.agentSessions == nil {
		return agenthost.SessionSnapshot{}, errString("agent session manager is not configured")
	}
	if err := s.agentSessions.Input(id, text); err != nil {
		return agenthost.SessionSnapshot{}, err
	}
	session, _ := s.agentSessions.Get(id)
	return session, nil
}

func (s *Server) StopAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, error) {
	if s.agentSessions == nil {
		return agenthost.SessionSnapshot{}, errString("agent session manager is not configured")
	}
	if err := s.agentSessions.Stop(id); err != nil {
		return agenthost.SessionSnapshot{}, err
	}
	session, _ := s.agentSessions.Get(id)
	return session, nil
}

func (s *Server) StopAllAgentSessionSnapshots() (int, error) {
	if s.agentSessions == nil {
		return 0, errString("agent session manager is not configured")
	}
	return s.agentSessions.StopAll(), nil
}

func (s *Server) RemoveAgentSessionSnapshot(id string) (agenthost.SessionSnapshot, bool, error) {
	if s.agentSessions == nil {
		return agenthost.SessionSnapshot{}, false, errString("agent session manager is not configured")
	}
	session, ok := s.agentSessions.Get(id)
	if !ok {
		return agenthost.SessionSnapshot{}, false, nil
	}
	if err := s.agentSessions.Remove(id); err != nil {
		return agenthost.SessionSnapshot{}, false, err
	}
	return session, true, nil
}

func (s *Server) ClearEndedAgentSessionSnapshots() (int, error) {
	if s.agentSessions == nil {
		return 0, errString("agent session manager is not configured")
	}
	return s.agentSessions.ClearEnded(), nil
}

func (s *Server) forwardAgentSessionEvent(event agenthost.Event) {
	if s.hub != nil {
		s.hub.Broadcast(WSMessage{Type: event.Type, Data: event})
	}
	switch event.Type {
	case agenthost.EventCompleted, agenthost.EventFailed, agenthost.EventCancelled:
		s.saveAgentSessionTask(event.Session)
	}
}

func (s *Server) saveAgentSessionTask(session agenthost.SessionSnapshot) {
	if s.store == nil || s.bus == nil {
		return
	}
	taskStatus := string(session.Status)
	switch session.Status {
	case agenthost.StatusCompleted:
		taskStatus = "success"
	case agenthost.StatusCancelled:
		taskStatus = "failed"
	case agenthost.StatusFailed:
		taskStatus = "failed"
	}
	duration := time.Duration(0)
	if session.EndedAt != nil {
		duration = session.EndedAt.Sub(session.StartedAt)
	}
	taskID := fmt.Sprintf("agent-%s", session.ID)
	output := buildSessionTranscript(session)
	result := executors.Result{
		TaskID:   taskID,
		Output:   output,
		Status:   taskStatus,
		Duration: duration,
	}
	if err := s.store.SaveTaskResult(core.TaskResult{
		TaskID:   result.TaskID,
		Output:   result.Output,
		Status:   result.Status,
		Duration: result.Duration,
	}); err != nil {
		result.Output = fmt.Sprintf("save agent session result: %v", err)
		result.Status = "failed"
	}
	s.bus.Publish(core.Event{Type: "task.completed", Payload: result})
}

// buildSessionTranscript produces the stored history record for a session.
//
//   - Headless: flatten the structured messages we already captured.
//   - Terminal: the raw PTY transcript is unreadable ANSI for a full-screen TUI,
//     so read the agent CLI's own structured session log instead. If that can't
//     be located, fall back to a short metadata summary rather than storing the
//     escape-sequence soup.
func buildSessionTranscript(session agenthost.SessionSnapshot) string {
	if session.Mode == agenthost.ModeHeadless {
		if len(session.Messages) > 0 {
			return flattenAgentMessages(session.Messages)
		}
		return ""
	}
	if t := resolveNativeTranscript(session.Executor, session.Workdir, session.StartedAt); t != "" {
		return t
	}
	return terminalSessionSummary(session)
}

// terminalSessionSummary is the fallback when no native session log is found.
func terminalSessionSummary(session agenthost.SessionSnapshot) string {
	workdir := session.Workdir
	if workdir == "" {
		workdir = "未指定"
	}
	return fmt.Sprintf("终端会话 · %s\n目录：%s\n（未找到原生会话记录，仅保留摘要）",
		session.Executor, workdir)
}

// concise task-history record: user input and the assistant's text replies, with
// tool use collapsed to a one-line summary (name only). Thinking, tool inputs and
// tool results are intentionally dropped — they can be huge (file dumps, skill
// content, shell output) and the agent scaffold (codex/claude) already keeps a
// full transcript on disk, so duplicating them in our DB is wasteful.
func flattenAgentMessages(messages []agenthost.Message) string {
	const (
		maxFieldChars  = maxTranscriptFieldChars
		maxOutputChars = maxTranscriptOutputChars
	)
	var b strings.Builder
	for _, msg := range messages {
		switch msg.Kind {
		case agenthost.MessageText, agenthost.MessageResult:
			prefix := "Assistant"
			if msg.Role == "user" {
				prefix = "User"
			}
			fmt.Fprintf(&b, "%s: %s\n", prefix, clampText(msg.Text, maxFieldChars))
		case agenthost.MessageToolCall:
			// Name only — no input/result. Just enough to see what it did.
			name := msg.ToolName
			if name == "" {
				name = "tool"
			}
			fmt.Fprintf(&b, "[调用了工具 %s]\n", name)
		case agenthost.MessageError:
			fmt.Fprintf(&b, "[error] %s\n", clampText(msg.Text, maxFieldChars))
		}
		// Thinking and tool results are skipped entirely.
		if b.Len() > maxOutputChars {
			b.WriteString("\n[... 输出过长，已截断 ...]")
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// clampText truncates s to at most max runes, appending an ellipsis marker when
// it had to cut. Counting runes (not bytes) keeps multibyte text intact.
func clampText(s string, max int) string {
	if len(s) <= max {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max]) + "…[截断]"
}
