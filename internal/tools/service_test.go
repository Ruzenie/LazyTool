package tools

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type fakePermissionChecker struct {
	status map[automation.Permission]bool
}

func (c fakePermissionChecker) Status() []automation.PermissionStatus { return nil }

func (c fakePermissionChecker) Granted(permission automation.Permission) bool {
	return c.status[permission]
}

type recordingExecutor struct {
	receipt  automation.Receipt
	err      error
	calls    int
	ctxValue any
}

func (e *recordingExecutor) Execute(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
	e.calls++
	e.ctxValue = ctx.Value("trace")
	if e.err != nil {
		return automation.Receipt{}, e.err
	}
	if e.receipt.Status == "" {
		e.receipt.Status = "success"
	}
	if e.receipt.Summary == "" {
		e.receipt.Summary = preview.Summary
	}
	return e.receipt, nil
}

func TestServicePreviewValidatesInput(t *testing.T) {
	service := newTestService(t, &recordingExecutor{}, RiskLow, true)

	_, toolErr := service.Preview(PreviewRequest{
		ToolName: "browser.open_url",
		Input:    map[string]any{},
		Caller:   Caller{Type: "agent", ID: "codex"},
	})

	if toolErr == nil || toolErr.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input, got %#v", toolErr)
	}
}

func TestServicePreviewStoresToolMetadata(t *testing.T) {
	service := newTestService(t, &recordingExecutor{}, RiskLow, true)

	resp, toolErr := service.Preview(PreviewRequest{
		ToolName: "browser.open_url",
		Input:    map[string]any{"url": "https://example.com", "target": "Google Chrome"},
		Caller:   Caller{Type: "agent", ID: "codex", Scope: "agent:codex"},
	})
	if toolErr != nil {
		t.Fatal(toolErr)
	}

	preview := resp.Preview
	if preview.Action != "browser.open_url" || preview.ToolName != "browser.open_url" {
		t.Fatalf("unexpected action metadata: %#v", preview)
	}
	if preview.InputFingerprint != "https://example.com" {
		t.Fatalf("input fingerprint = %q", preview.InputFingerprint)
	}
	if preview.CallerScope != "agent:codex" {
		t.Fatalf("caller scope = %q", preview.CallerScope)
	}
	if !preview.RequiresConfirmation || !preview.AllowWhitelist {
		t.Fatalf("unexpected confirmation metadata: %#v", preview)
	}
	if _, ok := service.store.GetPreview(preview.ID); !ok {
		t.Fatal("preview should be stored")
	}
}

func TestDefaultBrowserOpenURLRejectsNonHTTPURL(t *testing.T) {
	registry := NewRegistry()
	if err := RegisterDefaults(registry, DefaultExecutors{}); err != nil {
		t.Fatal(err)
	}
	service := NewService(registry, automation.NewStore(t.TempDir()), fakePermissionChecker{status: map[automation.Permission]bool{
		automation.PermissionAutomation: true,
		automation.PermissionNetwork:    true,
	}})

	_, toolErr := service.Preview(PreviewRequest{
		ToolName: "browser.open_url",
		Input:    map[string]any{"url": "file:///etc/passwd"},
		Caller:   Caller{Type: "agent", ID: "codex"},
	})

	if toolErr == nil || toolErr.Code != ErrInvalidInput.Code {
		t.Fatalf("expected invalid input for non-http URL, got %#v", toolErr)
	}
}

