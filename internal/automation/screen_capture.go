package automation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ruzenie/lazy-tool/internal/outputcapture"
)

// OCRBlock captures a single recognised text region with its position and
// confidence. Positions are normalised to the image size.
type OCRBlock struct {
	Text       string  `json:"text"`
	Confidence float64 `json:"confidence"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Width      float64 `json:"width"`
	Height     float64 `json:"height"`
}

// ScreenCaptureResult carries the output of the native OCR helper.
type ScreenCaptureResult struct {
	Text       string     `json:"text"`
	Tags       []string   `json:"tags,omitempty"`
	Scenes     []string   `json:"scenes,omitempty"`
	Barcodes   []string   `json:"barcodes,omitempty"`
	Rectangles int        `json:"rectangles,omitempty"`
	Faces      int        `json:"faces,omitempty"`
	OCRBlocks  []OCRBlock `json:"ocr_blocks,omitempty"`
	ImagePath  string     `json:"image_path"`
	MIMEType   string     `json:"mime_type"`
}

// ImageUnderstanding is a structured, text-only representation of an image
// produced by local Vision framework analysis. It is used to let non-multimodal
// language models reason about image contents.
type ImageUnderstanding struct {
	Text       string
	Tags       []string
	Scenes     []string
	Barcodes   []string
	Rectangles int
	Faces      int
	OCRBlocks  []OCRBlock
}

// ScreenCaptureCallbackManager matches asynchronous HTTP callbacks from the
// native helper back to the goroutine waiting inside ScreenCaptureAdapter.
type ScreenCaptureCallbackManager struct {
	mu      sync.Mutex
	pending map[string]chan ScreenCaptureResult
}

func NewScreenCaptureCallbackManager() *ScreenCaptureCallbackManager {
	return &ScreenCaptureCallbackManager{pending: make(map[string]chan ScreenCaptureResult)}
}

// Register reserves a token and returns a channel that will receive the result.
func (m *ScreenCaptureCallbackManager) Register(token string) <-chan ScreenCaptureResult {
	ch := make(chan ScreenCaptureResult, 1)
	m.mu.Lock()
	m.pending[token] = ch
	m.mu.Unlock()
	return ch
}

// Complete delivers a result for token. It returns false if the token is unknown.
func (m *ScreenCaptureCallbackManager) Complete(token string, result ScreenCaptureResult) bool {
	m.mu.Lock()
	ch, ok := m.pending[token]
	if ok {
		delete(m.pending, token)
	}
	m.mu.Unlock()
	if !ok {
		return false
	}
	ch <- result
	return true
}

// ScreenCaptureAdapter executes macos.ocr by invoking the native Swift helper.
// The helper captures the screen, runs Vision OCR, and POSTs the result back to
// the Go backend via HTTP.
type ScreenCaptureAdapter struct {
	helperPath string
	baseURL    string
	client     *http.Client
	timeout    time.Duration
	callbacks  *ScreenCaptureCallbackManager
	capture    *outputcapture.Service
}

// NewScreenCaptureAdapter creates an adapter. helperPath points to the native
// Swift helper binary; baseURL is the Go backend address used for the callback.
func NewScreenCaptureAdapter(
	helperPath string,
	baseURL string,
	callbacks *ScreenCaptureCallbackManager,
	capture *outputcapture.Service,
) *ScreenCaptureAdapter {
	return &ScreenCaptureAdapter{
		helperPath: helperPath,
		baseURL:    strings.TrimRight(baseURL, "/"),
		client:     &http.Client{Timeout: 10 * time.Second},
		timeout:    30 * time.Second,
		callbacks:  callbacks,
		capture:    capture,
	}
}

// Execute runs the OCR helper and waits for its HTTP callback.
func (a *ScreenCaptureAdapter) Execute(ctx context.Context, preview Preview) (Receipt, error) {
	start := time.Now()
	receipt := Receipt{
		ID:        fmt.Sprintf("automation-%d", start.UnixNano()),
		PreviewID: preview.ID,
		Action:    preview.Action,
		Target:    preview.Target,
		DeviceID:  preview.DeviceID,
		Risk:      preview.Risk,
		CreatedAt: time.Now(),
	}

	if a == nil || a.capture == nil {
		receipt.Status = "failed"
		receipt.Summary = "output capture service is not configured"
		receipt.Error = receipt.Summary
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, errors.New(receipt.Summary)
	}

	helperPath := strings.TrimSpace(a.helperPath)
	if helperPath == "" {
		helperPath = findScreenCaptureHelper()
	}
	if helperPath == "" {
		receipt.Status = "failed"
		receipt.Summary = "screen capture helper not found"
		receipt.Error = receipt.Summary
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, errors.New(receipt.Summary)
	}
	if _, err := os.Stat(helperPath); err != nil {
		receipt.Status = "failed"
		receipt.Summary = fmt.Sprintf("screen capture helper not found at %s", helperPath)
		receipt.Error = receipt.Summary
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, errors.New(receipt.Summary)
	}

	token := fmt.Sprintf("ocr-%d", start.UnixNano())
	resultCh := a.callbacks.Register(token)

	outputDir, err := os.MkdirTemp("", "lazy-tool-ocr-")
	if err != nil {
		receipt.Status = "failed"
		receipt.Summary = "failed to create temp directory"
		receipt.Error = err.Error()
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, err
	}
	defer os.RemoveAll(outputDir)

	callbackURL := fmt.Sprintf("%s/api/automation/ocr-callback", a.baseURL)
	args := []string{
		"--callback-url", callbackURL,
		"--token", token,
		"--preview-id", preview.ID,
		"--output-dir", outputDir,
	}
	if mode := strings.TrimSpace(preview.Parameters["mode"]); mode != "" {
		args = append(args, "--mode", mode)
	}
	if lang := strings.TrimSpace(preview.Parameters["lang"]); lang != "" {
		args = append(args, "--lang", lang)
	}

	cmd := exec.CommandContext(ctx, helperPath, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		a.callbacks.Complete(token, ScreenCaptureResult{}) // unblock
		receipt.Status = "failed"
		receipt.Summary = fmt.Sprintf("failed to start screen capture helper: %v", err)
		receipt.Error = receipt.Summary
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	var result ScreenCaptureResult
	select {
	case result = <-resultCh:
	case <-waitCtx.Done():
		_ = cmd.Process.Kill()
		a.callbacks.Complete(token, ScreenCaptureResult{}) // unblock
		receipt.Status = "failed"
		receipt.Summary = "screen capture timed out or was cancelled"
		receipt.Error = receipt.Summary
		receipt.DurationMS = time.Since(start).Milliseconds()
		return receipt, waitCtx.Err()
	}

	if result.ImagePath != "" {
		captureResult := a.capture.Capture(ctx, outputcapture.Request{
			Type:         outputcapture.OutputTypeImage,
			Title:        fmt.Sprintf("OCR capture %s", preview.ID),
			OriginalPath: result.ImagePath,
			MIMEType:     result.MIMEType,
			Source: outputcapture.Source{
				Type:   outputcapture.SourceTypeAgent,
				ID:     preview.ID,
				RunID:  preview.Parameters["run_id"],
				NodeID: preview.Parameters["node_id"],
			},
			Metadata: map[string]string{
				"preview_id": preview.ID,
				"action":     preview.Action,
			},
		})
		if captureResult.Status != outputcapture.StatusStored {
			// Non-fatal: still return the text below.
			receipt.Error = fmt.Sprintf("failed to store captured image: %s", captureResult.Error)
		}
	}

	if strings.TrimSpace(result.Text) != "" {
		textResult := a.capture.Capture(ctx, outputcapture.Request{
			Type:    outputcapture.OutputTypeText,
			Title:   fmt.Sprintf("OCR text %s", preview.ID),
			Content: result.Text,
			Summary: truncateString(result.Text, 200),
			Source: outputcapture.Source{
				Type:   outputcapture.SourceTypeAgent,
				ID:     preview.ID,
				RunID:  preview.Parameters["run_id"],
				NodeID: preview.Parameters["node_id"],
			},
			Metadata: map[string]string{
				"preview_id": preview.ID,
				"action":     preview.Action,
			},
		})
		if textResult.Status == outputcapture.StatusStored {
			receipt.Status = "success"
			receipt.Summary = fmt.Sprintf("OCR 完成，识别到 %d 个字符", len([]rune(result.Text)))
		} else {
			receipt.Status = "failed"
			receipt.Summary = fmt.Sprintf("OCR 成功但保存文本失败: %s", textResult.Error)
			receipt.Error = textResult.Error
		}
	} else {
		receipt.Status = "success"
		receipt.Summary = "OCR 完成，未识别到文字"
	}

	receipt.DurationMS = time.Since(start).Milliseconds()
	return receipt, nil
}

// RecognizeImage writes the provided image bytes to a temporary file and runs
// the native OCR helper against it. It returns the recognized text.
func (a *ScreenCaptureAdapter) RecognizeImage(ctx context.Context, imageData []byte, languages []string) (string, error) {
	if a == nil {
		return "", errors.New("screen capture adapter is not configured")
	}

	helperPath := strings.TrimSpace(a.helperPath)
	if helperPath == "" {
		helperPath = findScreenCaptureHelper()
	}
	if helperPath == "" {
		return "", errors.New("screen capture helper not found")
	}
	if _, err := os.Stat(helperPath); err != nil {
		return "", fmt.Errorf("screen capture helper not found at %s: %w", helperPath, err)
	}

	outputDir, err := os.MkdirTemp("", "lazy-tool-ocr-img-")
	if err != nil {
		return "", fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer os.RemoveAll(outputDir)

	imagePath := filepath.Join(outputDir, "input.png")
	if err := os.WriteFile(imagePath, imageData, 0644); err != nil {
		return "", fmt.Errorf("failed to write image file: %w", err)
	}

	token := fmt.Sprintf("ocr-img-%d", time.Now().UnixNano())
	resultCh := a.callbacks.Register(token)

	callbackURL := fmt.Sprintf("%s/api/automation/ocr-callback", a.baseURL)
	args := []string{
		"--callback-url", callbackURL,
		"--token", token,
		"--preview-id", token,
		"--output-dir", outputDir,
		"--image-path", imagePath,
	}
	if len(languages) > 0 {
		args = append(args, "--lang", strings.Join(languages, ","))
	}

	cmd := exec.CommandContext(ctx, helperPath, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		a.callbacks.Complete(token, ScreenCaptureResult{})
		return "", fmt.Errorf("failed to start screen capture helper: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	select {
	case result := <-resultCh:
		return strings.TrimSpace(result.Text), nil
	case <-waitCtx.Done():
		_ = cmd.Process.Kill()
		a.callbacks.Complete(token, ScreenCaptureResult{})
		return "", fmt.Errorf("OCR timed out or was cancelled: %w", waitCtx.Err())
	}
}

// UnderstandImage runs local Vision analysis (OCR, image classification,
// barcodes, rectangles, faces) on the provided image bytes and returns a
// structured, text-only understanding. This lets non-multimodal providers
// reason about images without calling a remote vision model.
func (a *ScreenCaptureAdapter) UnderstandImage(ctx context.Context, imageData []byte, languages []string) (ImageUnderstanding, error) {
	if a == nil {
		return ImageUnderstanding{}, errors.New("screen capture adapter is not configured")
	}

	helperPath := strings.TrimSpace(a.helperPath)
	if helperPath == "" {
		helperPath = findScreenCaptureHelper()
	}
	if helperPath == "" {
		return ImageUnderstanding{}, errors.New("screen capture helper not found")
	}
	if _, err := os.Stat(helperPath); err != nil {
		return ImageUnderstanding{}, fmt.Errorf("screen capture helper not found at %s: %w", helperPath, err)
	}

	outputDir, err := os.MkdirTemp("", "lazy-tool-understand-img-")
	if err != nil {
		return ImageUnderstanding{}, fmt.Errorf("failed to create temp directory: %w", err)
	}
	defer os.RemoveAll(outputDir)

	imagePath := filepath.Join(outputDir, "input.png")
	if err := os.WriteFile(imagePath, imageData, 0644); err != nil {
		return ImageUnderstanding{}, fmt.Errorf("failed to write image file: %w", err)
	}

	token := fmt.Sprintf("understand-img-%d", time.Now().UnixNano())
	resultCh := a.callbacks.Register(token)

	callbackURL := fmt.Sprintf("%s/api/automation/ocr-callback", a.baseURL)
	args := []string{
		"--callback-url", callbackURL,
		"--token", token,
		"--preview-id", token,
		"--output-dir", outputDir,
		"--image-path", imagePath,
		"--mode", "understand",
	}
	if len(languages) > 0 {
		args = append(args, "--lang", strings.Join(languages, ","))
	}

	cmd := exec.CommandContext(ctx, helperPath, args...)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		a.callbacks.Complete(token, ScreenCaptureResult{})
		return ImageUnderstanding{}, fmt.Errorf("failed to start screen capture helper: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()

	select {
	case result := <-resultCh:
		return ImageUnderstanding{
			Text:       strings.TrimSpace(result.Text),
			Tags:       result.Tags,
			Scenes:     result.Scenes,
			Barcodes:   result.Barcodes,
			Rectangles: result.Rectangles,
			Faces:      result.Faces,
			OCRBlocks:  result.OCRBlocks,
		}, nil
	case <-waitCtx.Done():
		_ = cmd.Process.Kill()
		a.callbacks.Complete(token, ScreenCaptureResult{})
		return ImageUnderstanding{}, fmt.Errorf("image understanding timed out or was cancelled: %w", waitCtx.Err())
	}
}

// HandleCallback parses the helper's HTTP callback and delivers the result to
// the waiting adapter. It is typically invoked by the HTTP handler.
func (a *ScreenCaptureAdapter) HandleCallback(token string, body io.Reader) error {
	if a == nil || a.callbacks == nil {
		return errors.New("callback manager is not configured")
	}
	var result ScreenCaptureResult
	if err := json.NewDecoder(body).Decode(&result); err != nil {
		return fmt.Errorf("invalid callback body: %w", err)
	}
	if !a.callbacks.Complete(token, result) {
		return errors.New("unknown or expired callback token")
	}
	return nil
}

// HelperCallbackPayload is the JSON body expected from the Swift helper.
type HelperCallbackPayload struct {
	Token     string              `json:"token"`
	PreviewID string              `json:"preview_id"`
	Result    ScreenCaptureResult `json:"result"`
}

// HandleHelperCallback decodes the full callback payload (token nested in body)
// and delivers it to the adapter.
func (a *ScreenCaptureAdapter) HandleHelperCallback(body io.Reader) error {
	var payload HelperCallbackPayload
	if err := json.NewDecoder(body).Decode(&payload); err != nil {
		return fmt.Errorf("invalid callback payload: %w", err)
	}
	if strings.TrimSpace(payload.Token) == "" {
		return errors.New("missing callback token")
	}
	if a == nil || a.callbacks == nil {
		return errors.New("callback manager is not configured")
	}
	if !a.callbacks.Complete(payload.Token, payload.Result) {
		return errors.New("unknown or expired callback token")
	}
	return nil
}

func findScreenCaptureHelper() string {
	candidates := []string{}
	if execPath, err := os.Executable(); err == nil && execPath != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(execPath), "LazyToolScreenCapture"))
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		candidates = append(candidates,
			filepath.Join(wd, "LazyToolScreenCapture"),
			filepath.Join(wd, "macos", ".build", "arm64-apple-macosx", "debug", "LazyToolScreenCapture"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates, filepath.Join(home, "LazyToolScreenCapture"))
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

func truncateString(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "..."
}
