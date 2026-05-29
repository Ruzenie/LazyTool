package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/agenthost"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/executors"
)

type StartAgentSessionRequest struct {
	Executor string `json:"executor"`
	Workdir  string `json:"workdir"`
	Prompt   string `json:"prompt"`
	Mode     string `json:"mode"`
}

type AgentSessionInputRequest struct {
	Text string `json:"text"`
}

type agentSessionBulkResponse struct {
	Count int `json:"count"`
}

func (s *Server) ListAgentSessions(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.agentSessions.List())
}

func (s *Server) StartAgentSession(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	var req StartAgentSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	session, err := s.agentSessions.Start(agenthost.StartRequest{
		Executor: req.Executor,
		Workdir:  req.Workdir,
		Prompt:   req.Prompt,
		Mode:     agenthost.SessionMode(req.Mode),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
}

func (s *Server) GetAgentSession(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	id := chi.URLParam(r, "id")
	session, ok := s.agentSessions.Get(id)
	if !ok {
		http.Error(w, "agent session not found", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
}

func (s *Server) SendAgentSessionInput(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	var req AgentSessionInputRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	id := chi.URLParam(r, "id")
	if req.Text == "" {
		http.Error(w, "input text is required", http.StatusBadRequest)
		return
	}
	if err := s.agentSessions.Input(id, req.Text); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	session, _ := s.agentSessions.Get(id)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
}

func (s *Server) StopAgentSession(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	id := chi.URLParam(r, "id")
	if err := s.agentSessions.Stop(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	session, _ := s.agentSessions.Get(id)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
}

func (s *Server) StopAllAgentSessions(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	count := s.agentSessions.StopAll()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agentSessionBulkResponse{Count: count})
}

func (s *Server) RemoveAgentSession(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	id := chi.URLParam(r, "id")
	session, ok := s.agentSessions.Get(id)
	if !ok {
		http.Error(w, "agent session not found", http.StatusNotFound)
		return
	}
	if err := s.agentSessions.Remove(id); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(session)
}

func (s *Server) ClearEndedAgentSessions(w http.ResponseWriter, r *http.Request) {
	if s.agentSessions == nil {
		http.Error(w, "agent session manager is not configured", http.StatusInternalServerError)
		return
	}
	count := s.agentSessions.ClearEnded()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(agentSessionBulkResponse{Count: count})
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
