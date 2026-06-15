package outputcapture

import (
	"context"
	"encoding/base64"
	"errors"
	"path/filepath"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/results"
)

func TestCaptureImageRoutesToAssetLibrary(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	assetStore, err := assets.NewStore(filepath.Join(dir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer assetStore.Close()
	svc := NewService(Options{
		Assets: assets.NewService(assetStore, assets.Options{DataDir: dir}),
	})

	captured := svc.Capture(context.Background(), Request{
		Type:       OutputTypeImage,
		Title:      "Conversation image",
		Base64Data: base64.StdEncoding.EncodeToString([]byte("image-bytes")),
		MIMEType:   "image/png",
		Source:     Source{Type: SourceTypeConversation, ID: "turn-1"},
		Metadata:   map[string]string{"prompt": "draw"},
	})
	if captured.Status != StatusStored || captured.AssetID == "" {
		t.Fatalf("captured = %#v", captured)
	}
	detail, err := assetStore.GetAsset(captured.AssetID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.OriginType != assets.OriginTypeMedia || detail.Asset.OriginRefID != "turn-1" {
		t.Fatalf("asset origin = %#v", detail.Asset)
	}
	if detail.Metadata["prompt"] != "draw" || detail.Metadata["output_type"] != "image" {
		t.Fatalf("metadata = %#v", detail.Metadata)
	}
}

func TestCaptureReportRoutesToResultStore(t *testing.T) {
	t.Parallel()
	store, err := results.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(Options{Results: store})

	captured := svc.Capture(context.Background(), Request{
		Type:    OutputTypeReport,
		Title:   "Plan",
		Content: "Do the work",
		Source:  Source{Type: SourceTypeWorkflow, ID: "workflow-1", RunID: "run-1", NodeID: "node-1"},
	})
	if captured.Status != StatusStored || captured.ResultID == "" {
		t.Fatalf("captured = %#v", captured)
	}
	record, err := store.Get(context.Background(), captured.ResultID)
	if err != nil {
		t.Fatal(err)
	}
	if record.SourceType != results.SourceTypeWorkflow || record.RunID != "run-1" || record.NodeID != "node-1" {
		t.Fatalf("record source = %#v", record)
	}
}

func TestCaptureExistingAssetReferenceIsReusableOutput(t *testing.T) {
	t.Parallel()
	svc := NewService(Options{})

	captured := svc.Capture(context.Background(), Request{
		Type: OutputTypeAsset,
		URI:  "asset-1",
		Source: Source{
			Type:   SourceTypeWorkflow,
			ID:     "workflow-1",
			RunID:  "run-1",
			NodeID: "node-1",
		},
	})
	if captured.Status != StatusStored || captured.AssetID != "asset-1" || captured.URI != "asset-1" {
		t.Fatalf("captured = %#v", captured)
	}
}

func TestCaptureFailureReturnsFailedResult(t *testing.T) {
	t.Parallel()
	svc := NewService(Options{Assets: failingAssets{err: errors.New("disk full")}})

	captured := svc.Capture(context.Background(), Request{
		Type:       OutputTypeImage,
		Base64Data: base64.StdEncoding.EncodeToString([]byte("image-bytes")),
		Source:     Source{Type: SourceTypeConversation, ID: "turn-1"},
	})
	if captured.Status != StatusFailed || captured.Error != "disk full" {
		t.Fatalf("captured = %#v", captured)
	}
}

type failingAssets struct {
	err error
}

func (f failingAssets) RegisterGeneratedAsset(context.Context, assets.GeneratedAssetRequest) (assets.GeneratedAssetResult, error) {
	return assets.GeneratedAssetResult{}, f.err
}
