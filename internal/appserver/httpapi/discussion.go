package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type DiscussionBackend interface {
	RunDiscussion(context.Context, discussion.StartRequest) (discussion.Response, error)
	CreateDiscussionSession(context.Context, discussion.StartRequest) (discussion.DiscussionSession, error)
	StreamDiscussion(context.Context, discussion.StartRequest, func(discussion.StreamEvent)) error
	CreateDiscussionArtifact(context.Context, discussion.ArtifactRequest) (discussion.ArtifactResponse, error)
}

func StartDiscussionHandler(backend DiscussionBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req discussion.StartRequest
		if err := decodeDiscussionHTTPBody(w, r, &req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		if req.StartImmediately != nil || strings.TrimSpace(req.StageMode) != "" {
			session, err := backend.CreateDiscussionSession(r.Context(), req)
			if err != nil {
				http.Error(w, err.Error(), statusForCreateDiscussionSessionError(err))
				return
			}
			writeHTTPJSON(w, http.StatusCreated, session)
			return
		}
		response, err := backend.RunDiscussion(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), statusForRunDiscussionError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func StreamDiscussionHandler(backend DiscussionBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req discussion.StartRequest
		if err := decodeDiscussionHTTPBody(w, r, &req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unsupported", http.StatusInternalServerError)
			return
		}

		var encoder *json.Encoder
		started := false
		writeEvent := func(event discussion.StreamEvent) {
			if !started {
				w.Header().Set("Content-Type", "application/x-ndjson")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("X-Accel-Buffering", "no")
				encoder = json.NewEncoder(w)
				started = true
			}
			_ = encoder.Encode(event)
			flusher.Flush()
		}
		if err := backend.StreamDiscussion(r.Context(), req, writeEvent); err != nil {
			if !started {
				http.Error(w, err.Error(), statusForDiscussionStreamError(err))
				return
			}
			writeEvent(discussion.StreamEvent{Type: "error", Message: err.Error()})
		}
	}
}

func CreateDiscussionArtifactHandler(backend DiscussionBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req discussion.ArtifactRequest
		if err := decodeDiscussionHTTPBody(w, r, &req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		response, err := backend.CreateDiscussionArtifact(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), statusForDiscussionArtifactError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, response)
	}
}

func statusForRunDiscussionError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusRequestTimeout
	}
	if isDiscussionProviderUnavailable(err) {
		return http.StatusServiceUnavailable
	}
	if isDiscussionValidationError(err) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func statusForDiscussionStreamError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusRequestTimeout
	}
	if isDiscussionProviderUnavailable(err) {
		return http.StatusServiceUnavailable
	}
	if isDiscussionValidationError(err) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func statusForDiscussionArtifactError(err error) int {
	if err == nil {
		return http.StatusOK
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusRequestTimeout
	}
	if isDiscussionProviderUnavailable(err) {
		return http.StatusServiceUnavailable
	}
	if isDiscussionValidationError(err) {
		return http.StatusBadRequest
	}
	return http.StatusInternalServerError
}

func statusForCreateDiscussionSessionError(err error) int {
	if err == nil {
		return http.StatusCreated
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return http.StatusRequestTimeout
	}
	if isDiscussionProviderUnavailable(err) {
		return http.StatusServiceUnavailable
	}
	if strings.Contains(err.Error(), "failed to start discussion") {
		return http.StatusInternalServerError
	}
	return http.StatusBadRequest
}

func isDiscussionProviderUnavailable(err error) bool {
	message := err.Error()
	return strings.Contains(message, "no LLM providers configured") ||
		strings.Contains(message, "no available LLM provider/model configured")
}

func isDiscussionValidationError(err error) bool {
	message := err.Error()
	for _, needle := range []string{
		"agent is disabled",
		"artifact type",
		"model is specified",
		"no default model configured",
		"provider is not available",
		"provider is required",
		"too many participants",
		"topic is required",
		"unknown agent",
		"unknown discussion preset",
		"unsupported discussion artifact type",
	} {
		if strings.Contains(message, needle) {
			return true
		}
	}
	return false
}
