package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/search"
)

func TestAgentSearchStreamEmitsStartedAndDone(t *testing.T) {
	searchStore, err := search.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer searchStore.Close()
	server := &Server{searchStore: searchStore}
	router := server.Router()

	body := bytes.NewBufferString(`{"message":"帮我找一下搜索模块"}`)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/search-stream", body))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}

	var types []string
	var sawDone bool
	scanner := bufio.NewScanner(rec.Body)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var event map[string]any
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("invalid ndjson line %q: %v", line, err)
		}
		kind, _ := event["type"].(string)
		types = append(types, kind)
		if kind == "done" {
			sawDone = true
			if _, ok := event["response"]; !ok {
				t.Fatal("done event must carry a response")
			}
		}
	}
	if len(types) == 0 || types[0] != "started" {
		t.Fatalf("first event must be 'started', got %v", types)
	}
	if !sawDone {
		t.Fatalf("stream must end with a 'done' event, got %v", types)
	}
}
