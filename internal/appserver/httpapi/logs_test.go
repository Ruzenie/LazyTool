package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/logbuffer"
)

type fakeLogsBackend struct {
	level   string
	limit   int
	entries []logbuffer.Entry
}

func (b *fakeLogsBackend) LogEntries(level string, limit int) []logbuffer.Entry {
	b.level = level
	b.limit = limit
	return b.entries
}

func TestGetLogsHandlerDefaults(t *testing.T) {
	backend := &fakeLogsBackend{}
	rec := httptest.NewRecorder()

	GetLogsHandler(backend)(rec, httptest.NewRequest(http.MethodGet, "/api/logs", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if backend.level != "info" {
		t.Fatalf("level=%q, want info", backend.level)
	}
	if backend.limit != defaultLogLimit {
		t.Fatalf("limit=%d, want %d", backend.limit, defaultLogLimit)
	}
}

func TestGetLogsHandlerCapsLimitAndPassesLevel(t *testing.T) {
	backend := &fakeLogsBackend{}
	rec := httptest.NewRecorder()

	GetLogsHandler(backend)(rec, httptest.NewRequest(http.MethodGet, "/api/logs?level=error&limit=99999", nil))

	if backend.level != "error" {
		t.Fatalf("level=%q, want error", backend.level)
	}
	if backend.limit != maxLogLimit {
		t.Fatalf("limit=%d, want capped %d", backend.limit, maxLogLimit)
	}
}

func TestGetLogsHandlerReturnsEntriesEnvelope(t *testing.T) {
	backend := &fakeLogsBackend{entries: []logbuffer.Entry{{Level: "info", Message: "hello"}}}
	rec := httptest.NewRecorder()

	GetLogsHandler(backend)(rec, httptest.NewRequest(http.MethodGet, "/api/logs", nil))

	var resp struct {
		Entries []logbuffer.Entry `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Entries) != 1 || resp.Entries[0].Message != "hello" {
		t.Fatalf("unexpected entries: %+v", resp.Entries)
	}
}

func TestGetLogsHandlerNilEntriesIsEmptyArray(t *testing.T) {
	backend := &fakeLogsBackend{entries: nil}
	rec := httptest.NewRecorder()

	GetLogsHandler(backend)(rec, httptest.NewRequest(http.MethodGet, "/api/logs", nil))

	if got := rec.Body.String(); got != `{"entries":[]}`+"\n" && got != `{"entries":[]}` {
		t.Fatalf("body=%q, want empty entries array", got)
	}
}
