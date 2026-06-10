package workflow

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func runHTTPNode(t *testing.T, input map[string]any) (NodeOutput, error) {
	t.Helper()
	exec := NewHTTPRequestExecutor(nil)
	return exec.Execute(context.Background(), NodeExecuteRequest{
		RunID: "run-1",
		Node:  Node{ID: "node-http", Type: NodeHTTPRequest},
		Input: input,
	}, nil)
}

func TestHTTPRequestExecutorGetParsesJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if got := r.Header.Get("X-Token"); got != "abc" {
			t.Errorf("expected header X-Token=abc, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"hello": "world"})
	}))
	defer server.Close()

	out, err := runHTTPNode(t, map[string]any{
		"method":  "GET",
		"url":     server.URL,
		"headers": map[string]any{"X-Token": "abc"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["status_code"] != 200 {
		t.Fatalf("expected status 200, got %v", out["status_code"])
	}
	if out["ok"] != true {
		t.Fatalf("expected ok=true, got %v", out["ok"])
	}
	parsed, ok := out["json"].(map[string]any)
	if !ok {
		t.Fatalf("expected json output to be a map, got %T", out["json"])
	}
	if parsed["hello"] != "world" {
		t.Fatalf("expected json.hello=world, got %v", parsed["hello"])
	}
}

func TestHTTPRequestExecutorPostEchoesBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		raw, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(raw)
	}))
	defer server.Close()

	out, err := runHTTPNode(t, map[string]any{
		"method": "post",
		"url":    server.URL,
		"body":   `{"name":"lazy"}`,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out["status_code"] != 201 {
		t.Fatalf("expected status 201, got %v", out["status_code"])
	}
	if out["body"] != `{"name":"lazy"}` {
		t.Fatalf("expected echoed body, got %v", out["body"])
	}
	if out["method"] != "POST" {
		t.Fatalf("expected method normalized to POST, got %v", out["method"])
	}
}

func TestHTTPRequestExecutorNon2xxNotError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	}))
	defer server.Close()

	out, err := runHTTPNode(t, map[string]any{"method": "GET", "url": server.URL})
	if err != nil {
		t.Fatalf("non-2xx should not error, got %v", err)
	}
	if out["status_code"] != 404 {
		t.Fatalf("expected status 404, got %v", out["status_code"])
	}
	if out["ok"] != false {
		t.Fatalf("expected ok=false for 404, got %v", out["ok"])
	}
}

func TestHTTPRequestExecutorValidatesInput(t *testing.T) {
	if _, err := runHTTPNode(t, map[string]any{"method": "GET", "url": ""}); err == nil {
		t.Fatal("expected error for empty url")
	}
	if _, err := runHTTPNode(t, map[string]any{"method": "GET", "url": "ftp://example.com"}); err == nil {
		t.Fatal("expected error for non-http scheme")
	}
	if _, err := runHTTPNode(t, map[string]any{"method": "TRACE", "url": "http://example.com"}); err == nil {
		t.Fatal("expected error for unsupported method")
	}
}

func TestHTTPRequestExecutorRespectsTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	_, err := runHTTPNode(t, map[string]any{
		"method":          "GET",
		"url":             server.URL,
		"timeout_seconds": "1",
	})
	// 1s timeout > 200ms sleep, so this should succeed.
	if err != nil {
		t.Fatalf("expected success within timeout, got %v", err)
	}

	exec := NewHTTPRequestExecutor(nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := exec.Execute(ctx, NodeExecuteRequest{
		Node:  Node{ID: "n", Type: NodeHTTPRequest},
		Input: map[string]any{"method": "GET", "url": server.URL},
	}, nil); err == nil {
		t.Fatal("expected error for cancelled context")
	}
}
