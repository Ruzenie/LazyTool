package assets

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreCreatesSourceAssetTagsCollectionsAndSavedViews(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{
		ID:      NewSourceID(SourceTypeWatchedFolder, "Screenshots", "/tmp/screenshots"),
		Type:    SourceTypeWatchedFolder,
		Title:   "Screenshots",
		Path:    "/tmp/screenshots",
		Enabled: true,
	}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}

	asset := Asset{
		ID:           NewAssetID(source.ID, "file:///tmp/screenshots/image%201.png"),
		SourceID:     source.ID,
		Kind:         AssetKindImage,
		Title:        "image 1",
		OriginalPath: "/tmp/screenshots/image 1.png",
		URI:          "file:///tmp/screenshots/image%201.png",
		MimeType:     "image/png",
		Extension:    ".png",
		Size:         128,
		ContentHash:  "hash-image-1",
		ModifiedAt:   time.Now().UTC(),
		OriginType:   OriginTypeFolder,
		Status:       AssetStatusAvailable,
	}
	if err := store.UpsertAsset(asset); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMetadata(asset.ID, map[string]string{
		"width":  "640",
		"height": "480",
	}); err != nil {
		t.Fatal(err)
	}

	tag, err := store.UpsertTag(Tag{Name: "reference", Color: "#0a84ff"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkTag(asset.ID, tag.ID); err != nil {
		t.Fatal(err)
	}

	collection, err := store.UpsertCollection(Collection{Name: "Launch assets", Description: "Assets for launch"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkCollection(asset.ID, collection.ID); err != nil {
		t.Fatal(err)
	}

	if err := store.UpsertSavedView(SavedView{
		ID:      "view-images",
		Name:    "Images",
		Filters: AssetFilters{Kind: AssetKindImage, Status: AssetStatusAvailable},
	}); err != nil {
		t.Fatal(err)
	}

	detail, err := store.GetAsset(asset.ID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.Asset.ID != asset.ID || detail.Source.ID != source.ID {
		t.Fatalf("unexpected asset detail: %#v", detail)
	}
	if detail.Metadata["width"] != "640" || detail.Metadata["height"] != "480" {
		t.Fatalf("unexpected metadata: %#v", detail.Metadata)
	}
	if len(detail.Tags) != 1 || detail.Tags[0].ID != tag.ID {
		t.Fatalf("unexpected tags: %#v", detail.Tags)
	}
	if len(detail.Collections) != 1 || detail.Collections[0].ID != collection.ID {
		t.Fatalf("unexpected collections: %#v", detail.Collections)
	}
}

func TestStoreListAssetsFiltersByKindTagCollectionAndStatus(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "source-assets", Type: SourceTypeWatchedFolder, Title: "Assets", Path: "/tmp/assets", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}

	image := Asset{
		ID:           "asset-image",
		SourceID:     source.ID,
		Kind:         AssetKindImage,
		Title:        "hero image",
		OriginalPath: "/tmp/assets/hero.png",
		URI:          "file:///tmp/assets/hero.png",
		Extension:    ".png",
		ModifiedAt:   time.Now().UTC(),
		Status:       AssetStatusAvailable,
	}
	missingDoc := Asset{
		ID:           "asset-doc",
		SourceID:     source.ID,
		Kind:         AssetKindDocument,
		Title:        "missing doc",
		OriginalPath: "/tmp/assets/missing.pdf",
		URI:          "file:///tmp/assets/missing.pdf",
		Extension:    ".pdf",
		ModifiedAt:   time.Now().UTC(),
		Status:       AssetStatusMissing,
	}
	if err := store.UpsertAsset(image); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertAsset(missingDoc); err != nil {
		t.Fatal(err)
	}

	tag, err := store.UpsertTag(Tag{Name: "marketing"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkTag(image.ID, tag.ID); err != nil {
		t.Fatal(err)
	}
	collection, err := store.UpsertCollection(Collection{Name: "Website"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkCollection(image.ID, collection.ID); err != nil {
		t.Fatal(err)
	}

	result, err := store.ListAssets(AssetFilters{
		Kind:         AssetKindImage,
		TagID:        tag.ID,
		CollectionID: collection.ID,
		Status:       AssetStatusAvailable,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Assets) != 1 || result.Assets[0].ID != image.ID {
		t.Fatalf("unexpected filtered assets: total=%d assets=%#v", result.Total, result.Assets)
	}
}

func TestStoreListAssetsFiltersByGeneratedOrigin(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: generatedSourceID, Type: SourceTypeGenerated, Title: "Generated", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	generated := Asset{
		ID:          "asset-generated",
		SourceID:    source.ID,
		Kind:        AssetKindImage,
		Title:       "generated image",
		URI:         "https://example.test/generated.png",
		OriginType:  OriginTypeMedia,
		OriginRefID: "turn-1",
		Status:      AssetStatusAvailable,
		ModifiedAt:  time.Now().UTC(),
	}
	manual := Asset{
		ID:         "asset-manual",
		SourceID:   source.ID,
		Kind:       AssetKindImage,
		Title:      "manual image",
		URI:        "https://example.test/manual.png",
		OriginType: OriginTypeManual,
		Status:     AssetStatusAvailable,
		ModifiedAt: time.Now().UTC(),
	}
	if err := store.UpsertAsset(generated); err != nil {
		t.Fatal(err)
	}
	if err := store.UpsertAsset(manual); err != nil {
		t.Fatal(err)
	}

	result, err := store.ListAssets(AssetFilters{OriginType: OriginTypeMedia})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.Assets) != 1 || result.Assets[0].ID != generated.ID {
		t.Fatalf("unexpected origin-filtered assets: total=%d assets=%#v", result.Total, result.Assets)
	}
}

func TestStoreEnforcesForeignKeysForAssetRelationships(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "source-cascade", Type: SourceTypeWatchedFolder, Title: "Cascade", Path: "/tmp/cascade", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}

	asset := Asset{
		ID:           "asset-cascade",
		SourceID:     source.ID,
		Kind:         AssetKindImage,
		Title:        "cascade image",
		OriginalPath: "/tmp/cascade/image.png",
		URI:          "file:///tmp/cascade/image.png",
		Extension:    ".png",
		ModifiedAt:   time.Now().UTC(),
		Status:       AssetStatusAvailable,
	}
	if err := store.UpsertAsset(asset); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMetadata(asset.ID, map[string]string{"width": "640"}); err != nil {
		t.Fatal(err)
	}

	tag, err := store.UpsertTag(Tag{Name: "cascade"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkTag(asset.ID, tag.ID); err != nil {
		t.Fatal(err)
	}

	collection, err := store.UpsertCollection(Collection{Name: "Cascade"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.LinkCollection(asset.ID, collection.ID); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteSource(source.ID); err != nil {
		t.Fatal(err)
	}

	result, err := store.ListAssets(AssetFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 0 || len(result.Assets) != 0 {
		t.Fatalf("expected source deletion to cascade assets, got total=%d assets=%#v", result.Total, result.Assets)
	}
	if _, err := store.GetAsset(asset.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected deleted asset lookup to return sql.ErrNoRows, got %v", err)
	}

	if err := store.SetMetadata("missing-asset", map[string]string{"width": "640"}); err == nil {
		t.Fatal("expected SetMetadata to fail for missing asset")
	}
	if err := store.LinkTag("missing-asset", tag.ID); err == nil {
		t.Fatal("expected LinkTag to fail for missing asset")
	}
	if err := store.LinkCollection("missing-asset", collection.ID); err == nil {
		t.Fatal("expected LinkCollection to fail for missing asset")
	}
}

func TestStoreListAssetsReturnsEmptySliceWhenNoAssets(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	result, err := store.ListAssets(AssetFilters{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Assets == nil {
		t.Fatal("expected empty assets slice, got nil")
	}
	if result.Total != 0 || len(result.Assets) != 0 {
		t.Fatalf("unexpected empty list result: %#v", result)
	}
}

func TestStoreOpensAbsolutePathWithSpaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Application Support", "LazyTool", "assets.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "generated-assets", Type: SourceTypeGenerated, Title: "Generated Assets", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	sources, err := store.ListSources()
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0].ID != source.ID {
		t.Fatalf("unexpected sources from space path db: %#v", sources)
	}
}
