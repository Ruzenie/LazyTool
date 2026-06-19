package httpapi

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeEventStreamBackend struct {
	ch chan []byte
}

func (b *fakeEventStreamBackend) SubscribeEvents() (<-chan []byte, func()) {
	return b.ch, func() {}
}

func TestEventStreamHandlerWritesNDJSON(t *testing.T) {
	backend := &fakeEventStreamBackend{ch: make(chan []byte, 1)}
	server := httptest.NewServer(EventStreamHandler(backend))
	defer server.Close()

	backend.ch <- []byte(`{"type":"device.update","data":{"id":"local"}}`)

	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if got := resp.Header.Get("Content-Type"); got != "application/x-ndjson" {
		t.Fatalf("content-type = %q", got)
	}
	line, err := bufio.NewReader(resp.Body).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(line, &decoded); err != nil {
		t.Fatalf("invalid json line %q: %v", string(line), err)
	}
	if decoded["type"] != "device.update" {
		t.Fatalf("decoded = %#v", decoded)
	}
}
