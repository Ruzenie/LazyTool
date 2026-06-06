package search

import (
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
	Run(ctx context.Context, name string, args []string, onLine func(string) bool) error
}

type SpotlightSearchOptions struct {
	AllowedRoots []string
}

type spotlightSearchProvider struct {
	runner       spotlightCommandRunner
	allowedRoots []string
}

func newSpotlightSearchProvider(runner spotlightCommandRunner, options SpotlightSearchOptions) *spotlightSearchProvider {
	return &spotlightSearchProvider{
		runner:       runner,
		allowedRoots: normalizeSpotlightAllowedRoots(options.AllowedRoots),
	}
}

func newSpotlightSearchProviderForTest(runner spotlightCommandRunner, allowedRoots []string) *spotlightSearchProvider {
	return newSpotlightSearchProvider(runner, SpotlightSearchOptions{AllowedRoots: allowedRoots})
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
	if len(p.allowedRoots) == 0 {
		return []LocalFileSearchResult{}, nil
	}
	results := make([]LocalFileSearchResult, 0, limit)
	seen := map[string]bool{}
	err := p.runner.Run(ctx, "mdfind", spotlightMDFindArgs(query, p.allowedRoots), func(line string) bool {
		path, ok := normalizeSpotlightPath(line)
		if !ok || seen[path] || !shouldKeepSpotlightPath(path, p.allowedRoots) {
			return true
		}
		seen[path] = true
		results = append(results, spotlightResult(path))
		return len(results) < limit
	})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	return results, nil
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

func spotlightMDFindArgs(query string, allowedRoots []string) []string {
	args := make([]string, 0, len(allowedRoots)*2+2)
	for _, root := range allowedRoots {
		args = append(args, "-onlyin", root)
	}
	return append(args, "-name", query)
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

func shouldKeepSpotlightPath(path string, allowedRoots []string) bool {
	clean := filepath.Clean(path)
	if !isSpotlightAllowedPath(clean, allowedRoots) {
		return false
	}
	if isSecretLikePath(clean) {
		return false
	}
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
		if isSpotlightSkippedPathSegment(part) || isSpotlightSensitivePathSegment(part) {
			return false
		}
	}
	return true
}

func normalizeSpotlightAllowedRoots(roots []string) []string {
	if len(roots) == 0 {
		roots = defaultSpotlightAllowedRootCandidates()
	}
	out := make([]string, 0, len(roots))
	seen := map[string]bool{}
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		abs = filepath.Clean(abs)
		info, err := os.Stat(abs)
		if err != nil || !info.IsDir() || seen[abs] {
			continue
		}
		seen[abs] = true
		out = append(out, abs)
	}
	return out
}

func defaultSpotlightAllowedRootCandidates() []string {
	roots := []string{}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		roots = append(roots, home)
	}
	roots = append(roots, "/Applications", "/Users/Shared", "/Volumes")
	return roots
}

func isSpotlightAllowedPath(path string, allowedRoots []string) bool {
	for _, root := range allowedRoots {
		if path == root || strings.HasPrefix(path, root+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

func isSpotlightSkippedPathSegment(name string) bool {
	switch strings.ToLower(name) {
	case ".git", "node_modules", ".build", "build", "dist", "target", "deriveddata", "derivedsources":
		return true
	default:
		return false
	}
}

func isSpotlightSensitivePathSegment(name string) bool {
	switch strings.ToLower(name) {
	case ".env", ".ssh", ".gnupg", ".aws", ".azure", ".kube", "keychains":
		return true
	default:
		return false
	}
}
