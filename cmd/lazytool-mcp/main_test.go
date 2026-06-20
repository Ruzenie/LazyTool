package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandleToolsListMapsBackendTools(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/tools" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"tools":[{"name":"browser.open_url","description":"Open URL","input_schema":{"type":"object","properties":{"url":{"type":"string"}},"required":["url"]}}]}`)
	}))
	defer backend.Close()

	server := mcpServer{backendURL: backend.URL, client: backend.Client()}
	resp := server.handle(request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/list"})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %#v", resp.Error)
	}
	var result struct {
		Tools []struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			InputSchema json.RawMessage `json:"inputSchema"`
		} `json:"tools"`
	}
	mustMarshalUnmarshal(t, resp.Result, &result)
	if len(result.Tools) != 1 {
		t.Fatalf("tools = %#v, want one tool", result.Tools)
	}
	tool := result.Tools[0]
	if tool.Name != "browser.open_url" || tool.Description != "Open URL" {
		t.Fatalf("unexpected tool mapping: %#v", tool)
	}
	if !strings.Contains(string(tool.InputSchema), `"url"`) {
		t.Fatalf("inputSchema not mapped: %s", tool.InputSchema)
	}
}

func TestMCPServerSendsBackendAuthToken(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer mcp-token" {
			t.Fatalf("Authorization = %q, want bearer token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"tools":[]}`)
	}))
	defer backend.Close()

	server := mcpServer{backendURL: backend.URL, client: backend.Client(), authToken: "mcp-token"}
	resp := server.handle(request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/list"})
	if resp.Error != nil {
		t.Fatalf("unexpected error: %#v", resp.Error)
	}
}

func TestHandleToolsCallReturnsConfirmationRequiredPreview(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/tools/preview" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			ToolName string         `json:"tool_name"`
			Input    map[string]any `json:"input"`
			DeviceID string         `json:"device_id"`
			Caller   struct {
				Type  string `json:"type"`
				ID    string `json:"id"`
				Scope string `json:"scope"`
			} `json:"caller"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.ToolName != "browser.open_url" || body.Input["url"] != "https://example.com" {
			t.Fatalf("unexpected preview body: %#v", body)
		}
		if body.DeviceID != "local-mac" || body.Caller.Type != "mcp" || body.Caller.ID != "lazytool-mcp" || body.Caller.Scope != "mcp:lazytool" {
			t.Fatalf("missing MCP caller metadata: %#v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"preview":{"id":"preview-1","tool_name":"browser.open_url","requires_confirmation":true,"summary":"open url"}}`)
	}))
	defer backend.Close()

	server := mcpServer{backendURL: backend.URL, client: backend.Client()}
	params := json.RawMessage(`{"name":"browser.open_url","arguments":{"url":"https://example.com"}}`)
	resp := server.handle(request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/call", Params: params})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %#v", resp.Error)
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent struct {
			PreviewID            string `json:"preview_id"`
			RequiresConfirmation bool   `json:"requires_confirmation"`
			Status               string `json:"status"`
		} `json:"structuredContent"`
	}
	mustMarshalUnmarshal(t, resp.Result, &result)
	if result.StructuredContent.PreviewID != "preview-1" ||
		!result.StructuredContent.RequiresConfirmation ||
		result.StructuredContent.Status != "confirmation_required" {
		t.Fatalf("unexpected structuredContent: %#v", result.StructuredContent)
	}
	if len(result.Content) != 1 || result.Content[0].Type != "text" || !strings.Contains(result.Content[0].Text, "open url") {
		t.Fatalf("missing text content: %#v", result.Content)
	}
}

