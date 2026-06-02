package search

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FSSandbox restricts all filesystem reads to a fixed set of allowed roots.
// It is the security boundary for agentic search: the AI loop may only ever
// list, search, and read files that resolve inside one of these roots, and
// secret-bearing files are never returned regardless of location.
type FSSandbox struct {
	roots []string
}

// NewFSSandbox builds a sandbox from the given root directories. Each root is
// made absolute and symlink-resolved so containment checks cannot be bypassed
// via "..", symlinks, or relative paths. Empty/invalid roots are dropped.
func NewFSSandbox(roots []string) *FSSandbox {
	seen := map[string]bool{}
	clean := make([]string, 0, len(roots))
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			continue
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			abs = resolved
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		clean = append(clean, abs)
	}
	sort.Strings(clean)
	return &FSSandbox{roots: clean}
}

// Roots returns the resolved allowed roots.
func (s *FSSandbox) Roots() []string { return append([]string(nil), s.roots...) }

// ErrOutsideSandbox is returned when a requested path resolves outside every
// allowed root.
var ErrOutsideSandbox = errors.New("path is outside the search sandbox")

// resolve cleans and absolutizes a requested path, then verifies it is
// contained within one of the allowed roots. It resolves symlinks on the
// existing portion of the path to defeat symlink-escape attempts.
func (s *FSSandbox) resolve(requested string) (string, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		// An empty path means "the first root".
		if len(s.roots) == 0 {
			return "", ErrOutsideSandbox
		}
		return s.roots[0], nil
	}
	abs := requested
	if !filepath.IsAbs(abs) {
		// Relative paths are interpreted against the roots. With multiple roots
		// (e.g. a user folder source plus LazyTool's own project root), prefer
		// the root under which the path actually exists, so project-relative
		// lookups resolve to the right tree instead of always the first root.
		if len(s.roots) == 0 {
			return "", ErrOutsideSandbox
		}
		candidate := ""
		for _, root := range s.roots {
			joined := filepath.Clean(filepath.Join(root, requested))
			if !s.contains(joined) {
				continue
			}
			if candidate == "" {
				candidate = joined
			}
			if _, err := os.Lstat(joined); err == nil {
				candidate = joined
				break
			}
		}
		if candidate == "" {
			candidate = filepath.Join(s.roots[0], requested)
		}
		abs = candidate
	}
	abs = filepath.Clean(abs)
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	if !s.contains(abs) {
		return "", ErrOutsideSandbox
	}
	return abs, nil
}

// contains reports whether abs is one of the roots or nested within one.
func (s *FSSandbox) contains(abs string) bool {
	for _, root := range s.roots {
		if abs == root {
			return true
		}
		if strings.HasPrefix(abs, root+string(os.PathSeparator)) {
			return true
		}
	}
	return false
}

// isSecretLikePath reports whether a file is likely to hold credentials and
// must never be returned to the AI loop, even if it lives inside the sandbox.
func isSecretLikePath(name string) bool {
	lower := strings.ToLower(filepath.Base(name))
	if strings.HasPrefix(lower, ".env") {
		return true
	}
	switch lower {
	case "credentials", "credentials.json", "secrets.json", "secrets.yaml", "secrets.yml",
		"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", ".netrc", ".pgpass", ".htpasswd":
		return true
	}
	switch strings.ToLower(filepath.Ext(lower)) {
	case ".pem", ".key", ".p12", ".pfx", ".keystore", ".jks":
		return true
	}
	if strings.Contains(lower, "secret") || strings.Contains(lower, "credential") {
		return true
	}
	return false
}

