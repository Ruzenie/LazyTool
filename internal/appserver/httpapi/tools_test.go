package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/tools"
)

type fakeToolsBackend struct {
	defs    []tools.PublicDefinition
	toolErr *tools.ToolError
}

func (b *fakeToolsBackend) ToolDefinitions() ([]tools.PublicDefinition, *tools.ToolError) {
	return append([]tools.PublicDefinition(nil), b.defs...), b.toolErr
}

func (b *fakeToolsBackend) ToolDefinition(string) (tools.PublicDefinition, *tools.ToolError) {
	return tools.PublicDefinition{}, b.toolErr
}

func (b *fakeToolsBackend) RunToolPreview(tools.PreviewRequest) (tools.PreviewResponse, *tools.ToolError) {
	return tools.PreviewResponse{}, b.toolErr
}

func (b *fakeToolsBackend) RunToolExecute(context.Context, tools.ExecuteRequest) (tools.ExecuteResponse, *tools.ToolError) {
	return tools.ExecuteResponse{}, b.toolErr
}

func (b *fakeToolsBackend) ToolAudit(int) ([]tools.AuditEntry, *tools.ToolError) {
	return nil, b.toolErr
}

func TestListToolsHandler(t *testing.T) {
	backend := &fakeToolsBackend{defs: []tools.PublicDefinition{{Name: "browser.open_url"}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/tools", nil)

	ListToolsHandler(backend)(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Tools []tools.PublicDefinition `json:"tools"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Tools) != 1 || resp.Tools[0].Name != "browser.open_url" {
		t.Fatalf("tools = %#v", resp.Tools)
	}
}

func TestListToolsHandlerWritesToolError(t *testing.T) {
	toolErr := tools.ErrBackendUnavailable
	backend := &fakeToolsBackend{toolErr: &toolErr}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/tools", nil)

	ListToolsHandler(backend)(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
