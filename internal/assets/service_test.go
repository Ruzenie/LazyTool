package assets

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestRegisterGeneratedAssetStoresBase64Image(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, Options{DataDir: dir})

	result, err := svc.RegisterGeneratedAsset(context.Background(), GeneratedAssetRequest{
		Title:       "Generated diagram",
		Kind:        AssetKindImage,
		MIMEType:    "image/png",
		Base64Data:  base64.StdEncoding.EncodeToString([]byte("png-bytes")),
		OriginType:  OriginTypeMedia,
		OriginRefID: "conversation-message-1",
		Metadata: map[string]string{
			"source_type": "conversation_message",
			"prompt":      "draw diagram",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Asset.ID == "" || result.Asset.Kind != AssetKindImage {
		t.Fatalf("asset not registered: %#v", result.Asset)
	}
	if result.Asset.OriginType != OriginTypeMedia || result.Asset.OriginRefID != "conversation-message-1" {
		t.Fatalf("origin not preserved: %#v", result.Asset)
	}
	if result.Asset.ManagedPath == "" {
		t.Fatalf("managed path is empty: %#v", result.Asset)
	}
	if got, err := os.ReadFile(result.Asset.ManagedPath); err != nil || string(got) != "png-bytes" {
		t.Fatalf("managed bytes = %q err=%v", string(got), err)
	}
	meta, err := store.Metadata(result.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if meta["source_type"] != "conversation_message" || meta["prompt"] != "draw diagram" {
		t.Fatalf("metadata mismatch: %#v", meta)
	}
}

func TestRegisterGeneratedAssetKeepsRemoteURLWithoutDownload(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, Options{DataDir: dir})

	result, err := svc.RegisterGeneratedAsset(context.Background(), GeneratedAssetRequest{
		Title:       "Remote image",
		Kind:        AssetKindImage,
		MIMEType:    "image/png",
		URI:         "https://example.test/image.png",
		OriginType:  OriginTypeMedia,
		OriginRefID: "turn-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Asset.URI != "https://example.test/image.png" {
		t.Fatalf("uri = %q", result.Asset.URI)
	}
	if result.Asset.ManagedPath != "" {
		t.Fatalf("remote-only asset should not have managed path: %#v", result.Asset)
	}
}

func TestRegisterGeneratedAssetStoresFolderReference(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, Options{DataDir: dir})
	folder := filepath.Join(dir, "output-folder")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}

	result, err := svc.RegisterGeneratedAsset(context.Background(), GeneratedAssetRequest{
		Title:        "Rendered folder",
		OriginalPath: folder,
		OriginType:   OriginTypeWorkflow,
		OriginRefID:  "workflow-1:run=run-1:node=node-1",
		Metadata: map[string]string{
			"output_type": "folder",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Asset.URI == "" || result.Asset.OriginalPath != folder {
		t.Fatalf("folder asset path not preserved: %#v", result.Asset)
	}
	if result.Asset.Kind != AssetKindOther || result.Asset.Size != 0 || result.Asset.ContentHash != "" {
		t.Fatalf("folder asset file fields = %#v", result.Asset)
	}
	if result.Metadata["output_type"] != "folder" {
		t.Fatalf("metadata = %#v", result.Metadata)
	}
}