// DirEntry is one item returned by ListDir.
type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"is_dir"`
	Size  int64  `json:"size,omitempty"`
}

// ListDir returns the (sandboxed) immediate children of a directory. Skipped
// build/dependency directories and secret files are omitted.
func (s *FSSandbox) ListDir(dir string) ([]DirEntry, error) {
	abs, err := s.resolve(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}
	out := make([]DirEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() {
			if ShouldSkipDirName(name) {
				continue
			}
		} else if isSecretLikePath(name) {
			continue
		}
		item := DirEntry{Name: name, Path: filepath.Join(abs, name), IsDir: entry.IsDir()}
		if info, err := entry.Info(); err == nil && !entry.IsDir() {
			item.Size = info.Size()
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// FindFiles walks the sandbox roots (or a sub-path within them) and returns
// files and directories whose name or relative path contains every search
// term (case-insensitive). Results are capped by limit.
func (s *FSSandbox) FindFiles(query string, limit int) ([]DirEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	terms := fileMatchTerms(query)
	out := []DirEntry{}
	for _, root := range s.roots {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := entry.Name()
			if entry.IsDir() {
				if path != root && ShouldSkipDirName(name) {
					return filepath.SkipDir
				}
			} else if isSecretLikePath(name) {
				return nil
			}
			rel := path
			if r, err := filepath.Rel(root, path); err == nil {
				rel = r
			}
			if matchesAllTerms(filepath.ToSlash(rel), terms) {
				item := DirEntry{Name: name, Path: path, IsDir: entry.IsDir()}
				if info, err := entry.Info(); err == nil && !entry.IsDir() {
					item.Size = info.Size()
				}
				out = append(out, item)
				if len(out) >= limit {
					return filepath.SkipAll
				}
			}
			return nil
		})
		if err != nil {
			return out, err
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func fileMatchTerms(query string) []string {
	fields := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == '/' || r == '\\'
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func matchesAllTerms(haystack string, terms []string) bool {
	if len(terms) == 0 {
		return false
	}
	lower := strings.ToLower(haystack)
	for _, term := range terms {
		if !strings.Contains(lower, term) {
			return false
		}
	}
	return true
}

const maxReadBytes = 64 * 1024

// ReadFile returns the (sandboxed) contents of a text-like file, capped at
// maxReadBytes. Secret files and non-text files are refused.
func (s *FSSandbox) ReadFile(path string) (string, error) {
	abs, err := s.resolve(path)
	if err != nil {
		return "", err
	}
	if isSecretLikePath(abs) {
		return "", ErrOutsideSandbox
	}
	if !IsTextLikePath(abs) {
		return "", errors.New("file is not a readable text file")
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("path is a directory")
	}
	f, err := os.Open(abs)
	if err != nil {
		return "", err
	}
	defer f.Close()
	buf := make([]byte, maxReadBytes)
	n, err := f.Read(buf)
	if err != nil && n == 0 {
		return "", err
	}
	content := string(buf[:n])
	if info.Size() > int64(n) {
		content += "\n…(已截断)"
	}
	return content, nil
}

// GrepMatch is one line matched by GrepContent.
type GrepMatch struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"`
}

// GrepContent scans text-like files within the sandbox for lines containing
// the query (case-insensitive) and returns up to limit matches.
func (s *FSSandbox) GrepContent(query string, limit int) ([]GrepMatch, error) {
	needle := strings.ToLower(strings.TrimSpace(query))
	if needle == "" {
		return nil, errors.New("empty query")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := []GrepMatch{}
	for _, root := range s.roots {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() {
				if path != root && ShouldSkipDirName(entry.Name()) {
					return filepath.SkipDir
				}
				return nil
			}
			if isSecretLikePath(entry.Name()) || !IsTextLikePath(path) {
				return nil
			}
			f, err := os.Open(path)
			if err != nil {
				return nil
			}
			defer f.Close()
			scanner := bufio.NewScanner(f)
			scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			lineNo := 0
			for scanner.Scan() {
				lineNo++
				line := scanner.Text()
				if strings.Contains(strings.ToLower(line), needle) {
					text := strings.TrimSpace(line)
					if len(text) > 240 {
						text = text[:240]
					}
					out = append(out, GrepMatch{Path: path, Line: lineNo, Text: text})
					if len(out) >= limit {
						return filepath.SkipAll
					}
				}
			}
			return nil
		})
		if err != nil {
			return out, err
		}
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}
