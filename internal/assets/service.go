package assets

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const generatedSourceID = "lazytool-generated"
const maxGeneratedRemoteAssetBytes = 64 << 20

var generatedAssetHTTPClient = &http.Client{Timeout: 30 * time.Second}

type Service struct {
	store      *Store
	options    Options
	indexer    *Indexer
	operations *OperationManager
}

func NewService(store *Store, options Options) *Service {
	options.DataDir = normalizeDataDir(options.DataDir)
	return &Service{
		store:      store,
		options:    options,
		indexer:    NewIndexer(store),
		operations: NewOperationManager(store, InternalTrashAdapter{DataDir: options.DataDir}),
	}
}

func normalizeDataDir(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
			path = filepath.Join(cacheDir, "LazyTool", "assets")
		} else {
			path = filepath.Join(os.TempDir(), "LazyTool", "assets")
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(abs)
}

func (s *Service) Store() *Store {
	return s.store
}

func (s *Service) RegisterGeneratedAsset(ctx context.Context, req GeneratedAssetRequest) (GeneratedAssetResult, error) {
	if err := ctx.Err(); err != nil {
		return GeneratedAssetResult{}, err
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "Generated asset"
	}
	req.MIMEType = strings.TrimSpace(req.MIMEType)
	req.URI = strings.TrimSpace(req.URI)
	req.OriginalPath = strings.TrimSpace(req.OriginalPath)
	req.Base64Data = strings.TrimSpace(req.Base64Data)
	if req.Kind == "" {
		req.Kind = kindForGeneratedRequest(req)
	}
	if req.OriginType == "" {
		req.OriginType = OriginTypeMedia
	}
	if req.URI == "" && req.Base64Data == "" && req.OriginalPath == "" {
		return GeneratedAssetResult{}, errors.New("generated asset requires uri, base64_data, or original_path")
	}

	source := Source{
		ID:      generatedSourceID,
		Type:    SourceTypeGenerated,
		Title:   "LazyTool Generated",
		Enabled: true,
		Status:  SourceStatusIdle,
	}
	if _, err := s.UpsertSource(ctx, source); err != nil {
		return GeneratedAssetResult{}, err
	}

	now := nowUTC()
	if !req.CreatedAt.IsZero() {
		now = req.CreatedAt.UTC()
	}
	managedPath := ""
	assetURI := req.URI
	size := int64(0)
	contentHash := ""
	extension := extensionForGeneratedRequest(req)
	modifiedAt := now

	if req.Base64Data != "" {
		payload, err := base64.StdEncoding.DecodeString(req.Base64Data)
		if err != nil {
			return GeneratedAssetResult{}, fmt.Errorf("decode generated asset data: %w", err)
		}
		contentHash = hashBytes(payload)
		size = int64(len(payload))
		managedPath = filepath.Join(s.options.DataDir, "generated", contentHash+generatedExtensionSuffix(extension))
		if err := os.MkdirAll(filepath.Dir(managedPath), 0o755); err != nil {
			return GeneratedAssetResult{}, err
		}
		if err := os.WriteFile(managedPath, payload, 0o644); err != nil {
			return GeneratedAssetResult{}, err
		}
		if info, err := os.Stat(managedPath); err == nil {
			modifiedAt = info.ModTime().UTC()
		}
		assetURI = fileURI(managedPath)
	} else if req.OriginalPath != "" {
		info, err := os.Stat(req.OriginalPath)
		if err != nil {
			return GeneratedAssetResult{}, fmt.Errorf("stat generated asset path: %w", err)
		}
		if info.IsDir() {
			assetURI = fileURI(req.OriginalPath)
			extension = ""
			modifiedAt = info.ModTime().UTC()
		} else if info.Mode().IsRegular() {
			hash, err := hashFile(ctx, req.OriginalPath)
			if err != nil {
				return GeneratedAssetResult{}, err
			}
			contentHash = hash
			size = info.Size()
			assetURI = fileURI(req.OriginalPath)
			modifiedAt = info.ModTime().UTC()
			if extension == "" {
				extension = strings.TrimPrefix(strings.ToLower(filepath.Ext(req.OriginalPath)), ".")
			}
		} else {
			return GeneratedAssetResult{}, fmt.Errorf("generated asset path is not a file or directory: %s", req.OriginalPath)
		}
	} else if isRemoteGeneratedURI(req.URI) {
		payload, mimeType, err := downloadGeneratedRemoteAsset(ctx, req.URI)
		if err != nil {
			return GeneratedAssetResult{}, err
		}
		if req.MIMEType == "" {
			req.MIMEType = mimeType
		}
		if extension == "" {
			extension = extensionForMIMEType(req.MIMEType)
		}
		contentHash = hashBytes(payload)
		size = int64(len(payload))
		managedPath = filepath.Join(s.options.DataDir, "generated", contentHash+generatedExtensionSuffix(extension))
		if err := os.MkdirAll(filepath.Dir(managedPath), 0o755); err != nil {
			return GeneratedAssetResult{}, err
		}
		if err := os.WriteFile(managedPath, payload, 0o644); err != nil {
			return GeneratedAssetResult{}, err
		}
		if info, err := os.Stat(managedPath); err == nil {
			modifiedAt = info.ModTime().UTC()
		}
		assetURI = fileURI(managedPath)
	} else if extension == "" {
		extension = extensionFromURI(req.URI)
	}

	if assetURI == "" {
		return GeneratedAssetResult{}, errors.New("generated asset uri is empty")
	}
	metadata := cloneMetadata(req.Metadata)
	metadata["generated"] = "true"
	if req.MIMEType != "" {
		metadata["mime_type"] = req.MIMEType
	}
	if isRemoteGeneratedURI(req.URI) {
		metadata["source_url"] = req.URI
	}

	asset := Asset{
		ID:           NewAssetID(generatedSourceID, assetURI),
		SourceID:     generatedSourceID,
		Kind:         req.Kind,
		Title:        title,
		OriginalPath: req.OriginalPath,
		ManagedPath:  managedPath,
		URI:          assetURI,
		MimeType:     req.MIMEType,
		Extension:    extension,
		Size:         size,
		ContentHash:  contentHash,
		ModifiedAt:   modifiedAt,
		CreatedAt:    now,
		OriginType:   req.OriginType,
		OriginRefID:  req.OriginRefID,
		Status:       AssetStatusAvailable,
	}
	if asset.MimeType == "" && asset.Extension != "" {
		asset.MimeType = mime.TypeByExtension("." + asset.Extension)
	}
	if err := s.store.UpsertAsset(asset); err != nil {
		return GeneratedAssetResult{}, err
	}
	if err := s.store.SetMetadata(asset.ID, metadata); err != nil {
		return GeneratedAssetResult{}, err
	}
	stored, err := s.store.GetAsset(asset.ID)
	if err != nil {
		return GeneratedAssetResult{}, err
	}
	return GeneratedAssetResult{Asset: stored.Asset, Metadata: stored.Metadata}, nil
}

