package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
)

type ProvidersBackend interface {
	ListProviderConfigs() []modelproviders.ConfigResponse
	ProbeProviderModels(context.Context, modelproviders.ProbeModelsRequest) ([]string, error)
	CreateProviderConfig(modelproviders.UpsertRequest) (modelproviders.ConfigResponse, error)
	UpsertProviderConfig(string, modelproviders.UpsertRequest) (modelproviders.ConfigResponse, error)
	DeleteProviderConfig(string) (bool, error)
	ListProviderModels(context.Context, string) ([]string, error)
}

func ListProviderProtocolsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, modelproviders.Protocols())
	}
}

func ListProvidersHandler(backend ProvidersBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeHTTPJSON(w, http.StatusOK, backend.ListProviderConfigs())
	}
}

func ProbeProviderModelsHandler(backend ProvidersBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req modelproviders.ProbeModelsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		models, err := backend.ProbeProviderModels(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), statusForProviderError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]any{"provider": "probe", "models": models})
	}
}

func CreateProviderHandler(backend ProvidersBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req modelproviders.UpsertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		resp, err := backend.CreateProviderConfig(req)
		if err != nil {
			http.Error(w, err.Error(), statusForProviderError(err))
			return
		}
		writeHTTPJSON(w, http.StatusCreated, resp)
	}
}

func UpsertProviderHandler(backend ProvidersBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req modelproviders.UpsertRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		resp, err := backend.UpsertProviderConfig(chi.URLParam(r, "name"), req)
		if err != nil {
			http.Error(w, err.Error(), statusForProviderError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, resp)
	}
}

func DeleteProviderHandler(backend ProvidersBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		deleted, err := backend.DeleteProviderConfig(name)
		if err != nil {
			http.Error(w, err.Error(), statusForProviderError(err))
			return
		}
		if !deleted {
			http.Error(w, modelproviders.ErrProviderNotFound.Error(), http.StatusNotFound)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": "deleted", "name": name})
	}
}

func ListModelsHandler(backend ProvidersBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := chi.URLParam(r, "name")
		models, err := backend.ListProviderModels(r.Context(), name)
		if err != nil {
			http.Error(w, err.Error(), statusForProviderError(err))
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]any{"provider": name, "models": models})
	}
}

func statusForProviderError(err error) int {
	switch {
	case errors.Is(err, modelproviders.ErrInvalidInput):
		return http.StatusBadRequest
	case errors.Is(err, modelproviders.ErrProviderExists):
		return http.StatusConflict
	case errors.Is(err, modelproviders.ErrProviderNotFound):
		return http.StatusNotFound
	case errors.Is(err, modelproviders.ErrNoLLMProviders):
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}
