package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

type ProcessBackend interface {
	SignalProcess(pid int, force bool) (string, error)
}

func KillProcessHandler(backend ProcessBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pid, err := strconv.Atoi(chi.URLParam(r, "pid"))
		if err != nil {
			http.Error(w, "invalid pid", http.StatusBadRequest)
			return
		}
		signal, err := backend.SignalProcess(pid, r.URL.Query().Get("signal") == "kill")
		if err != nil {
			http.Error(w, fmt.Sprintf("failed to kill: %v", err), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]any{"pid": pid, "signal": signal, "status": "sent"})
	}
}
