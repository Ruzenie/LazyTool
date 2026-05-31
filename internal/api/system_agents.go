package api

import (
	"net/http"

	"github.com/ruzenie/lazy-tool/internal/agent"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

func (s *Server) ListSystemAgents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, agent.SystemAgents())
}

func (s *Server) ListDiscussionPresets(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, discussion.DiscussionPresets())
}
