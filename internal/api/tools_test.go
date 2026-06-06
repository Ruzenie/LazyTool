package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
	"github.com/ruzenie/lazy-tool/internal/tools"
)

type toolContextKey string

func newToolTestServer(t *testing.T) *Server {
	t.Helper()
	registry := tools.NewRegistry()
	exec := tools.ExecutorFunc(func(ctx context.Context, toolCtx tools.Context, preview automation.Preview) (automation.Receipt, error) {
		return automation.Receipt{Status: "success", Summary: "ok"}, nil
	})
	if err := tools.RegisterDefaults(registry, tools.DefaultExecutors{Command: exec, DevTask: exec}); err != nil {
		t.Fatal(err)
	}
	service := tools.NewService(registry, automation.NewStore(t.TempDir()), testPermissions{})
	return &Server{toolService: service}
}

func TestListToolsReturnsDefaults(t *testing.T) {
	server := newToolTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tools", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Tools []tools.PublicDefinition `json:"tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Tools) == 0 {
		t.Fatalf("expected default tools, got none")
	}
	present := map[string]bool{}
	for _, tool := range resp.Tools {
		present[tool.Name] = true
	}
	for _, name := range []string{
		"browser.open_url", "macos.open_app", "dev.run_cli_task",
		"search.local", "search.web",
	} {
		if !present[name] {
			t.Fatalf("expected default tool %q to be registered, got %#v", name, resp.Tools)
		}
	}
}

func TestGetToolReturnsNamedTool(t *testing.T) {
	server := newToolTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tools/browser.open_url", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Tool tools.PublicDefinition `json:"tool"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Tool.Name != "browser.open_url" {
		t.Fatalf("unexpected tool: %#v", resp.Tool)
	}
}

func TestPreviewToolReturnsToolMetadata(t *testing.T) {
	server := newToolTestServer(t)
	body := bytes.NewBufferString(`{"tool_name":"browser.open_url","input":{"url":"https://example.com"},"caller":{"type":"agent","id":"codex"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tools/preview", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp tools.PreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Preview.ToolName != "browser.open_url" {
		t.Fatalf("tool name = %q", resp.Preview.ToolName)
	}
	if resp.Preview.InputFingerprint != "https://example.com" {
		t.Fatalf("fingerprint = %q", resp.Preview.InputFingerprint)
	}
}

func TestExecuteToolWithoutConfirmationReturnsStructuredConflict(t *testing.T) {
	server := newToolTestServer(t)
	preview := createToolPreview(t, server)
	body := bytes.NewBufferString(`{"preview_id":"` + preview.Preview.ID + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tools/execute", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	assertToolErrorCode(t, rec, "confirmation_required")
}

func TestExecuteToolWithConfirmationReturnsReceipt(t *testing.T) {
	server := newToolTestServer(t)
	preview := createToolPreview(t, server)
	body := bytes.NewBufferString(`{"preview_id":"` + preview.Preview.ID + `","confirmed":true}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tools/execute", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp tools.ExecuteResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Receipt.Status != "success" || resp.Receipt.PreviewID != preview.Preview.ID {
		t.Fatalf("unexpected receipt: %#v", resp.Receipt)
	}
}

func TestPreviewToolInvalidInputReturnsStructuredBadRequest(t *testing.T) {
	server := newToolTestServer(t)
	body := bytes.NewBufferString(`{"tool_name":"browser.open_url","input":{},"caller":{"type":"agent","id":"codex"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tools/preview", body)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	assertToolErrorCode(t, rec, "invalid_input")
}

func TestExecuteToolPropagatesRequestContext(t *testing.T) {
	const traceKey toolContextKey = "trace"
	observed := make(chan any, 1)
	registry := tools.NewRegistry()
	exec := tools.ExecutorFunc(func(ctx context.Context, toolCtx tools.Context, preview automation.Preview) (automation.Receipt, error) {
		observed <- ctx.Value(traceKey)
		return automation.Receipt{Status: "success", Summary: "ok"}, nil
	})
	if err := tools.RegisterDefaults(registry, tools.DefaultExecutors{Command: exec, DevTask: exec}); err != nil {
		t.Fatal(err)
	}
	server := &Server{toolService: tools.NewService(registry, automation.NewStore(t.TempDir()), testPermissions{})}
	preview := createToolPreview(t, server)

	body := bytes.NewBufferString(`{"preview_id":"` + preview.Preview.ID + `","confirmed":true}`)
	ctx := context.WithValue(context.Background(), traceKey, "request-trace")
	req := httptest.NewRequest(http.MethodPost, "/api/tools/execute", body).WithContext(ctx)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	if got := <-observed; got != "request-trace" {
		t.Fatalf("executor context value = %#v, want request-trace", got)
	}
}

func TestListToolAuditRouteIsNotShadowedByNamedToolRoute(t *testing.T) {
	server := newToolTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/api/tools/audit", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Audit []tools.AuditEntry `json:"audit"`
		Error *tools.ToolError   `json:"error,omitempty"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Audit == nil {
		t.Fatalf("expected audit array, got body %s", rec.Body.String())
	}
	if resp.Error != nil {
		t.Fatalf("audit route was handled as error: %#v", resp.Error)
	}
}

func TestListToolsMissingServiceReturnsStructuredUnavailable(t *testing.T) {
	server := &Server{}
	req := httptest.NewRequest(http.MethodGet, "/api/tools", nil)
	rec := httptest.NewRecorder()

	server.Router().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	assertToolErrorCode(t, rec, "backend_unavailable")
}

func createToolPreview(t *testing.T, server *Server) tools.PreviewResponse {
	t.Helper()
	body := bytes.NewBufferString(`{"tool_name":"browser.open_url","input":{"url":"https://example.com"},"caller":{"type":"agent","id":"codex"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/tools/preview", body)
	rec := httptest.NewRecorder()
	server.Router().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status %d body %s", rec.Code, rec.Body.String())
	}
	var resp tools.PreviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	return resp
}

func assertToolErrorCode(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	var resp struct {
		Error tools.ToolError `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Error.Code != want {
		t.Fatalf("error code = %q, want %q; body %s", resp.Error.Code, want, rec.Body.String())
	}
}
