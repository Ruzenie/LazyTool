package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type ProcessBackend interface {
	PreviewAutomation(rctx context.Context, intent automation.Intent) (automation.Preview, *tools.ToolError, error)
	RunAutomation(rctx context.Context, req automation.ExecuteRequest) (automation.Receipt, *tools.ToolError, error)
}

func KillProcessHandler(backend ProcessBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		pid, err := strconv.Atoi(chi.URLParam(r, "pid"))
		if err != nil {
			http.Error(w, "invalid pid", http.StatusBadRequest)
			return
		}
		force := r.URL.Query().Get("signal") == "kill"
		preview, toolErr, err := backend.PreviewAutomation(r.Context(), automation.Intent{
			Capability: "process.kill",
			Target:     strconv.Itoa(pid),
			DeviceID:   "local-mac",
			Parameters: map[string]string{
				"pid":   strconv.Itoa(pid),
				"force": strconv.FormatBool(force),
			},
		})
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, nil)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), statusForHTTPAutomationError(err))
			return
		}
		receipt, toolErr, err := backend.RunAutomation(r.Context(), automation.ExecuteRequest{
			PreviewID: preview.ID,
			Confirmed: true,
		})
		if toolErr != nil {
			writeHTTPToolError(w, *toolErr, &receipt)
			return
		}
		if err != nil {
			if receipt.ID != "" {
				writeHTTPJSON(w, statusForHTTPAutomationError(err), map[string]any{
					"receipt": receipt,
					"error":   err.Error(),
				})
				return
			}
			http.Error(w, fmt.Sprintf("failed to kill: %v", err), statusForHTTPAutomationError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]any{
			"pid":        pid,
			"signal":     processKillSignalName(force),
			"status":     "sent",
			"preview_id": preview.ID,
			"receipt":    receipt,
		})
	}
}

func processKillSignalName(force bool) string {
	if force {
		return "killed"
	}
	return "terminated"
}
