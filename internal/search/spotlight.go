package search

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const spotlightSource = "spotlight"

// ErrSpotlightUnsupported is returned by the fallback provider on platforms
// where Spotlight's mdfind command is unavailable.
var ErrSpotlightUnsupported = errors.New("spotlight local file search is unsupported on this platform")

type LocalFileSearchProvider interface {
	Search(ctx context.Context, query string, limit int) ([]LocalFileSearchResult, error)
}

type LocalFileSearchResult struct {
	Title     string    `json:"title"`
	Path      string    `json:"path"`
	URI       string    `json:"uri"`
	Snippet   string    `json:"snippet"`
	UpdatedAt time.Time `json:"updated_at"`
	Source    string    `json:"source"`
}

type spotlightCommandRunner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type spotlightSearchProvider struct {
	runner spotlightCommandRunner
}

func newSpotlightSearchProviderForTest(runner spotlightCommandRunner) *spotlightSearchProvider {
	return &spotlightSearchProvider{runner: runner}
}

func (p *spotlightSearchProvider) Search(ctx context.Context, query string, limit int) ([]LocalFileSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []LocalFileSearchResult{}, nil
	}
	limit = normalizeSpotlightLimit(limit)
	if p.runner == nil {
		return nil, errors.New("spotlight command runner is unavailable")
	}
	out, err := p.runner.Run(ctx, "mdfind", "-name", query)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	return parseSpotlightMDFindOutput(out, limit), nil
}

func normalizeSpotlightLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 200 {
		return 200
	}
	return limit
}

func parseSpotlightMDFindOutput(out []byte, limit int) []LocalFileSearchResult {
	limit = normalizeSpotlightLimit(limit)
	results := make([]LocalFileSearchResult, 0, limit)
	seen := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		path, ok := normalizeSpotlightPath(scanner.Text())
		if !ok || seen[path] || !shouldKeepSpotlightPath(path) {
			continue
		}
		seen[path] = true
		results = append(results, spotlightResult(path))
		if len(results) >= limit {
			break
		}
	}
	return results
}

func normalizeSpotlightPath(raw string) (string, bool) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", false
	}
	lower := strings.ToLower(path)
	if lower == "(null)" || strings.HasPrefix(lower, "mdfind:") {
		return "", false
	}
	if !filepath.IsAbs(path) {
		return "", false
	}
	return filepath.Clean(path), true
}

func spotlightResult(path string) LocalFileSearchResult {
	title := filepath.Base(path)
	updatedAt := time.Time{}
	if info, err := os.Stat(path); err == nil {
		updatedAt = info.ModTime()
	}
	return LocalFileSearchResult{
		Title:     title,
		Path:      path,
		URI:       fileURI(path),
		Snippet:   path,
		UpdatedAt: updatedAt,
		Source:    spotlightSource,
	}
}

func shouldKeepSpotlightPath(path string) bool {
	clean := filepath.Clean(path)
	slashed := filepath.ToSlash(clean)
	if slashed == "/System" || strings.HasPrefix(slashed, "/System/") {
		return false
	}
	if slashed == "/Library" || strings.HasPrefix(slashed, "/Library/") {
		return false
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		cacheRoot := filepath.ToSlash(filepath.Join(home, "Library", "Caches"))
		if slashed == cacheRoot || strings.HasPrefix(slashed, cacheRoot+"/") {
			return false
		}
	}
	parts := strings.Split(strings.Trim(slashed, "/"), "/")
	for _, part := range parts {
		if isSpotlightSkippedPathSegment(part) {
			return false
		}
	}
	return true
}

func isSpotlightSkippedPathSegment(name string) bool {
	switch strings.ToLower(name) {
	case ".git", "node_modules", ".build", "build", "dist", "target", "deriveddata", "derivedsources":
		return true
	default:
		return false
	}
}
