package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type chromeHeadlessRenderer struct {
	executable string
	timeout    time.Duration
}

func defaultBrowserRenderer() browserRenderClient {
	if executable := findBrowserRendererExecutable(); executable != "" {
		return chromeHeadlessRenderer{executable: executable, timeout: 15 * time.Second}
	}
	return nil
}

func findBrowserRendererExecutable() string {
	if executable := usableExecutable(os.Getenv("LAZYTOOL_BROWSER_RENDERER_PATH")); executable != "" {
		return executable
	}
	for _, path := range browserRendererCandidates() {
		if executable := usableExecutable(path); executable != "" {
			return executable
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "chrome", "msedge"} {
		if executable, err := exec.LookPath(name); err == nil {
			return executable
		}
	}
	return ""
}

func browserRendererCandidates() []string {
	return []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		filepath.Join(os.Getenv("HOME"), "Applications/Google Chrome.app/Contents/MacOS/Google Chrome"),
		filepath.Join(os.Getenv("HOME"), "Applications/Chromium.app/Contents/MacOS/Chromium"),
	}
}

func usableExecutable(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return ""
	}
	if info.Mode()&0o111 == 0 {
		return ""
	}
	return path
}

func (r chromeHeadlessRenderer) Render(ctx context.Context, rawURL string) (renderedPage, error) {
	rawURL = strings.TrimSpace(rawURL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return renderedPage{}, errors.New("invalid URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return renderedPage{}, errors.New("unsupported URL scheme")
	}
	executable := strings.TrimSpace(r.executable)
	if executable == "" {
		return renderedPage{}, errors.New("browser renderer unavailable")
	}
	timeout := r.timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	profileDir, err := os.MkdirTemp("", "lazytool-browser-render-*")
	if err != nil {
		return renderedPage{}, err
	}
	defer os.RemoveAll(profileDir)

	args := []string{
		"--headless",
		"--disable-gpu",
		"--disable-background-networking",
		"--disable-extensions",
		"--disable-dev-shm-usage",
		"--no-first-run",
		"--no-default-browser-check",
		"--run-all-compositor-stages-before-draw",
		"--virtual-time-budget=5000",
		"--user-data-dir=" + profileDir,
		"--dump-dom",
		rawURL,
	}
	cmd := exec.CommandContext(runCtx, executable, args...)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if runCtx.Err() != nil {
			return renderedPage{}, runCtx.Err()
		}
		details := strings.TrimSpace(stderr.String())
		if details != "" {
			return renderedPage{}, fmt.Errorf("browser render command failed: %w: %s", err, clampResearchText(details, 300))
		}
		return renderedPage{}, fmt.Errorf("browser render command failed: %w", err)
	}
	htmlBody := strings.TrimSpace(stdout.String())
	if htmlBody == "" {
		return renderedPage{}, errors.New("browser render returned empty DOM")
	}
	text := extractReadableText(htmlBody)
	return renderedPage{
		URL:     rawURL,
		Title:   extractHTMLTitle(htmlBody),
		HTML:    htmlBody,
		Text:    text,
		Snippet: clampResearchText(text, 260),
	}, nil
}