func (s *Service) UpsertSource(ctx context.Context, source Source) (Source, error) {
	source.Title = strings.TrimSpace(source.Title)
	source.Path = strings.TrimSpace(source.Path)
	if source.Type == "" {
		return Source{}, errors.New("source type is required")
	}
	if source.Title == "" {
		return Source{}, errors.New("source title is required")
	}
	if source.Type == SourceTypeWatchedFolder && source.Path == "" {
		return Source{}, errors.New("watched folder path is required")
	}
	if source.Type == SourceTypeWatchedFolder {
		path, err := validateWatchedFolderPath(source.Path)
		if err != nil {
			return Source{}, err
		}
		source.Path = path
	}
	isNewSource := source.ID == ""
	if isNewSource && !source.Enabled {
		source.Enabled = true
	}
	if source.ID == "" {
		source.ID = NewSourceID(source.Type, source.Title, source.Path)
	}
	if source.Status == "" {
		source.Status = SourceStatusIdle
	}
	if err := ctx.Err(); err != nil {
		return Source{}, err
	}
	if err := s.store.UpsertSource(source); err != nil {
		return Source{}, err
	}
	return s.store.GetSource(source.ID)
}

func (s *Service) ListSources(ctx context.Context) ([]Source, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return s.store.ListSources()
}

func (s *Service) DeleteSource(ctx context.Context, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.store.DeleteSource(id)
}

func (s *Service) DeleteAsset(ctx context.Context, id string) (OperationPlan, error) {
	plan, err := s.CreateOperationPlan(ctx, OperationPlanRequest{
		CreatedBy: "user",
		Items: []OperationPlanRequestItem{{
			AssetID:       strings.TrimSpace(id),
			OperationType: OperationTypeDelete,
		}},
	})
	if err != nil {
		return OperationPlan{}, err
	}
	if _, err := s.ConfirmOperationPlan(ctx, plan.ID); err != nil {
		return OperationPlan{}, err
	}
	return s.ExecuteOperationPlan(ctx, plan.ID)
}

func (s *Service) ListAssets(ctx context.Context, filters AssetFilters) (AssetListResponse, error) {
	if err := ctx.Err(); err != nil {
		return AssetListResponse{}, err
	}
	return s.store.ListAssets(filters)
}

func (s *Service) GetAsset(ctx context.Context, id string) (AssetDetail, error) {
	if err := ctx.Err(); err != nil {
		return AssetDetail{}, err
	}
	return s.store.GetAsset(id)
}

