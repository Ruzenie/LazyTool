package assets

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestRegisterGeneratedAssetDownloadsRemoteImage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, Options{DataDir: dir})
	imageServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/temporary-image" {
			t.Fatalf("unexpected image request path %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("remote-png-bytes"))
	}))
	defer imageServer.Close()

	result, err := svc.RegisterGeneratedAsset(context.Background(), GeneratedAssetRequest{
		Title:       "Remote image",
		Kind:        AssetKindImage,
		MIMEType:    "image/png",
		URI:         imageServer.URL + "/temporary-image",
		OriginType:  OriginTypeMedia,
		OriginRefID: "turn-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Asset.URI, "file://") {
		t.Fatalf("uri = %q", result.Asset.URI)
	}
	if result.Asset.ManagedPath == "" {
		t.Fatalf("managed path is empty: %#v", result.Asset)
	}
	if got, err := os.ReadFile(result.Asset.ManagedPath); err != nil || string(got) != "remote-png-bytes" {
		t.Fatalf("managed bytes = %q err=%v", string(got), err)
	}
	if result.Asset.URI == imageServer.URL+"/temporary-image" {
		t.Fatalf("temporary remote URL persisted: %#v", result.Asset)
	}
	meta, err := store.Metadata(result.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if meta["source_url"] != imageServer.URL+"/temporary-image" {
		t.Fatalf("source_url metadata = %#v", meta)
	}
}

func TestGeneratedAssetHTTPClientHasTimeout(t *testing.T) {
	if generatedAssetHTTPClient == nil {
		t.Fatal("generated asset HTTP client is nil")
	}
	if generatedAssetHTTPClient.Timeout < 5*time.Second {
		t.Fatalf("generated asset HTTP timeout is too small or disabled: %s", generatedAssetHTTPClient.Timeout)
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

func TestDeleteAssetMovesGeneratedAssetToTrashAndHidesFromDefaultList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "assets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	svc := NewService(store, Options{DataDir: dir})

	result, err := svc.RegisterGeneratedAsset(context.Background(), GeneratedAssetRequest{
		Title:      "Generated diagram",
		Kind:       AssetKindImage,
		MIMEType:   "image/png",
		Base64Data: base64.StdEncoding.EncodeToString([]byte("png-bytes")),
	})
	if err != nil {
		t.Fatal(err)
	}
	originalPath := result.Asset.ManagedPath

	plan, err := svc.DeleteAsset(context.Background(), result.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Status != PlanStatusCompleted {
		t.Fatalf("delete plan status = %q", plan.Status)
	}

	if _, err := os.Stat(originalPath); !os.IsNotExist(err) {
		t.Fatalf("expected original generated file to be moved, got %v", err)
	}
	detail, err := svc.GetAsset(context.Background(), result.Asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.Status != AssetStatusTrashed {
		t.Fatalf("status = %q", detail.Asset.Status)
	}
	if detail.Asset.ManagedPath == "" || detail.Asset.ManagedPath == originalPath {
		t.Fatalf("asset path should point to trash, got %#v", detail.Asset)
	}
	if _, err := os.Stat(detail.Asset.ManagedPath); err != nil {
		t.Fatalf("expected trashed file: %v", err)
	}

	visible, err := svc.ListAssets(context.Background(), AssetFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if visible.Total != 0 || len(visible.Assets) != 0 {
		t.Fatalf("deleted asset should be hidden by default, got %#v", visible)
	}
	trashed, err := svc.ListAssets(context.Background(), AssetFilters{Status: AssetStatusTrashed})
	if err != nil {
		t.Fatal(err)
	}
	if trashed.Total != 1 || trashed.Assets[0].ID != result.Asset.ID {
		t.Fatalf("expected trashed asset by explicit filter, got %#v", trashed)
	}
}
