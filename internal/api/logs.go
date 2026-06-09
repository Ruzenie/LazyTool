package api

import "github.com/ruzenie/lazy-tool/internal/logbuffer"

// LogEntries returns recent backend log records at or above level, capped at
// limit, from the shared in-memory ring populated by the slog handler.
func (s *Server) LogEntries(level string, limit int) []logbuffer.Entry {
	return logbuffer.Default().Snapshot(level, limit)
}
