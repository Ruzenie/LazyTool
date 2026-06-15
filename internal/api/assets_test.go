package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
)

func TestServerAssetServicePersistsInDataDir(t *testing.T) {
	dataDir := t.TempDir()
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	s := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: dataDir}}, "", nil)

	source, err := s.UpsertSource(context.Background(), assets.Source{
		Type:    assets.SourceTypeWatchedFolder,
		Title:   "Assets",
		Path:    dataDir,
		Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if source.ID == "" {
		t.Fatal("source id is required")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "assets.db")); err != nil {
		t.Fatalf("expected assets.db in data dir: %v", err)
	}

	sources, err := s.ListSources(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0].Title != "Assets" {
		t.Fatalf("sources = %#v", sources)
	}
}

func TestRouterRegistersAssetRoutesWhenAssetServiceConfigured(t *testing.T) {
	dataDir := t.TempDir()
	store, err := core.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	router := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: dataDir}}, "", nil).Router()
	tests := []struct {
		method string
		path   string
	}{
		{method: "GET", path: "/api/assets"},
		{method: "GET", path: "/api/assets/asset-1"},
		{method: "DELETE", path: "/api/assets/asset-1"},
		{method: "GET", path: "/api/asset-sources"},
		{method: "POST", path: "/api/asset-sources"},
		{method: "POST", path: "/api/assets/operation-plans"},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			rctx := chi.NewRouteContext()
			if !router.Match(rctx, tt.method, tt.path) {
				t.Fatalf("route not registered: %s %s", tt.method, tt.path)
			}
		})
	}
}