func TestServiceExecuteRequiresConfirmationAndDoesNotCallExecutor(t *testing.T) {
	exec := &recordingExecutor{}
	service := newTestService(t, exec, RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")

	_, toolErr := service.Execute(context.Background(), ExecuteRequest{PreviewID: preview.ID})

	if toolErr == nil || toolErr.Code != ErrConfirmationRequired.Code {
		t.Fatalf("expected confirmation required, got %#v", toolErr)
	}
	if exec.calls != 0 {
		t.Fatalf("executor calls = %d, want 0", exec.calls)
	}
}

func TestServiceExecuteAuditsAndWhitelistsSuccessfulLowRiskCall(t *testing.T) {
	exec := &recordingExecutor{}
	service := newTestService(t, exec, RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")

	resp, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID:          preview.ID,
		Confirmed:          true,
		RememberForLowRisk: true,
	})
	if toolErr != nil {
		t.Fatal(toolErr)
	}
	if resp.Receipt.Status != "success" {
		t.Fatalf("receipt status = %q", resp.Receipt.Status)
	}

	audit, err := service.Audit(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(audit) != 1 {
		t.Fatalf("audit entries = %d, want 1", len(audit))
	}
	if audit[0].ToolName != preview.ToolName || audit[0].InputFingerprint != preview.InputFingerprint || audit[0].CallerScope != preview.CallerScope {
		t.Fatalf("audit did not include preview metadata: %#v", audit[0])
	}

	again := mustPreview(t, service, "https://example.com")
	if !again.Whitelisted || again.RequiresConfirmation {
		t.Fatalf("same input/caller should be whitelisted: %#v", again)
	}

	differentInput := mustPreview(t, service, "https://other.example.com")
	if differentInput.Whitelisted || !differentInput.RequiresConfirmation {
		t.Fatalf("different fingerprint should not be whitelisted: %#v", differentInput)
	}
}

func TestServiceFailedExecutionReturnsExecutionFailedAndDoesNotWhitelist(t *testing.T) {
	execErr := errors.New("executor failed")
	service := newTestService(t, &recordingExecutor{err: execErr}, RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")

	resp, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID:          preview.ID,
		Confirmed:          true,
		RememberForLowRisk: true,
	})

	if toolErr == nil || toolErr.Code != ErrExecutionFailed.Code {
		t.Fatalf("expected execution failed, got %#v", toolErr)
	}
	if resp.Receipt.Status != "failed" || resp.Receipt.Error == "" {
		t.Fatalf("failed receipt should be populated: %#v", resp.Receipt)
	}
	again := mustPreview(t, service, "https://example.com")
	if again.Whitelisted {
		t.Fatalf("failed execution should not whitelist: %#v", again)
	}
}

func TestServiceExecuteNormalizesEmptyReceiptStatusToSuccess(t *testing.T) {
	service := newTestService(t, ExecutorFunc(func(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
		return automation.Receipt{}, nil
	}), RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")

	resp, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID: preview.ID,
		Confirmed: true,
	})

	if toolErr != nil {
		t.Fatal(toolErr)
	}
	if resp.Receipt.Status != "success" {
		t.Fatalf("empty status should be normalized to success: %#v", resp.Receipt)
	}
}

func TestServiceExecuteTreatsFailedReceiptWithNilErrorAsExecutionFailed(t *testing.T) {
	service := newTestService(t, ExecutorFunc(func(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
		return automation.Receipt{Status: "failed", Error: "boom"}, nil
	}), RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")

	resp, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID:          preview.ID,
		Confirmed:          true,
		RememberForLowRisk: true,
	})

	if toolErr == nil || toolErr.Code != ErrExecutionFailed.Code {
		t.Fatalf("expected execution failed, got %#v", toolErr)
	}
	if resp.Receipt.Status != "failed" || resp.Receipt.Error != "boom" {
		t.Fatalf("failed receipt should be preserved: %#v", resp.Receipt)
	}
	again := mustPreview(t, service, "https://example.com")
	if again.Whitelisted {
		t.Fatalf("failed receipt should not whitelist: %#v", again)
	}
}

func TestServiceExecuteTreatsNonSuccessReceiptWithNilErrorAsExecutionFailed(t *testing.T) {
	service := newTestService(t, ExecutorFunc(func(ctx context.Context, toolCtx Context, preview automation.Preview) (automation.Receipt, error) {
		return automation.Receipt{Status: "cancelled", Error: "cancelled by executor"}, nil
	}), RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")

	resp, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID: preview.ID,
		Confirmed: true,
	})

	if toolErr == nil || toolErr.Code != ErrExecutionFailed.Code {
		t.Fatalf("expected execution failed, got %#v", toolErr)
	}
	if resp.Receipt.Status != "cancelled" {
		t.Fatalf("non-success receipt status should be preserved: %#v", resp.Receipt)
	}
}

func TestServiceExecuteDistinguishesExpiredPreview(t *testing.T) {
	service := newTestService(t, &recordingExecutor{}, RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")
	preview.ExpiresAt = time.Now().Add(-time.Minute)
	service.store.SavePreview(preview)

	_, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID: preview.ID,
		Confirmed: true,
	})

	if toolErr == nil || toolErr.Code != ErrPreviewExpired.Code {
		t.Fatalf("expected preview expired, got %#v", toolErr)
	}
}

