package httpapi

import (
	"net/http"

	"github.com/ruzenie/lazy-tool/internal/agent"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

func ListSystemAgentsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, agent.SystemAgents())
	}
}

func ListDiscussionPresetsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, discussion.DiscussionPresets())
	}
}
