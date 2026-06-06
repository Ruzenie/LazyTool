package httpapi

import (
	"net/http"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentcommands"
)

func ListAgentCommandsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		executor := agentcommands.NormalizeExecutor(r.URL.Query().Get("executor"))
		workdir := strings.TrimSpace(r.URL.Query().Get("workdir"))
		writeHTTPJSON(w, http.StatusOK, agentcommands.Discover(executor, workdir))
	}
}
