package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"syscall"

	"github.com/go-chi/chi/v5"
)

type KillProcessRequest struct {
	PID    int    `json:"pid"`
	Signal string `json:"signal"`
}

func (s *Server) KillProcess(w http.ResponseWriter, r *http.Request) {
	pidStr := chi.URLParam(r, "pid")
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		http.Error(w, "invalid pid", 400)
		return
	}

	sig := syscall.SIGTERM
	if r.URL.Query().Get("signal") == "kill" {
		sig = syscall.SIGKILL
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		http.Error(w, fmt.Sprintf("process not found: %v", err), 404)
		return
	}

	if err := proc.Signal(sig); err != nil {
		http.Error(w, fmt.Sprintf("failed to kill: %v", err), 500)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"pid": pid, "signal": sig.String(), "status": "sent"})
}
