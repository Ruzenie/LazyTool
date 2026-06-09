package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/logbuffer"
)

// maxLogLimit caps how many entries a single request may return.
const maxLogLimit = 1000

// defaultLogLimit is used when the request omits or sends an invalid limit.
const defaultLogLimit = 200

type LogsBackend interface {
	LogEntries(level string, limit int) []logbuffer.Entry
}

func GetLogsHandler(backend LogsBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		level := strings.TrimSpace(r.URL.Query().Get("level"))
		if level == "" {
			level = "info"
		}

		limit := defaultLogLimit
		if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				limit = parsed
			}
		}
		if limit > maxLogLimit {
			limit = maxLogLimit
		}

		entries := backend.LogEntries(level, limit)
		if entries == nil {
			entries = []logbuffer.Entry{}
		}
		writeHTTPJSON(w, http.StatusOK, map[string]any{"entries": entries})
	}
}
