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
	canonicalHeroPath, err := filepath.EvalSymlinks(heroPath)
	if err != nil {
		t.Fatal(err)
	}
	if asset.Title != "hero.png" || asset.OriginalPath != canonicalHeroPath {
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

func TestScanSourceCanceledBeforeDBRead(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	service := NewService(store, Options{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := service.ScanSource(ctx, "any-source"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled before source lookup, got %v", err)
	}
}

func TestUpsertSourceRejectsInvalidWatchedFolderPaths(t *testing.T) {
	ctx := context.Background()
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	service := NewService(store, Options{})

	cases := []struct {
		name string
		path string
	}{
		{name: "relative", path: "relative/path"},
		{name: "nonexistent", path: filepath.Join(t.TempDir(), "missing")},
		{name: "file", path: filepath.Join(t.TempDir(), "asset.txt")},
	}
	if err := os.WriteFile(cases[2].path, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := service.UpsertSource(ctx, Source{
				Type:  SourceTypeWatchedFolder,
				Title: "Invalid",
				Path:  tc.path,
			})
			if err == nil {
				t.Fatalf("expected invalid watched folder path %q to be rejected", tc.path)
			}
		})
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

func TestScanMissingWatchedFolderRootDoesNotMarkAssetsMissing(t *testing.T) {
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
		Type:    SourceTypeWatchedFolder,
		Title:   "Notes",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ScanSource(ctx, source.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}

	if _, err := service.ScanSource(ctx, source.ID); err == nil {
		t.Fatal("expected missing watched folder root scan to return an error")
	}

	available, err := service.ListAssets(ctx, AssetFilters{Status: AssetStatusAvailable})
	if err != nil {
		t.Fatal(err)
	}
	if available.Total != 1 || len(available.Assets) != 1 {
		t.Fatalf("expected existing asset to remain available, got total=%d assets=%#v", available.Total, available.Assets)
	}
	if available.Assets[0].Title != "note.txt" {
		t.Fatalf("unexpected available asset: %#v", available.Assets[0])
	}

	missing, err := service.ListAssets(ctx, AssetFilters{Status: AssetStatusMissing})
	if err != nil {
		t.Fatal(err)
	}
	if missing.Total != 0 {
		t.Fatalf("expected no missing assets after root scan error, got total=%d assets=%#v", missing.Total, missing.Assets)
	}
}

func TestScanHashErrorDoesNotMarkAssetMissing(t *testing.T) {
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
		Type:    SourceTypeWatchedFolder,
		Title:   "Notes",
		Path:    root,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ScanSource(ctx, source.ID); err != nil {
		t.Fatal(err)
	}

	canonicalNotePath, err := filepath.EvalSymlinks(notePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(canonicalNotePath, 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(canonicalNotePath, 0o644)
	if _, err := hashFile(ctx, canonicalNotePath); err == nil {
		t.Skip("file permissions do not prevent reads in this environment")
	}

	result, err := service.ScanSource(ctx, source.ID)
	if err == nil {
		t.Fatal("expected hash error from unreadable file")
	}
	if result.MissingAssets != 0 {
		t.Fatalf("expected hash error scan not to mark missing assets, got %#v", result)
	}

	available, err := service.ListAssets(ctx, AssetFilters{Status: AssetStatusAvailable})
	if err != nil {
		t.Fatal(err)
	}
	if available.Total != 1 || len(available.Assets) != 1 {
		t.Fatalf("expected unreadable asset to remain available, got total=%d assets=%#v", available.Total, available.Assets)
	}
}
