package search

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreIndexesAndQueriesFTSChunks(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "folder-docs", Type: SourceFolder, Title: "项目文档", Path: "/tmp/docs", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-search",
		SourceID:    source.ID,
		URI:         "file:///tmp/docs/search.md",
		Title:       "搜索架构",
		ContentHash: "hash-1",
		ModifiedAt:  time.Now(),
	}
	chunks := []Chunk{
		{ID: "chunk-search", DocumentID: document.ID, Ordinal: 0, Heading: "检索", Text: "SQLite FTS5 BM25 混合检索与引用"},
		{ID: "chunk-other", DocumentID: document.ID, Ordinal: 1, Heading: "部署", Text: "构建 macOS 应用并重启服务"},
	}
	if err := store.ReplaceDocument(document, chunks); err != nil {
		t.Fatal(err)
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "FTS5 混合检索", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 1 {
		t.Fatalf("hits = %#v, want one search chunk", result.Hits)
	}
	if result.Hits[0].ChunkID != "chunk-search" || result.Hits[0].Title != "搜索架构" {
		t.Fatalf("unexpected hit: %#v", result.Hits[0])
	}
	if result.Hits[0].CitationID == "" {
		t.Fatal("citation id is required")
	}
}

func TestFolderIndexerSkipsUnchangedFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "notes.md")
	if err := os.WriteFile(path, []byte("# 检索\n第一版使用 BM25。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "folder-notes", Type: SourceFolder, Title: "Notes", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	indexer := NewFolderIndexer(store)
	first, err := indexer.Index(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	second, err := indexer.Index(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}

	if first.IndexedDocuments != 1 {
		t.Fatalf("first indexed = %d, want 1", first.IndexedDocuments)
	}
	if second.IndexedDocuments != 0 || second.SkippedDocuments != 1 {
		t.Fatalf("second result = %#v, want unchanged file skipped", second)
	}
}

func TestNormalizeMediaAcceptsURLAndBase64Payloads(t *testing.T) {
	items := NormalizeMedia([]MediaResult{
		{Kind: MediaImage, Title: "远程图片", MediaURL: "https://example.com/image.png", SourceURL: "https://example.com/page"},
		{Kind: MediaVideo, Title: "内嵌视频", Base64Data: "data:video/mp4;base64,AAAA", MIMEType: "video/mp4"},
		{Kind: MediaImage, Title: "空结果"},
	})

	if len(items) != 2 {
		t.Fatalf("items = %#v, want URL and base64 results only", items)
	}
	if items[0].ID == "" || items[0].MediaURL == "" {
		t.Fatalf("remote media not normalized: %#v", items[0])
	}
	if items[1].ID == "" || items[1].Base64Data == "" {
		t.Fatalf("base64 media not normalized: %#v", items[1])
	}
}

func TestStoreQueryExtractsImageAndVideoMediaFromMatchedChunks(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "media-docs", Type: SourceFolder, Title: "媒体文档", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-media",
		SourceID:    source.ID,
		URI:         "file:///tmp/media.md",
		Title:       "媒体结果",
		ContentHash: "hash-media",
		ModifiedAt:  time.Now(),
	}
	chunks := []Chunk{{
		ID:         "chunk-media",
		DocumentID: document.ID,
		Ordinal:    0,
		Text:       "搜索媒体 图片 https://example.com/a.png 视频 data:video/mp4;base64,AAAA",
	}}
	if err := store.ReplaceDocument(document, chunks); err != nil {
		t.Fatal(err)
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "搜索媒体", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Media) != 2 {
		t.Fatalf("media = %#v, want image URL and video data URL", result.Media)
	}
	if result.Media[0].Kind != MediaImage || result.Media[0].MediaURL == "" {
		t.Fatalf("bad image media: %#v", result.Media[0])
	}
	if result.Media[1].Kind != MediaVideo || result.Media[1].Base64Data == "" {
		t.Fatalf("bad video media: %#v", result.Media[1])
	}
}

func TestStoreQueryFallsBackToLikeForChinesePhrases(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "app", Type: SourceApp, Title: "LazyTool 内部数据", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-cn",
		SourceID:    source.ID,
		URI:         "lazytool://tasks/manual-cn",
		Title:       "任务 manual-cn",
		ContentHash: "hash-cn",
		ModifiedAt:  time.Now(),
	}
	if err := store.ReplaceDocument(document, []Chunk{{
		ID:         "chunk-cn",
		DocumentID: document.ID,
		Text:       "默认内部数据源应该被首页 AI 搜索命中。",
	}}); err != nil {
		t.Fatal(err)
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "搜索 默认内部数据源", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 1 || result.Hits[0].Title != "任务 manual-cn" {
		t.Fatalf("hits = %#v, want LIKE fallback hit", result.Hits)
	}
}