func TestHandleToolsCallExecutesWhenConfirmationNotRequired(t *testing.T) {
	calls := []string{}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/tools/preview":
			if r.Method != http.MethodPost {
				t.Fatalf("unexpected preview method %s", r.Method)
			}
			io.WriteString(w, `{"preview":{"id":"preview-1","tool_name":"browser.open_url","requires_confirmation":false,"summary":"open url"}}`)
		case "/api/tools/execute":
			if r.Method != http.MethodPost {
				t.Fatalf("unexpected execute method %s", r.Method)
			}
			var body struct {
				PreviewID string `json:"preview_id"`
				Confirmed bool   `json:"confirmed"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.PreviewID != "preview-1" || body.Confirmed {
				t.Fatalf("unexpected execute body: %#v", body)
			}
			io.WriteString(w, `{"receipt":{"id":"receipt-1","preview_id":"preview-1","status":"success","summary":"opened"}}`)
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer backend.Close()

	server := mcpServer{backendURL: backend.URL, client: backend.Client()}
	params := json.RawMessage(`{"name":"browser.open_url","arguments":{"url":"https://example.com"}}`)
	resp := server.handle(request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/call", Params: params})

	if resp.Error != nil {
		t.Fatalf("unexpected error: %#v", resp.Error)
	}
	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent struct {
			PreviewID string `json:"preview_id"`
			ReceiptID string `json:"receipt_id"`
			Status    string `json:"status"`
			Summary   string `json:"summary"`
		} `json:"structuredContent"`
	}
	mustMarshalUnmarshal(t, resp.Result, &result)
	if result.StructuredContent.PreviewID != "preview-1" ||
		result.StructuredContent.ReceiptID != "receipt-1" ||
		result.StructuredContent.Status != "success" ||
		result.StructuredContent.Summary != "opened" {
		t.Fatalf("unexpected structuredContent: %#v", result.StructuredContent)
	}
	if len(result.Content) != 1 || !strings.Contains(result.Content[0].Text, "opened") {
		t.Fatalf("missing execution text content: %#v", result.Content)
	}
	if strings.Join(calls, ",") != "POST /api/tools/preview,POST /api/tools/execute" {
		t.Fatalf("unexpected backend calls: %#v", calls)
	}
}

func TestHandleToolsListBackendUnavailable(t *testing.T) {
	server := mcpServer{backendURL: "http://127.0.0.1:1", client: http.DefaultClient}
	resp := server.handle(request{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/list"})

	if resp.Error == nil {
		t.Fatalf("expected JSON-RPC error, got %#v", resp)
	}
	if resp.Error.Code != -32000 {
		t.Fatalf("error code = %d, want -32000", resp.Error.Code)
	}
	if !strings.Contains(resp.Error.Message, "backend_unavailable") && !strings.Contains(resp.Error.Message, "connection") {
		t.Fatalf("unexpected error message: %q", resp.Error.Message)
	}
}

func TestNormalizeBackendURLAllowsLocalHTTP(t *testing.T) {
	tests := []string{
		"http://127.0.0.1:8080/",
		"http://localhost:8080",
		"http://[::1]:8080",
	}
	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			got, err := normalizeBackendURL(raw)
			if err != nil {
				t.Fatalf("expected local backend to be allowed, got %v", err)
			}
			if strings.HasSuffix(got, "/") {
				t.Fatalf("backend URL should be trimmed: %q", got)
			}
		})
	}
}

func TestNormalizeBackendURLRejectsRemoteOrNonHTTP(t *testing.T) {
	tests := []string{
		"https://127.0.0.1:8080",
		"http://example.com:8080",
		"http://192.168.1.10:8080",
	}
	for _, raw := range tests {
		t.Run(raw, func(t *testing.T) {
			if _, err := normalizeBackendURL(raw); err == nil {
				t.Fatal("expected backend URL to be rejected")
			}
		})
	}
}

func TestRunStdioUsesContentLengthFraming(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`)
	input := bytes.NewBufferString(framed(body))
	var output bytes.Buffer

	server := mcpServer{backendURL: "http://127.0.0.1:1", client: http.DefaultClient}
	if err := runStdio(input, &output, server); err != nil {
		t.Fatal(err)
	}

	got := output.String()
	if !strings.HasPrefix(got, "Content-Length: ") {
		t.Fatalf("output is not Content-Length framed: %q", got)
	}
	if !strings.Contains(got, `"protocolVersion"`) || !strings.Contains(got, `"serverInfo"`) {
		t.Fatalf("initialize result missing from output: %q", got)
	}
}

func TestRunStdioIgnoresInitializedNotification(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	input := bytes.NewBufferString(framed(body))
	var output bytes.Buffer

	server := mcpServer{backendURL: "http://127.0.0.1:1", client: http.DefaultClient}
	if err := runStdio(input, &output, server); err != nil {
		t.Fatal(err)
	}

	if output.Len() != 0 {
		t.Fatalf("notification produced output: %q", output.String())
	}
}

func TestRunStdioIgnoresUnknownNotification(t *testing.T) {
	body := []byte(`{"jsonrpc":"2.0","method":"notifications/unknown"}`)
	input := bytes.NewBufferString(framed(body))
	var output bytes.Buffer

	server := mcpServer{backendURL: "http://127.0.0.1:1", client: http.DefaultClient}
	if err := runStdio(input, &output, server); err != nil {
		t.Fatal(err)
	}

	if strings.Contains(output.String(), `"jsonrpc"`) {
		t.Fatalf("unknown notification produced JSON-RPC response: %q", output.String())
	}
}

func TestRunStdioRejectsOversizedContentLength(t *testing.T) {
	input := bytes.NewBufferString("Content-Length: 1048577\r\n\r\n")
	var output bytes.Buffer

	server := mcpServer{backendURL: "http://127.0.0.1:1", client: http.DefaultClient}
	err := runStdio(input, &output, server)
	if err == nil {
		t.Fatal("expected oversized frame error")
	}

	got := output.String()
	if !strings.HasPrefix(got, "Content-Length: ") {
		t.Fatalf("output is not Content-Length framed: %q", got)
	}
	if !strings.Contains(got, `"code":-32700`) || !strings.Contains(got, `"id":null`) {
		t.Fatalf("parse error response missing code or null id: %q", got)
	}
	if !strings.Contains(got, "exceeds maximum") {
		t.Fatalf("parse error did not report size limit: %q", got)
	}
}

func framed(body []byte) string {
	return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body)
}

func mustMarshalUnmarshal(t *testing.T, in any, out any) {
	t.Helper()
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		t.Fatal(err)
	}
}
