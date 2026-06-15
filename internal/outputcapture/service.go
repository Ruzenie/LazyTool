package outputcapture

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/results"
)

type Service struct {
	assets  AssetRegistrar
	results ResultStore
}

type Options struct {
	Assets  AssetRegistrar
	Results ResultStore
}

func NewService(options Options) *Service {
	return &Service{assets: options.Assets, results: options.Results}
}

func (s *Service) Capture(ctx context.Context, req Request) Result {
	req.Type = OutputType(strings.TrimSpace(string(req.Type)))
	if req.Type == "" {
		return Result{Status: StatusSkipped, Error: "output type is empty"}
	}
	switch req.Type {
	case OutputTypeImage, OutputTypeFile, OutputTypeFolder, OutputTypeURL:
		return s.captureAsset(ctx, req)
	case OutputTypeText, OutputTypeReport, OutputTypeJSON:
		return s.captureResult(ctx, req)
	case OutputTypeAsset, OutputTypeAssetList:
		return captureExistingAssetRef(req)
	default:
		return Result{Status: StatusSkipped, Type: req.Type, Error: "unsupported output type"}
	}
}

func captureExistingAssetRef(req Request) Result {
	assetRef := strings.TrimSpace(req.URI)
	if assetRef == "" {
		assetRef = strings.TrimSpace(req.OriginalPath)
	}
	if assetRef == "" {
		assetRef = strings.TrimSpace(req.Content)
	}
	if assetRef == "" {
		return Result{Status: StatusSkipped, Type: req.Type, Error: "asset output reference is empty"}
	}
	return Result{
		Status:  StatusStored,
		Type:    req.Type,
		AssetID: assetRef,
		URI:     assetRef,
	}
}

func (s *Service) captureAsset(ctx context.Context, req Request) Result {
	result := Result{Type: req.Type}
	if s.assets == nil {
		result.Status = StatusSkipped
		result.Error = "asset service is not configured"
		return result
	}
	if strings.TrimSpace(req.URI) == "" && strings.TrimSpace(req.Base64Data) == "" && strings.TrimSpace(req.OriginalPath) == "" {
		result.Status = StatusSkipped
		result.Error = "asset output has no uri, base64_data, or original_path"
		return result
	}
	registered, err := s.assets.RegisterGeneratedAsset(ctx, assets.GeneratedAssetRequest{
		Title:        req.Title,
		Kind:         kindForAssetRequest(req),
		MIMEType:     req.MIMEType,
		URI:          req.URI,
		Base64Data:   req.Base64Data,
		OriginalPath: req.OriginalPath,
		OriginType:   assetOriginType(req.Source.Type),
		OriginRefID:  originRefID(req.Source),
		Metadata:     captureMetadata(req),
		CreatedAt:    req.CreatedAt,
	})
	if err != nil {
		result.Status = StatusFailed
		result.Error = err.Error()
		return result
	}
	result.Status = StatusStored
	result.AssetID = registered.Asset.ID
	result.URI = registered.Asset.URI
	return result
}

func (s *Service) captureResult(ctx context.Context, req Request) Result {
	result := Result{Type: req.Type}
	if s.results == nil {
		result.Status = StatusSkipped
		result.Error = "result store is not configured"
		return result
	}
	content := strings.TrimSpace(req.Content)
	if content == "" {
		result.Status = StatusSkipped
		result.Error = "result output content is empty"
		return result
	}
	record, err := s.results.Create(ctx, results.CreateRequest{
		Type:       resultType(req.Type),
		Title:      req.Title,
		Content:    req.Content,
		Summary:    req.Summary,
		SourceType: resultSourceType(req.Source.Type),
		SourceID:   req.Source.ID,
		NodeID:     req.Source.NodeID,
		RunID:      req.Source.RunID,
		Metadata:   captureMetadata(req),
		CreatedAt:  req.CreatedAt,
	})
	if err != nil {
		result.Status = StatusFailed
		result.Error = err.Error()
		return result
	}
	result.Status = StatusStored
	result.ResultID = record.ID
	return result
}

func captureMetadata(req Request) map[string]string {
	metadata := make(map[string]string, len(req.Metadata)+5)
	for key, value := range req.Metadata {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		metadata[key] = value
	}
	if req.Source.Type != "" {
		metadata["source_type"] = string(req.Source.Type)
	}
	if req.Source.ID != "" {
		metadata["source_id"] = req.Source.ID
	}
	if req.Source.RunID != "" {
		metadata["run_id"] = req.Source.RunID
	}
	if req.Source.NodeID != "" {
		metadata["node_id"] = req.Source.NodeID
	}
	metadata["output_type"] = string(req.Type)
	return metadata
}

func kindForAssetRequest(req Request) assets.AssetKind {
	if req.AssetKind != "" {
		return req.AssetKind
	}
	switch req.Type {
	case OutputTypeImage:
		return assets.AssetKindImage
	case OutputTypeFile, OutputTypeFolder:
		return assets.AssetKindOther
	default:
		return assets.AssetKindOther
	}
}

func assetOriginType(sourceType SourceType) assets.OriginType {
	switch sourceType {
	case SourceTypeWorkflow:
		return assets.OriginTypeWorkflow
	case SourceTypeDiscussion:
		return assets.OriginTypeDiscussion
	case SourceTypeAgent:
		return assets.OriginTypeAgent
	case SourceTypeManual:
		return assets.OriginTypeManual
	case SourceTypeMedia, SourceTypeConversation:
		return assets.OriginTypeMedia
	default:
		return assets.OriginTypeMedia
	}
}

func resultSourceType(sourceType SourceType) results.SourceType {
	switch sourceType {
	case SourceTypeWorkflow:
		return results.SourceTypeWorkflow
	case SourceTypeDiscussion:
		return results.SourceTypeDiscussion
	case SourceTypeAgent:
		return results.SourceTypeAgent
	case SourceTypeManual:
		return results.SourceTypeManual
	default:
		return results.SourceTypeConversation
	}
}

func resultType(outputType OutputType) results.OutputType {
	switch outputType {
	case OutputTypeReport:
		return results.OutputTypeReport
	case OutputTypeJSON:
		return results.OutputTypeJSON
	default:
		return results.OutputTypeText
	}
}

func originRefID(source Source) string {
	parts := []string{}
	if source.ID != "" {
		parts = append(parts, source.ID)
	}
	if source.RunID != "" {
		parts = append(parts, "run="+source.RunID)
	}
	if source.NodeID != "" {
		parts = append(parts, "node="+source.NodeID)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ":")
}

func JSONContent(value any) string {
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprintf("%v", value)
	}
	return string(raw)
}
