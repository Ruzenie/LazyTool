package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/core"
	"github.com/ruzenie/lazy-tool/internal/results"
)

func TestServerResultStorePersistsInDataDir(t *testing.T) {
	dataDir := t.TempDir()
	store, err := core.NewStore(filepath.Join(dataDir, "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	server := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: dataDir}}, "", nil)

	record, err := server.CreateResultRecord(context.Background(), results.CreateRequest{
		Type:       results.OutputTypeText,
		Title:      "Conversation answer",
		Content:    "Reusable answer",
		SourceType: results.SourceTypeConversation,
		SourceID:   "turn-1",
	})
	if err != nil {
		t.Fatal(err)
	}

	restarted := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: dataDir}}, "", nil)
	got, err := restarted.GetResultRecord(context.Background(), record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Content != "Reusable answer" || got.SourceID != "turn-1" {
		t.Fatalf("got = %#v", got)
	}
}

func TestResultRoutesAreAvailableWhenStoreConfigured(t *testing.T) {
	dataDir := t.TempDir()
	store, err := core.NewStore(filepath.Join(dataDir, "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	router := NewServer(store, core.NewEventBus(), nil, DiscussionCfg{}, &config.Config{Server: config.ServerConfig{DataDir: dataDir}}, "", nil).Router()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/results", strings.NewReader(`{"type":"report","title":"Decision","content":"Ship it","source_type":"discussion","source_id":"discussion-1"}`))
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("create status=%d body=%s", rec.Code, rec.Body.String())
	}
	var record results.Record
	if err := json.Unmarshal(rec.Body.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record.ID == "" {
		t.Fatalf("record = %#v", record)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/results?source_type=discussion&source_id=discussion-1", nil)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	var list results.ListResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || len(list.Records) != 1 || list.Records[0].ID != record.ID {
		t.Fatalf("list = %#v", list)
	}
}
