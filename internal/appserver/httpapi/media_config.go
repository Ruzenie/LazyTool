package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type MediaConfigBackend interface {
	MediaConfigSnapshot() config.MediaConfig
	UpdateMediaConfigSnapshot(config.MediaConfig) (config.MediaConfig, error)
}

func GetMediaConfigHandler(backend MediaConfigBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, backend.MediaConfigSnapshot())
	}
}

func UpdateMediaConfigHandler(backend MediaConfigBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req config.MediaConfig
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		req = normalizeMediaConfig(req)
		cfg, err := backend.UpdateMediaConfigSnapshot(req)
		if err != nil {
			http.Error(w, err.Error(), statusForMediaConfigError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, cfg)
	}
}

func normalizeMediaConfig(req config.MediaConfig) config.MediaConfig {
	req.Image.Provider = strings.TrimSpace(req.Image.Provider)
	req.Image.Model = strings.TrimSpace(req.Image.Model)
	req.Video.Provider = strings.TrimSpace(req.Video.Provider)
	req.Video.Model = strings.TrimSpace(req.Video.Model)
	req.OutputDir = strings.TrimSpace(req.OutputDir)
	return req
}

func statusForMediaConfigError(err error) int {
	switch err.Error() {
	case "image provider is required",
		"image model is required",
		"image provider not found",
		"image provider has no API key",
		"image provider kind mismatch",
		"video provider is required",
		"video model is required",
		"video provider not found",
		"video provider has no API key",
		"video provider kind mismatch":
		return http.StatusBadRequest
	default:
		return http.StatusInternalServerError
	}
}
