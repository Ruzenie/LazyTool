package search

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func newFolderSource(t *testing.T, root string) Source {
	t.Helper()
	src := Source{
		ID:      stableID(string(SourceFolder), root, "Test"),
		Type:    SourceFolder,
		Title:   "Test",
		Path:    root,
		Enabled: true,
	}
	return src
}

func writeFile(t *testing.T, path, content string, mod time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if !mod.IsZero() {
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}
}

func TestFolderIndexerInitialIndex(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "alpha.md"), "alpha contents", time.Time{})
	writeFile(t, filepath.Join(root, "beta.go"), "package beta", time.Time{})

	src := newFolderSource(t, root)
	if err := store.UpsertSource(src); err != nil {
		t.Fatal(err)
	}
	indexer := NewFolderIndexer(store)
	result, err := indexer.Index(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	// Two files indexed (folders carry documents too, so allow >= 2).
	if result.IndexedDocuments < 2 {
		t.Fatalf("expected at least 2 indexed documents, got %d", result.IndexedDocuments)
	}
	if result.SkippedDocuments != 0 {
		t.Fatalf("first index should skip nothing, got %d", result.SkippedDocuments)
	}
}

func TestFolderIndexerSkipsUnchangedFiles(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	root := t.TempDir()
	fixed := time.Now().Add(-time.Hour).Truncate(time.Second)
	writeFile(t, filepath.Join(root, "alpha.md"), "alpha contents", fixed)
	writeFile(t, filepath.Join(root, "beta.go"), "package beta", fixed)

	src := newFolderSource(t, root)
	if err := store.UpsertSource(src); err != nil {
		t.Fatal(err)
	}
	indexer := NewFolderIndexer(store)
	if _, err := indexer.Index(context.Background(), src); err != nil {
		t.Fatal(err)
	}

	// Second pass over untouched files: every file document must be skipped, so
	// no file content gets re-read or reindexed.
	second, err := indexer.Index(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if second.IndexedDocuments != 0 {
		t.Fatalf("unchanged reindex should index nothing, got %d", second.IndexedDocuments)
	}
	if second.SkippedDocuments < 2 {
		t.Fatalf("expected at least the 2 files to be skipped, got %d", second.SkippedDocuments)
	}
}

func TestFolderIndexerReindexesChangedFile(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	root := t.TempDir()
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	alpha := filepath.Join(root, "alpha.md")
	writeFile(t, alpha, "alpha original", old)

	src := newFolderSource(t, root)
	if err := store.UpsertSource(src); err != nil {
		t.Fatal(err)
	}
	indexer := NewFolderIndexer(store)
	if _, err := indexer.Index(context.Background(), src); err != nil {
		t.Fatal(err)
	}

	// Change content and bump mtime; the file must be reindexed, not skipped.
	writeFile(t, alpha, "alpha changed body with searchableword", old.Add(time.Minute))
	result, err := indexer.Index(context.Background(), src)
	if err != nil {
		t.Fatal(err)
	}
	if result.IndexedDocuments < 1 {
		t.Fatalf("changed file should be reindexed, got %d", result.IndexedDocuments)
	}

	hits, err := store.Query(context.Background(), QueryRequest{Query: "searchableword", Limit: 5, BodyContent: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits.Hits) == 0 {
		t.Fatal("expected the reindexed body to be searchable")
	}
}

func TestFolderIndexerPrunesDeletedFile(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	root := t.TempDir()
	gone := filepath.Join(root, "gone.md")
	writeFile(t, gone, "temporary file", time.Time{})
	writeFile(t, filepath.Join(root, "keep.md"), "permanent file", time.Time{})

	src := newFolderSource(t, root)
	if err := store.UpsertSource(src); err != nil {
		t.Fatal(err)
	}
	indexer := NewFolderIndexer(store)
	if _, err := indexer.Index(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.DocumentBySourceURI(src.ID, fileURI(gone)); err != nil || !ok {
		t.Fatalf("expected gone.md indexed before deletion (ok=%v err=%v)", ok, err)
	}

	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	if _, err := indexer.Index(context.Background(), src); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.DocumentBySourceURI(src.ID, fileURI(gone)); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("deleted file document should be pruned from the index")
	}
}
