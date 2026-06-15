package results

import (
	"context"
	"testing"
)

func TestStoreCreateGetAndListResultRecords(t *testing.T) {
	t.Parallel()
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	record, err := store.Create(context.Background(), CreateRequest{
		Type:       OutputTypeReport,
		Title:      "Market report",
		Content:    "# Report\nDetails",
		Summary:    "Details",
		SourceType: SourceTypeDiscussion,
		SourceID:   "discussion-1",
		Metadata: map[string]string{
			"artifact_id": "artifact-1",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if record.ID == "" || record.Type != OutputTypeReport || record.SourceID != "discussion-1" {
		t.Fatalf("record = %#v", record)
	}
	if record.Metadata["artifact_id"] != "artifact-1" {
		t.Fatalf("metadata = %#v", record.Metadata)
	}

	got, err := store.Get(context.Background(), record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "# Report\nDetails" || got.Title != "Market report" {
		t.Fatalf("got = %#v", got)
	}

	list, err := store.List(context.Background(), Filters{
		Type:       OutputTypeReport,
		SourceType: SourceTypeDiscussion,
		SourceID:   "discussion-1",
		Query:      "Market",
	})
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Records) != 1 || list.Records[0].ID != record.ID {
		t.Fatalf("list = %#v", list)
	}
}

func TestStoreCreateRejectsUnsupportedResult(t *testing.T) {
	t.Parallel()
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.Create(context.Background(), CreateRequest{
		Type:       OutputType("image"),
		Content:    "not reusable text",
		SourceType: SourceTypeWorkflow,
	}); err == nil {
		t.Fatal("expected unsupported type error")
	}
}
