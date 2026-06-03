package api

import (
	"context"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestQuerySearchPlannedDoesNotDeriveBodyContentFromDeepSearch(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	source := search.Source{ID: "docs", Type: search.SourceFolder, Title: "Docs", Path: "/tmp/docs", Enabled: true}
	if err := searchStore.UpsertSource(source); err != nil {
		t.Fatal(err)
	}
	document := search.Document{
		ID:          "doc-body-only",
		SourceID:    source.ID,
		URI:         "file:///tmp/docs/notes.md",
		Title:       "notes.md",
		ContentHash: "h",
		ModifiedAt:  time.Now(),
		Metadata: `{
			"kind":"file",
			"index_version":2,
			"relative_path":"notes.md",
			"parent_path":"",
			"file_name":"notes.md",
			"extension":"md"
		}`,
	}
	if err := searchStore.ReplaceDocument(document, []search.Chunk{
		{ID: "chunk-path", DocumentID: document.ID, Ordinal: 0, Heading: "file", Text: "file\nnotes.md"},
		{ID: "chunk-body", DocumentID: document.ID, Ordinal: 1, Heading: "body", Text: "uniquedeepcontenttoken lives in file content"},
	}); err != nil {
		t.Fatal(err)
	}
	server := &Server{
		searchStore: searchStore,
		cfg:         &config.Config{Search: config.SearchConfig{DeepSearchEnabled: true}},
	}

	planned, err := server.querySearchPlanned(context.Background(), searchStore, search.QueryRequest{
		Query:       "uniquedeepcontenttoken",
		Limit:       5,
		BodyContent: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(planned.Hits) != 0 {
		t.Fatalf("planned path stage should not search body content: %#v", planned.Hits)
	}

	public, err := server.querySearch(context.Background(), searchStore, search.QueryRequest{
		Query:       "uniquedeepcontenttoken",
		Limit:       5,
		BodyContent: false,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(public.Hits) == 0 {
		t.Fatalf("public querySearch should preserve existing deep-search body derivation")
	}
}
