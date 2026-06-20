package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ruzenie/lazy-tool/internal/assets"
	"github.com/ruzenie/lazy-tool/internal/outputcapture"
	"github.com/ruzenie/lazy-tool/internal/results"
)

func TestScreenCaptureCallbackManager_RegisterAndComplete(t *testing.T) {
	m := NewScreenCaptureCallbackManager()
	token := "test-token"
	ch := m.Register(token)

	go func() {
		m.Complete(token, ScreenCaptureResult{Text: "hello"})
	}()

	select {
	case result := <-ch:
		if result.Text != "hello" {
			t.Fatalf("expected text 'hello', got %q", result.Text)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for callback result")
	}
}

func TestScreenCaptureCallbackManager_CompleteUnknownToken(t *testing.T) {
	m := NewScreenCaptureCallbackManager()
	if m.Complete("unknown", ScreenCaptureResult{}) {
		t.Fatal("completing unknown token should return false")
	}
}

func TestScreenCaptureAdapter_HandleHelperCallback(t *testing.T) {
	m := NewScreenCaptureCallbackManager()
	adapter := NewScreenCaptureAdapter("", "", m, nil)
	token := "callback-token"
	ch := m.Register(token)

	payload := HelperCallbackPayload{
		Token:     token,
		PreviewID: "preview-1",
		Result:    ScreenCaptureResult{Text: "captured text", ImagePath: "/tmp/img.png", MIMEType: "image/png"},
	}
	body, _ := json.Marshal(payload)
	if err := adapter.HandleHelperCallback(bytes.NewReader(body)); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	select {
	case result := <-ch:
		if result.Text != "captured text" {
			t.Fatalf("expected 'captured text', got %q", result.Text)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for callback")
	}
}

func TestScreenCaptureAdapter_HandleHelperCallbackMissingToken(t *testing.T) {
	adapter := NewScreenCaptureAdapter("", "", NewScreenCaptureCallbackManager(), nil)
	payload := HelperCallbackPayload{PreviewID: "preview-1", Result: ScreenCaptureResult{Text: "x"}}
	body, _ := json.Marshal(payload)
	if err := adapter.HandleHelperCallback(bytes.NewReader(body)); err == nil {
		t.Fatal("expected error for missing token")
	}
}

func TestScreenCaptureAdapter_Execute_WithMockHelper(t *testing.T) {
	dir := t.TempDir()
	helperPath := filepath.Join(dir, "mock-helper")
	// Mock helper writes the callback payload to stdout, matching the packaged
	// IPC path where the backend is not reachable over TCP.
	script := `#!/bin/bash
while [ $# -gt 0 ]; do
  case "$1" in
    --stdout) STDOUT_MODE="1" ;;
    --token) TOKEN="$2"; shift ;;
    --preview-id) PREVIEW_ID="$2"; shift ;;
    --output-dir) OUTPUT_DIR="$2"; shift ;;
  esac
  shift
done
if [ "$STDOUT_MODE" != "1" ]; then
  echo "missing --stdout" >&2
  exit 2
fi
IMAGE_PATH="$OUTPUT_DIR/mock.png"
printf '\x89PNG\r\n\x1a\n' > "$IMAGE_PATH"
printf '{"token":"%s","preview_id":"%s","result":{"text":"mock ocr","image_path":"%s","mime_type":"image/png"}}' "$TOKEN" "$PREVIEW_ID" "$IMAGE_PATH"
`
	if err := os.WriteFile(helperPath, []byte(script), 0o755); err != nil {
		t.Fatalf("failed to write mock helper: %v", err)
	}

	assets := &mockAssetRegistrar{}
	results := &mockResultStore{}
	capture := outputcapture.NewService(outputcapture.Options{Assets: assets, Results: results})
	callbacks := NewScreenCaptureCallbackManager()
	adapter := NewScreenCaptureAdapter(helperPath, "", callbacks, capture)
	adapter.timeout = 5 * time.Second

	preview := Preview{
		ID:     "preview-1",
		Action: "macos.ocr",
		Risk:   RiskHigh,
	}
	receipt, err := adapter.Execute(context.Background(), preview)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.Status != "success" {
		t.Fatalf("expected success status, got %q (%s)", receipt.Status, receipt.Error)
	}
	if !strings.Contains(receipt.Summary, "OCR") {
		t.Fatalf("expected OCR summary, got %q", receipt.Summary)
	}
	if len(assets.calls) != 1 {
		t.Fatalf("expected 1 asset registration, got %d", len(assets.calls))
	}
	if len(results.calls) != 1 {
		t.Fatalf("expected 1 result store call, got %d", len(results.calls))
	}
}

func TestScreenCaptureAdapter_Execute_ReadsHelperStdout(t *testing.T) {
	dir := t.TempDir()
	helperPath := filepath.Join(dir, "stdout-helper")
	script := `#!/bin/bash
STDOUT_MODE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --stdout) STDOUT_MODE="1" ;;
    --token) TOKEN="$2"; shift ;;
    --preview-id) PREVIEW_ID="$2"; shift ;;
    --output-dir) OUTPUT_DIR="$2"; shift ;;
  esac
  shift
done
if [ "$STDOUT_MODE" != "1" ]; then
  echo "missing --stdout" >&2
  exit 2
fi
IMAGE_PATH="$OUTPUT_DIR/stdout.png"
printf '\x89PNG\r\n\x1a\n' > "$IMAGE_PATH"
printf '{"token":"%s","preview_id":"%s","result":{"text":"stdout ocr","image_path":"%s","mime_type":"image/png"}}' "$TOKEN" "$PREVIEW_ID" "$IMAGE_PATH"
`
	if err := os.WriteFile(helperPath, []byte(script), 0o755); err != nil {
		t.Fatalf("failed to write stdout helper: %v", err)
	}

	assets := &mockAssetRegistrar{}
	results := &mockResultStore{}
	capture := outputcapture.NewService(outputcapture.Options{Assets: assets, Results: results})
	adapter := NewScreenCaptureAdapter(helperPath, "", NewScreenCaptureCallbackManager(), capture)
	adapter.timeout = 2 * time.Second

	receipt, err := adapter.Execute(context.Background(), Preview{
		ID:     "preview-stdout",
		Action: "macos.ocr",
		Risk:   RiskHigh,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if receipt.Status != "success" {
		t.Fatalf("expected success status, got %q (%s)", receipt.Status, receipt.Error)
	}
	if !strings.Contains(receipt.Summary, "OCR") {
		t.Fatalf("expected OCR summary, got %q", receipt.Summary)
	}
	if len(assets.calls) != 1 || len(results.calls) != 1 {
		t.Fatalf("expected image and text capture, assets=%d results=%d", len(assets.calls), len(results.calls))
	}
}

func TestScreenCaptureAdapter_Execute_HelperNotFound(t *testing.T) {
	adapter := NewScreenCaptureAdapter("/nonexistent/helper", "", NewScreenCaptureCallbackManager(), nil)
	adapter.timeout = 1 * time.Second
	preview := Preview{ID: "preview-1", Action: "macos.ocr"}
	_, err := adapter.Execute(context.Background(), preview)
	if err == nil {
		t.Fatal("expected error when helper is missing")
	}
}

func TestScreenCaptureAdapter_Execute_Timeout(t *testing.T) {
	dir := t.TempDir()
	helperPath := filepath.Join(dir, "slow-helper")
	script := `#!/bin/bash
sleep 60
`
	if err := os.WriteFile(helperPath, []byte(script), 0o755); err != nil {
		t.Fatalf("failed to write slow helper: %v", err)
	}

	capture := outputcapture.NewService(outputcapture.Options{})
	adapter := NewScreenCaptureAdapter(helperPath, "", NewScreenCaptureCallbackManager(), capture)
	adapter.timeout = 100 * time.Millisecond
	preview := Preview{ID: "preview-1", Action: "macos.ocr"}
	receipt, err := adapter.Execute(context.Background(), preview)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline exceeded, got %v", err)
	}
	if receipt.Status != "failed" {
		t.Fatalf("expected failed status, got %q", receipt.Status)
	}
}

type mockAssetRegistrar struct {
	calls []assets.GeneratedAssetRequest
}

func (m *mockAssetRegistrar) RegisterGeneratedAsset(_ context.Context, req assets.GeneratedAssetRequest) (assets.GeneratedAssetResult, error) {
	m.calls = append(m.calls, req)
	return assets.GeneratedAssetResult{Asset: assets.Asset{ID: "asset-1"}}, nil
}

type mockResultStore struct {
	calls []results.CreateRequest
}

func (m *mockResultStore) Create(_ context.Context, req results.CreateRequest) (results.Record, error) {
	m.calls = append(m.calls, req)
	return results.Record{ID: "result-1"}, nil
}
