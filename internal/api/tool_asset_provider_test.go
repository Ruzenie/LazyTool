package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

func TestServerAssetPlanProviderCreatesDraftPlanOnly(t *testing.T) {
	dataDir := t.TempDir()
	assetRoot := filepath.Join(dataDir, "watched")
	if err := os.MkdirAll(assetRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(assetRoot, "draft.txt")
	if err := os.WriteFile(path, []byte("draft content"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: dataDir}}, "", nil)
	source, err := s.UpsertSource(context.Background(), assets.Source{Type: assets.SourceTypeWatchedFolder, Title: "Assets", Path: assetRoot, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ScanSource(context.Background(), source.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListAssets(context.Background(), assets.AssetFilters{SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Assets) != 1 {
		t.Fatalf("assets = %#v", list.Assets)
	}

	result, err := (serverAssetPlanProvider{s: s}).CreateAssetPlan(context.Background(), tools.AssetPlanRequest{
		AssetIDs:  []string{list.Assets[0].ID},
		Operation: "delete",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.PlanID == "" || result.Status != string(assets.PlanStatusDraft) {
		t.Fatalf("result = %#v", result)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("asset plan provider must not execute file operation: %v", err)
	}
}

func TestServerAssetPlanProviderRejectsRenamePathTraversal(t *testing.T) {
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: t.TempDir()}}, "", nil)

	_, err = (serverAssetPlanProvider{s: s}).CreateAssetPlan(context.Background(), tools.AssetPlanRequest{
		AssetIDs:  []string{"asset-1"},
		Operation: "rename",
		NewName:   "../escaped.txt",
	})
	if err == nil {
		t.Fatal("expected rename with path separators to fail")
	}
}
