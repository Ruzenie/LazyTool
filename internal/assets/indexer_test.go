package assets

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIndexerScansWatchedFolderIdempotently(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	heroPath := filepath.Join(root, "hero.png")
	if err := os.WriteFile(heroPath, []byte("png image"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, Options{})

	source, err := service.UpsertSource(ctx, Source{
		Type:    SourceTypeWatchedFolder,
		Title:   "Images",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	first, err := service.ScanSource(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if first.IndexedAssets != 1 {
		t.Fatalf("expected first scan to index 1 asset, got %#v", first)
	}

	second, err := service.ScanSource(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if second.IndexedAssets != 0 || second.SkippedAssets != 1 {
		t.Fatalf("expected second scan to skip existing asset, got %#v", second)
	}

	assets, err := service.ListAssets(ctx, AssetFilters{Kind: AssetKindImage})
	if err != nil {
		t.Fatal(err)
	}
	if assets.Total != 1 || len(assets.Assets) != 1 {
		t.Fatalf("expected one image asset, got total=%d assets=%#v", assets.Total, assets.Assets)
	}
	asset := assets.Assets[0]
	if asset.Title != "hero.png" || asset.OriginalPath != heroPath {
		t.Fatalf("unexpected indexed asset: %#v", asset)
	}
}

func TestUpsertSourceDefaultsWatchedFolderEnabledAndScans(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	notePath := filepath.Join(root, "note.txt")
	if err := os.WriteFile(notePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, Options{})

	source, err := service.UpsertSource(ctx, Source{
		Type:  SourceTypeWatchedFolder,
		Title: "Notes",
		Path:  root,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !source.Enabled {
		t.Fatalf("expected newly created watched source to default enabled: %#v", source)
	}

	result, err := service.ScanSource(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.IndexedAssets != 1 {
		t.Fatalf("expected scan to index default-enabled source, got %#v", result)
	}

	disabled, err := service.UpsertSource(ctx, Source{
		ID:      source.ID,
		Type:    SourceTypeWatchedFolder,
		Title:   source.Title,
		Path:    root,
		Enabled: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if disabled.Enabled {
		t.Fatalf("expected existing watched source to be explicitly disabled: %#v", disabled)
	}
	disabledResult, err := service.ScanSource(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if disabledResult != (ScanResult{}) {
		t.Fatalf("expected disabled source scan to return zero result, got %#v", disabledResult)
	}
}

func TestHashFileReturnsCanceledContext(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "large.bin")
	if err := os.WriteFile(path, []byte("content"), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := hashFile(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from hashFile, got %v", err)
	}
}

func TestScanSourceReturnsCanceledContext(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "note.txt")
	if err := os.WriteFile(path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, Options{})

	source, err := service.UpsertSource(context.Background(), Source{
		Type:    SourceTypeWatchedFolder,
		Title:   "Notes",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := service.ScanSource(ctx, source.ID); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from ScanSource, got %v", err)
	}
}

func TestIndexerMarksMissingWatchedFolderAsset(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	briefPath := filepath.Join(root, "brief.md")
	if err := os.WriteFile(briefPath, []byte("# Brief"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, Options{})

	source, err := service.UpsertSource(ctx, Source{
		Type:    SourceTypeWatchedFolder,
		Title:   "Docs",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := service.ScanSource(ctx, source.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(briefPath); err != nil {
		t.Fatal(err)
	}
	result, err := service.ScanSource(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.MissingAssets != 1 {
		t.Fatalf("expected second scan to mark one missing asset, got %#v", result)
	}

	missing, err := service.ListAssets(ctx, AssetFilters{Status: AssetStatusMissing})
	if err != nil {
		t.Fatal(err)
	}
	if missing.Total != 1 || len(missing.Assets) != 1 {
		t.Fatalf("expected one missing asset, got total=%d assets=%#v", missing.Total, missing.Assets)
	}
	if missing.Assets[0].Title != "brief.md" {
		t.Fatalf("unexpected missing asset: %#v", missing.Assets[0])
	}
}
