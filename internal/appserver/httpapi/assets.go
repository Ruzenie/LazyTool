package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/assets"
)

type AssetBackend interface {
	ListSources(context.Context) ([]assets.Source, error)
	UpsertSource(context.Context, assets.Source) (assets.Source, error)
	DeleteSource(context.Context, string) error
	ScanSource(context.Context, string) (assets.ScanResult, error)
	ListAssets(context.Context, assets.AssetFilters) (assets.AssetListResponse, error)
	GetAsset(context.Context, string) (assets.AssetDetail, error)
	DeleteAsset(context.Context, string) (assets.OperationPlan, error)
	CreateOperationPlan(context.Context, assets.OperationPlanRequest) (assets.OperationPlan, error)
	ConfirmOperationPlan(context.Context, string) (assets.OperationPlan, error)
	ExecuteOperationPlan(context.Context, string) (assets.OperationPlan, error)
}

func ListAssetsHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := backend.ListAssets(r.Context(), assetFiltersFromRequest(r))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, resp)
	}
}

func GetAssetHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		detail, err := backend.GetAsset(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			status := http.StatusInternalServerError
			if assets.IsAssetNotFound(err) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeHTTPJSON(w, http.StatusOK, detail)
	}
}

func DeleteAssetHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plan, err := backend.DeleteAsset(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			status := http.StatusInternalServerError
			if assets.IsAssetNotFound(err) {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{
			"status":  "deleted",
			"plan_id": plan.ID,
		})
	}
}

func ListAssetSourcesHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sources, err := backend.ListSources(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, sources)
	}
}

func CreateAssetSourceHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var source assets.Source
		if err := json.NewDecoder(r.Body).Decode(&source); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		source.Title = strings.TrimSpace(source.Title)
		source.Path = strings.TrimSpace(source.Path)
		created, err := backend.UpsertSource(r.Context(), source)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, created)
	}
}

func DeleteAssetSourceHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := backend.DeleteSource(r.Context(), chi.URLParam(r, "id")); err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, assets.ErrAssetNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
				status = http.StatusNotFound
			}
			http.Error(w, err.Error(), status)
			return
		}
		writeHTTPJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}

func ScanAssetSourceHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		result, err := backend.ScanSource(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeHTTPJSON(w, http.StatusOK, result)
	}
}

func CreateAssetOperationPlanHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req assets.OperationPlanRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		plan, err := backend.CreateOperationPlan(r.Context(), req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, plan)
	}
}

func ConfirmAssetOperationPlanHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plan, err := backend.ConfirmOperationPlan(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, plan)
	}
}

func ExecuteAssetOperationPlanHandler(backend AssetBackend) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plan, err := backend.ExecuteOperationPlan(r.Context(), chi.URLParam(r, "id"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeHTTPJSON(w, http.StatusOK, plan)
	}
}

func assetFiltersFromRequest(r *http.Request) assets.AssetFilters {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	return assets.AssetFilters{
		Query:        strings.TrimSpace(q.Get("query")),
		Kind:         assets.AssetKind(q.Get("kind")),
		SourceID:     strings.TrimSpace(q.Get("source_id")),
		OriginType:   assets.OriginType(q.Get("origin_type")),
		TagID:        strings.TrimSpace(q.Get("tag_id")),
		CollectionID: strings.TrimSpace(q.Get("collection_id")),
		Status:       assets.AssetStatus(q.Get("status")),
		Extension:    strings.TrimSpace(q.Get("extension")),
		Limit:        limit,
		Offset:       offset,
	}
}
