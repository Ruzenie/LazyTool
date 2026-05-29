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
	output := session.Transcript
	if output == "" && len(session.Messages) > 0 {
		output = flattenAgentMessages(session.Messages)
	}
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

// flattenAgentMessages renders a headless session's structured messages into a
// plain-text transcript for the task history record. Per-message bodies and the
// overall result are capped so a single large tool output (file dumps, shell
// logs) cannot bloat the stored record to megabytes.
func flattenAgentMessages(messages []agenthost.Message) string {
	const (
		maxFieldChars  = 4_000
		maxOutputChars = 200_000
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
		case agenthost.MessageThinking:
			fmt.Fprintf(&b, "[thinking] %s\n", clampText(msg.Text, maxFieldChars))
		case agenthost.MessageToolCall:
			fmt.Fprintf(&b, "[tool] %s %s\n", msg.ToolName, clampText(msg.ToolInput, maxFieldChars))
		case agenthost.MessageToolResult:
			fmt.Fprintf(&b, "[tool result] %s\n", clampText(msg.Text, maxFieldChars))
		case agenthost.MessageError:
			fmt.Fprintf(&b, "[error] %s\n", clampText(msg.Text, maxFieldChars))
		}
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
