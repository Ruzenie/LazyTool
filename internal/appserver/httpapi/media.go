package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/mediaproviders"
)

type MediaBackend interface {
	GetMediaConfig() config.MediaConfig
	UpdateMediaConfig(config.MediaConfig) (config.MediaConfig, error)
	GenerateImage(context.Context, mediaproviders.ImageRequest) (mediaproviders.ImageResult, error)
	StartVideo(context.Context, mediaproviders.VideoRequest) (mediaproviders.MediaTask, error)
	GetMediaTask(context.Context, string) (mediaproviders.MediaTask, error)
	ServeMediaFile(http.ResponseWriter, *http.Request, string)
}

func GetMediaConfigHandler(backend MediaBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, backend.GetMediaConfig())
	}
}

func UpdateMediaConfigHandler(backend MediaBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req config.MediaConfig
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPMediaError(w, mediaproviders.Error{Code: mediaproviders.ErrInvalidRequest, Message: "invalid request"})
			return
		}
		cfg, err := backend.UpdateMediaConfig(req)
		if err != nil {
			writeHTTPMediaError(w, err)
			return
		}
		writeHTTPJSON(w, http.StatusOK, cfg)
	}
}

func GenerateImageHandler(backend MediaBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req mediaproviders.ImageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPMediaError(w, mediaproviders.Error{Code: mediaproviders.ErrInvalidRequest, Message: "invalid request"})
			return
		}
		result, err := backend.GenerateImage(r.Context(), req)
		if err != nil {
			writeHTTPMediaError(w, err)
			return
		}
		writeHTTPJSON(w, http.StatusOK, result)
	}
}

func StartVideoHandler(backend MediaBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req mediaproviders.VideoRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeHTTPMediaError(w, mediaproviders.Error{Code: mediaproviders.ErrInvalidRequest, Message: "invalid request"})
			return
		}
		task, err := backend.StartVideo(r.Context(), req)
		if err != nil {
			writeHTTPMediaError(w, err)
			return
		}
		writeHTTPJSON(w, http.StatusAccepted, task)
	}
}

func GetMediaTaskHandler(backend MediaBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		task, err := backend.GetMediaTask(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			writeHTTPMediaError(w, err)
			return
		}
		writeHTTPJSON(w, http.StatusOK, task)
	}
}

func ServeMediaFileHandler(backend MediaBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		backend.ServeMediaFile(w, r, chi.URLParam(r, "name"))
	}
}

func writeHTTPMediaError(w http.ResponseWriter, err error) {
	var mediaErr mediaproviders.Error
	if errors.As(err, &mediaErr) {
		writeHTTPJSON(w, statusForMediaError(mediaErr), mediaErr)
		return
	}
	writeHTTPJSON(w, http.StatusInternalServerError, mediaproviders.Error{
		Code:    mediaproviders.ErrProviderFailed,
		Message: err.Error(),
	})
}

func statusForMediaError(err mediaproviders.Error) int {
	switch err.Code {
	case mediaproviders.ErrInvalidRequest,
		mediaproviders.ErrInvalidMediaRequest,
		mediaproviders.ErrProviderNotConfigured,
		mediaproviders.ErrProviderKindMismatch,
		mediaproviders.ErrUnsupportedKind,
		mediaproviders.ErrUnsupportedProtocol,
		mediaproviders.ErrUnsupportedMediaProtocol:
		return http.StatusBadRequest
	case mediaproviders.ErrTaskNotFound:
		return http.StatusNotFound
	case mediaproviders.ErrProviderFailed,
		mediaproviders.ErrTaskPollFailed:
		return http.StatusBadGateway
	case mediaproviders.ErrStoreFailed:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}
