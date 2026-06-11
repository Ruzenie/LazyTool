package search

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStandardSearchMatchesPathsNotBody(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "folder-code", Type: SourceFolder, Title: "Code", Path: "/tmp/code", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-1",
		SourceID:    source.ID,
		URI:         "file:///tmp/code/internal/search/indexer.go",
		Title:       "internal/search/indexer.go",
		ContentHash: "h1",
		ModifiedAt:  time.Now(),
		Metadata: `{"kind":"file","index_version":2,"relative_path":"internal/search/indexer.go",` +
			`"parent_path":"internal/search","file_name":"indexer.go","extension":"go"}`,
	}
	chunks := []Chunk{
		{ID: "c-path", DocumentID: document.ID, Ordinal: 0, Heading: "file", Text: "file\nindexer.go\ninternal/search/indexer.go\ninternal/search"},
		{ID: "c-body", DocumentID: document.ID, Ordinal: 1, Heading: "code", Text: "func reticulateSplines() {}"},
	}
	if err := store.ReplaceDocument(context.Background(), document, chunks); err != nil {
		t.Fatal(err)
	}

	// Body-only term: standard search must NOT find it, deep search must.
	standard, err := store.Query(context.Background(), QueryRequest{Query: "reticulateSplines", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(standard.Hits) != 0 {
		t.Fatalf("standard search must not match body content, got %#v", standard.Hits)
	}
	deep, err := store.Query(context.Background(), QueryRequest{Query: "reticulateSplines", Limit: 5, BodyContent: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(deep.Hits) != 1 {
		t.Fatalf("deep search must match body content, got %#v", deep.Hits)
	}

	// Path term: standard search must still find it.
	pathHit, err := store.Query(context.Background(), QueryRequest{Query: "indexer", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(pathHit.Hits) == 0 {
		t.Fatal("standard search must still match file paths")
	}
}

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
	if err := store.ReplaceDocument(context.Background(), document, chunks); err != nil {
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

func TestStoreKeepsDomainTermWithoutHardCodedModuleAliases(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "folder-code", Type: SourceFolder, Title: "LazyTool", Path: "/tmp/lazytool", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-search-store",
		SourceID:    source.ID,
		URI:         "file:///tmp/lazytool/internal/search/store.go",
		Title:       "internal/search/store.go",
		ContentHash: "hash-search",
		ModifiedAt:  time.Now(),
		Metadata: `{
			"kind":"file",
			"index_version":2,
			"relative_path":"internal/search/store.go",
			"parent_path":"internal/search",
			"file_name":"store.go",
			"extension":"go"
		}`,
	}
	chunks := []Chunk{
		{ID: "chunk-path", DocumentID: document.ID, Ordinal: 0, Heading: "file", Text: "file\nstore.go\ninternal/search/store.go\ninternal/search"},
		{ID: "chunk-body", DocumentID: document.ID, Ordinal: 1, Heading: "code", Text: "搜索检索模块入口：func (s *Store) Query(ctx context.Context, req QueryRequest)"},
	}
	if err := store.ReplaceDocument(context.Background(), document, chunks); err != nil {
		t.Fatal(err)
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "帮我找一下 lazytool 的搜索模块在哪里", Limit: 5, BodyContent: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) == 0 || result.Hits[0].RelativePath != "internal/search/store.go" {
		t.Fatalf("deep search should preserve search as a domain term without aliases, got %#v", result.Hits)
	}

	result, err = store.Query(context.Background(), QueryRequest{Query: "internal/search", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) == 0 || result.Hits[0].RelativePath != "internal/search/store.go" {
		t.Fatalf("explicit path query should still hit internal/search, got %#v", result.Hits)
	}
}

func TestFallbackTermsRemoveLongStopWordsBeforeShortWords(t *testing.T) {
	terms := fallbackTerms("帮我找一下 lazytool 的搜索模块在哪里")
	for _, term := range terms {
		if term == "在" || term == "里" || term == "模块" {
			t.Fatalf("stopword fragment leaked into terms: %#v", terms)
		}
	}
	if containsString(terms, "internal/search") {
		t.Fatalf("fallback terms should not inject hard-coded semantic aliases: %#v", terms)
	}
	if !containsString(terms, "搜索") {
		t.Fatalf("fallback terms should preserve search as domain term: %#v", terms)
	}
	if !containsString(terms, "lazytool") {
		t.Fatalf("fallback terms should keep user-provided product tokens: %#v", terms)
	}
}

func TestStoreOpensAbsolutePathWithSpaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Application Support", "LazyTool", "search.db")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "space-path", Type: SourceApp, Title: "LazyTool 内部数据", Enabled: true}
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

func TestFolderIndexerReindexesUnchangedFileWhenMetadataIsMissing(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "course", "experiment.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := []byte("实验一 需要保留路径元数据。")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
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
	legacyDocument := Document{
		ID:          stableID(source.ID, fileURI(path)),
		SourceID:    source.ID,
		URI:         fileURI(path),
		Title:       filepath.Base(path),
		ContentHash: contentHash(content),
		ModifiedAt:  info.ModTime(),
	}
	if err := store.ReplaceDocument(context.Background(), legacyDocument, ChunkText(legacyDocument.ID, string(content))); err != nil {
		t.Fatal(err)
	}

	result, err := NewFolderIndexer(store).Index(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	query, err := store.Query(context.Background(), QueryRequest{Query: "实验一", Limit: 5, SourceID: source.ID, BodyContent: true})
	if err != nil {
		t.Fatal(err)
	}

	if result.IndexedDocuments != 2 {
		t.Fatalf("indexed = %#v, want parent directory plus unchanged legacy document reindexed", result)
	}
	if len(query.Hits) != 1 || query.Hits[0].RelativePath != "course/experiment.md" {
		t.Fatalf("hit missing migrated relative path: %#v", query.Hits)
	}
}

func TestFolderIndexerIndexesDirectoryAndFileNames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "实验一")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	docxPath := filepath.Join(dir, "2023081020-邹锐-实验1.docx")
	if err := os.WriteFile(docxPath, []byte("not parsed docx payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.md"), []byte("正文没有目标文件夹名称。"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	source := Source{ID: "folder-paths", Type: SourceFolder, Title: "Code", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	result, err := NewFolderIndexer(store).Index(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}

	byFolderName, err := store.Query(context.Background(), QueryRequest{Query: "实验一", Limit: 10, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	byAlias, err := store.Query(context.Background(), QueryRequest{Query: "实验1", Limit: 10, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	byNaturalLanguage, err := store.Query(context.Background(), QueryRequest{Query: "文件可能只是带实验一或者实验1", Limit: 10, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}

	if result.IndexedDocuments < 3 {
		t.Fatalf("indexed result = %#v, want directory plus file-name documents", result)
	}
	if !hasHit(byFolderName.Hits, "实验一", "folder") {
		t.Fatalf("folder name query missed directory hit: %#v", byFolderName.Hits)
	}
	if len(byFolderName.Choices) == 0 || byFolderName.Choices[0].Kind != "folder" || byFolderName.Choices[0].RelativePath != "实验一" {
		t.Fatalf("exact folder match should be the first choice: %#v", byFolderName.Choices)
	}
	if !hasHit(byFolderName.Hits, "实验一/2023081020-邹锐-实验1.docx", "file") {
		t.Fatalf("folder name query missed non-text file-name hit: %#v", byFolderName.Hits)
	}
	if !hasHit(byAlias.Hits, "实验一", "folder") {
		t.Fatalf("numeric alias query missed Chinese-number directory hit: %#v", byAlias.Hits)
	}
	if !hasHit(byNaturalLanguage.Hits, "实验一/2023081020-邹锐-实验1.docx", "file") {
		t.Fatalf("natural language query missed file-name hit: %#v", byNaturalLanguage.Hits)
	}
}

func TestFolderIndexerSkipsRuntimeArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "实验一", "__pycache__"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "实验一", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "实验一", "__pycache__", "createNode.cpython-310.pyc"), []byte("cache"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "实验一", "logs", "debug.log"), []byte("log"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "实验一", "实验1.docx"), []byte("docx"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "folder-runtime", Type: SourceFolder, Title: "Runtime", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}

	if _, err := NewFolderIndexer(store).Index(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	result, err := store.Query(context.Background(), QueryRequest{Query: "实验一", Limit: 20, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}

	for _, hit := range result.Hits {
		if strings.Contains(hit.RelativePath, "__pycache__") || strings.Contains(hit.RelativePath, "logs/") {
			t.Fatalf("runtime artifact leaked into results: %#v", result.Hits)
		}
	}
	if !hasHit(result.Hits, "实验一/实验1.docx", "file") {
		t.Fatalf("expected real file to remain indexed: %#v", result.Hits)
	}
}

func TestFolderIndexerRemovesPreviouslyIndexedRuntimeArtifacts(t *testing.T) {
	root := t.TempDir()
	runtimePath := filepath.Join(root, "实验一", "__pycache__", "createNode.cpython-310.pyc")
	if err := os.MkdirAll(filepath.Dir(runtimePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runtimePath, []byte("cache"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "folder-stale-runtime", Type: SourceFolder, Title: "Runtime", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	staleMetadata := folderDocumentMetadata{
		Kind:         "file",
		RelativePath: "实验一/__pycache__/createNode.cpython-310.pyc",
		ParentPath:   "实验一/__pycache__",
		FileName:     "createNode.cpython-310.pyc",
		Extension:    "pyc",
	}
	staleFolderMetadata := folderDocumentMetadata{
		Kind:         "folder",
		RelativePath: "实验一/__pycache__",
		ParentPath:   "实验一",
		FileName:     "__pycache__",
	}
	raw, _ := json.Marshal(staleMetadata)
	folderRaw, _ := json.Marshal(staleFolderMetadata)
	staleDocument := Document{
		ID:          stableID(source.ID, fileURI(runtimePath)),
		SourceID:    source.ID,
		URI:         fileURI(runtimePath),
		Title:       staleMetadata.RelativePath,
		ContentHash: "legacy",
		ModifiedAt:  time.Now(),
		Metadata:    string(raw),
	}
	if err := store.ReplaceDocument(context.Background(), staleDocument, pathDocumentChunks(staleDocument.ID, staleMetadata, "")); err != nil {
		t.Fatal(err)
	}
	staleFolder := Document{
		ID:          stableID(source.ID, fileURI(filepath.Dir(runtimePath))),
		SourceID:    source.ID,
		URI:         fileURI(filepath.Dir(runtimePath)),
		Title:       staleFolderMetadata.RelativePath,
		ContentHash: "legacy-folder",
		ModifiedAt:  time.Now(),
		Metadata:    string(folderRaw),
	}
	if err := store.ReplaceDocument(context.Background(), staleFolder, pathDocumentChunks(staleFolder.ID, staleFolderMetadata, "")); err != nil {
		t.Fatal(err)
	}

	if _, err := NewFolderIndexer(store).Index(context.Background(), source); err != nil {
		t.Fatal(err)
	}
	result, err := store.Query(context.Background(), QueryRequest{Query: "createNode", Limit: 5, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}
	folderResult, err := store.Query(context.Background(), QueryRequest{Query: "__pycache__", Limit: 5, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Hits) != 0 {
		t.Fatalf("stale runtime artifact remained searchable: %#v", result.Hits)
	}
	if len(folderResult.Hits) != 0 {
		t.Fatalf("stale runtime folder remained searchable: %#v", folderResult.Hits)
	}
}

func TestNumericPathAliasesOnlyRewriteExperimentNumbers(t *testing.T) {
	text := pathSearchText(folderDocumentMetadata{
		Kind:         "file",
		IndexVersion: folderPathIndexVersion,
		RelativePath: "实验一/2023081020-邹锐-实验1.docx",
		ParentPath:   "实验一",
		FileName:     "2023081020-邹锐-实验1.docx",
		Extension:    "docx",
	})

	if !strings.Contains(text, "实验1/2023081020-邹锐-实验1.docx") {
		t.Fatalf("missing experiment alias in %q", text)
	}
	if strings.Contains(text, "2零23") || strings.Contains(text, "202308一020") {
		t.Fatalf("student number should not be rewritten in aliases: %q", text)
	}
}

func TestFolderIndexerReindexesWhenPathIndexVersionChanges(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "实验一", "2023081020-邹锐-实验1.docx")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("docx"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "folder-version", Type: SourceFolder, Title: "Version", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	legacyMetadata := folderDocumentMetadata{
		Kind:         "file",
		IndexVersion: folderPathIndexVersion - 1,
		RelativePath: "实验一/2023081020-邹锐-实验1.docx",
		ParentPath:   "实验一",
		FileName:     "2023081020-邹锐-实验1.docx",
		Extension:    "docx",
		Size:         info.Size(),
	}
	raw, _ := json.Marshal(legacyMetadata)
	document := Document{
		ID:          stableID(source.ID, fileURI(path)),
		SourceID:    source.ID,
		URI:         fileURI(path),
		Title:       legacyMetadata.RelativePath,
		ContentHash: pathDocumentHash(legacyMetadata, nil),
		ModifiedAt:  info.ModTime(),
		Metadata:    string(raw),
	}
	if err := store.ReplaceDocument(context.Background(), document, pathDocumentChunks(document.ID, legacyMetadata, "")); err != nil {
		t.Fatal(err)
	}

	result, err := NewFolderIndexer(store).Index(context.Background(), source)
	if err != nil {
		t.Fatal(err)
	}
	query, err := store.Query(context.Background(), QueryRequest{Query: "实验一", Limit: 5, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}

	if result.IndexedDocuments == 0 {
		t.Fatalf("expected stale index-version document to be rebuilt, got %#v", result)
	}
	for _, hit := range query.Hits {
		if strings.Contains(hit.Snippet, "2零23") || strings.Contains(hit.Snippet, "202308一020") {
			t.Fatalf("stale alias remained after reindex: %#v", query.Hits)
		}
	}
}

func TestFolderSearchRanksExactDirectoryBeforeNestedFiles(t *testing.T) {
	root := t.TempDir()
	paths := []string{
		filepath.Join(root, "实验一", "2023081020-邹锐-实验1.docx"),
		filepath.Join(root, "实验二", "实验一补充说明.md"),
	}
	for _, path := range paths {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("课程资料"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "folder-rank", Type: SourceFolder, Title: "Rank", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFolderIndexer(store).Index(context.Background(), source); err != nil {
		t.Fatal(err)
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "实验一", Limit: 10, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Choices) == 0 || result.Choices[0].Kind != "folder" || result.Choices[0].RelativePath != "实验一" {
		t.Fatalf("first choice = %#v, want exact folder 实验一 first", result.Choices)
	}
}

func TestFolderSearchDoesNotLetParentDirectoryMatchesCrowdOutFileNameMatches(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "实验一"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "多元统计"), 0o755); err != nil {
		t.Fatal(err)
	}
	crossFolderPath := filepath.Join(root, "多元统计", "实验1-邹锐-2023081020 (1).docx")
	if err := os.WriteFile(crossFolderPath, []byte("docx"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(crossFolderPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 160; index++ {
		path := filepath.Join(root, "实验一", fmt.Sprintf("资料-%03d.md", index))
		if err := os.WriteFile(path, []byte("普通课程资料"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "folder-crowding", Type: SourceFolder, Title: "实验目录", Path: root, Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFolderIndexer(store).Index(context.Background(), source); err != nil {
		t.Fatal(err)
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "实验一", Limit: 8, SourceID: source.ID})
	if err != nil {
		t.Fatal(err)
	}

	if !hasHit(result.Hits, "多元统计/实验1-邹锐-2023081020 (1).docx", "file") {
		t.Fatalf("filename match in another folder was crowded out: %#v", result.Hits)
	}
	if len(result.Choices) == 0 || result.Choices[0].Kind != "folder" || result.Choices[0].RelativePath != "实验一" {
		t.Fatalf("exact folder should remain first choice: %#v", result.Choices)
	}
	if !hasSearchChoice(result.Choices, "file", "多元统计/实验1-邹锐-2023081020 (1).docx") {
		t.Fatalf("choices missing cross-folder filename hit: %#v", result.Choices)
	}
	for index, choice := range result.Choices {
		if choice.RelativePath == "多元统计/实验1-邹锐-2023081020 (1).docx" && index > 3 {
			t.Fatalf("filename match ranked too low at %d: %#v", index, result.Choices)
		}
	}
}

func TestDeleteSourceRemovesDocumentsChunksAndFTSRows(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "folder-delete", Type: SourceFolder, Title: "Delete", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-delete",
		SourceID:    source.ID,
		URI:         "file:///tmp/delete.md",
		Title:       "delete.md",
		ContentHash: "hash-delete",
		ModifiedAt:  time.Now(),
	}
	if err := store.ReplaceDocument(context.Background(), document, []Chunk{{
		ID:         "chunk-delete",
		DocumentID: document.ID,
		Text:       "删除源后不应该还能搜到这个片段",
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DeleteSource(context.Background(), source.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.DocumentBySourceURI(source.ID, document.URI); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("deleted source left document row behind")
	}

	result, err := store.Query(context.Background(), QueryRequest{Query: "删除源后", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 0 {
		t.Fatalf("deleted source left searchable rows: %#v", result.Hits)
	}
}

func TestDeleteDocumentBySourceURIRemovesFTSRows(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	source := Source{ID: "app-delete-doc", Type: SourceApp, Title: "LazyTool 内部数据", Enabled: true}
	if err := store.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := Document{
		ID:          "doc-delete-uri",
		SourceID:    source.ID,
		URI:         "lazytool://tasks/manual-delete-uri",
		Title:       "任务 manual-delete-uri",
		ContentHash: "hash-delete-uri",
		ModifiedAt:  time.Now(),
	}
	if err := store.ReplaceDocument(context.Background(), document, []Chunk{{
		ID:         "chunk-delete-uri",
		DocumentID: document.ID,
		Text:       "冒烟测试残留不应该还能搜到",
	}}); err != nil {
		t.Fatal(err)
	}

	deleted, err := store.DeleteDocumentBySourceURI(context.Background(), source.ID, document.URI)
	if err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Fatal("expected document to be deleted")
	}
	result, err := store.Query(context.Background(), QueryRequest{Query: "冒烟测试残留", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Hits) != 0 {
		t.Fatalf("deleted document remained searchable: %#v", result.Hits)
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
	if err := store.ReplaceDocument(context.Background(), document, chunks); err != nil {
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
	if err := store.ReplaceDocument(context.Background(), document, []Chunk{{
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

func hasHit(hits []Hit, relativePath, kind string) bool {
	for _, hit := range hits {
		if hit.RelativePath != relativePath {
			continue
		}
		if kind == "" || hit.Kind == kind {
			return true
		}
	}
	return false
}

func hasSearchChoice(choices []SearchChoice, kind, relativePath string) bool {
	for _, choice := range choices {
		if choice.Kind == kind && choice.RelativePath == relativePath {
			return true
		}
	}
	return false
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