func TestServicePreviewRecursivelyClonesResponseInput(t *testing.T) {
	service := newTestService(t, &recordingExecutor{}, RiskLow, true)
	input := map[string]any{
		"url": "https://example.com",
		"meta": map[string]any{
			"title": "original",
			"tags":  []any{"one"},
		},
	}

	resp, toolErr := service.Preview(PreviewRequest{
		ToolName: "browser.open_url",
		Input:    input,
		Caller:   Caller{Type: "agent", ID: "codex", Scope: "agent:codex"},
	})
	if toolErr != nil {
		t.Fatal(toolErr)
	}

	input["meta"].(map[string]any)["title"] = "mutated"
	input["meta"].(map[string]any)["tags"].([]any)[0] = "mutated"

	meta := resp.Preview.Input["meta"].(map[string]any)
	if meta["title"] != "original" {
		t.Fatalf("nested map should be cloned: %#v", resp.Preview.Input)
	}
	if meta["tags"].([]any)[0] != "one" {
		t.Fatalf("nested slice should be cloned: %#v", resp.Preview.Input)
	}
}

func TestServiceMediumRiskDoesNotWhitelistAndAlwaysRequiresConfirmation(t *testing.T) {
	service := newTestService(t, &recordingExecutor{}, RiskMedium, true)
	preview := mustPreview(t, service, "https://example.com")

	_, toolErr := service.Execute(context.Background(), ExecuteRequest{
		PreviewID:          preview.ID,
		Confirmed:          true,
		RememberForLowRisk: true,
	})
	if toolErr != nil {
		t.Fatal(toolErr)
	}

	again := mustPreview(t, service, "https://example.com")
	if again.Whitelisted || !again.RequiresConfirmation || again.AllowWhitelist {
		t.Fatalf("medium risk should not whitelist and should require confirmation: %#v", again)
	}
}

func TestServiceExecutePropagatesContextToExecutor(t *testing.T) {
	exec := &recordingExecutor{}
	service := newTestService(t, exec, RiskLow, true)
	preview := mustPreview(t, service, "https://example.com")
	ctx := context.WithValue(context.Background(), "trace", "trace-123")

	_, toolErr := service.Execute(ctx, ExecuteRequest{PreviewID: preview.ID, Confirmed: true})
	if toolErr != nil {
		t.Fatal(toolErr)
	}

	if exec.ctxValue != "trace-123" {
		t.Fatalf("ctx value = %#v, want trace-123", exec.ctxValue)
	}
}

func newTestService(t *testing.T, exec Executor, risk RiskLevel, allowWhitelist bool) *Service {
	t.Helper()
	registry := NewRegistry()
	err := registry.Register(ToolDefinition{
		Name:        "browser.open_url",
		Title:       "Open URL",
		Description: "Open a URL.",
		Category:    CategoryBrowser,
		InputSchema: Schema{Type: "object", Properties: map[string]SchemaProperty{
			"url":    {Type: "string"},
			"target": {Type: "string"},
			"meta":   {Type: "object"},
		}, Required: []string{"url"}},
		Risk:            risk,
		Permissions:     []Permission{automation.PermissionAutomation, automation.PermissionNetwork},
		SupportsPreview: true,
		AllowWhitelist:  allowWhitelist,
		Fingerprint:     func(input map[string]any) string { return stringInput(input, "url") },
		Summary:         func(input map[string]any) string { return "open " + stringInput(input, "url") },
		Executor:        exec,
	})
	if err != nil {
		t.Fatal(err)
	}
	return NewService(registry, automation.NewStore(t.TempDir()), fakePermissionChecker{status: map[automation.Permission]bool{
		automation.PermissionAutomation: true,
		automation.PermissionNetwork:    true,
	}})
}

func mustPreview(t *testing.T, service *Service, url string) automation.Preview {
	t.Helper()
	resp, toolErr := service.Preview(PreviewRequest{
		ToolName: "browser.open_url",
		Input:    map[string]any{"url": url},
		Caller:   Caller{Type: "agent", ID: "codex", Scope: "agent:codex"},
	})
	if toolErr != nil {
		t.Fatal(toolErr)
	}
	return resp.Preview
}