func (s *Service) ScanSource(ctx context.Context, sourceID string) (ScanResult, error) {
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}
	source, err := s.store.GetSource(sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return ScanResult{}, errors.New("source not found")
	}
	if err != nil {
		return ScanResult{}, err
	}
	if !source.Enabled {
		return ScanResult{}, nil
	}
	if source.Type != SourceTypeWatchedFolder {
		return ScanResult{}, nil
	}
	return s.indexer.ScanWatchedFolder(ctx, source)
}

func (s *Service) CreateOperationPlan(ctx context.Context, req OperationPlanRequest) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	return s.operations.CreatePlan(ctx, req)
}

func (s *Service) ConfirmOperationPlan(ctx context.Context, id string) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	return s.operations.ConfirmPlan(ctx, id)
}

func (s *Service) ExecuteOperationPlan(ctx context.Context, id string) (OperationPlan, error) {
	if err := ctx.Err(); err != nil {
		return OperationPlan{}, err
	}
	return s.operations.ExecutePlan(ctx, id)
}

func kindForGeneratedRequest(req GeneratedAssetRequest) AssetKind {
	if ext := extensionForGeneratedRequest(req); ext != "" {
		return kindForExtension(ext)
	}
	mimeType := strings.ToLower(strings.TrimSpace(req.MIMEType))
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return AssetKindImage
	case strings.HasPrefix(mimeType, "video/"):
		return AssetKindVideo
	case strings.HasPrefix(mimeType, "audio/"):
		return AssetKindAudio
	case strings.Contains(mimeType, "pdf") || strings.HasPrefix(mimeType, "text/"):
		return AssetKindDocument
	default:
		return AssetKindOther
	}
}

func extensionForGeneratedRequest(req GeneratedAssetRequest) string {
	if req.OriginalPath != "" {
		return strings.TrimPrefix(strings.ToLower(filepath.Ext(req.OriginalPath)), ".")
	}
	if ext := extensionFromURI(req.URI); ext != "" {
		return ext
	}
	return extensionForMIMEType(req.MIMEType)
}

func extensionForMIMEType(mimeType string) string {
	mimeType = strings.TrimSpace(mimeType)
	if mimeType == "" {
		return ""
	}
	if exts, err := mime.ExtensionsByType(mimeType); err == nil && len(exts) > 0 {
		return strings.TrimPrefix(strings.ToLower(exts[0]), ".")
	}
	return ""
}

func extensionFromURI(uri string) string {
	trimmed := strings.TrimSpace(uri)
	if trimmed == "" {
		return ""
	}
	withoutQuery := strings.SplitN(trimmed, "?", 2)[0]
	withoutFragment := strings.SplitN(withoutQuery, "#", 2)[0]
	return strings.TrimPrefix(strings.ToLower(filepath.Ext(withoutFragment)), ".")
}

func generatedExtensionSuffix(extension string) string {
	extension = strings.TrimPrefix(strings.TrimSpace(extension), ".")
	if extension == "" {
		return ""
	}
	return "." + extension
}

func hashBytes(payload []byte) string {
	hash := sha256.Sum256(payload)
	return hex.EncodeToString(hash[:])
}

func isRemoteGeneratedURI(uri string) bool {
	uri = strings.ToLower(strings.TrimSpace(uri))
	return strings.HasPrefix(uri, "http://") || strings.HasPrefix(uri, "https://")
}

func downloadGeneratedRemoteAsset(ctx context.Context, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("create generated asset download request: %w", err)
	}
	req.Header.Set("Accept", "image/*,video/*,application/octet-stream;q=0.8,*/*;q=0.5")
	req.Header.Set("User-Agent", "LazyTool/1.0")
	resp, err := generatedAssetHTTPClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("download generated asset: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("download generated asset returned HTTP %d", resp.StatusCode)
	}
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxGeneratedRemoteAssetBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("read generated asset download: %w", err)
	}
	if len(payload) > maxGeneratedRemoteAssetBytes {
		return nil, "", fmt.Errorf("generated asset download exceeds %d bytes", maxGeneratedRemoteAssetBytes)
	}
	mimeType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if parsed, _, err := mime.ParseMediaType(mimeType); err == nil {
		mimeType = parsed
	}
	return payload, mimeType, nil
}

func cloneMetadata(metadata map[string]string) map[string]string {
	clone := make(map[string]string, len(metadata)+2)
	for key, value := range metadata {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		clone[key] = value
	}
	return clone
}

func validateWatchedFolderPath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("watched folder path must be absolute")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve watched folder path: %w", err)
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("watched folder path does not exist: %s", abs)
		}
		return "", fmt.Errorf("resolve watched folder symlinks: %w", err)
	}
	info, err := os.Stat(canonical)
	if err != nil {
		return "", fmt.Errorf("stat watched folder path: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("watched folder path is not a directory: %s", canonical)
	}
	return filepath.Clean(canonical), nil
}
