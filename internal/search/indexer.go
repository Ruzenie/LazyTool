package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var experimentNumberAliasPattern = regexp.MustCompile(`实验([一二三四五六七八九十0-9]+)`)

const folderPathIndexVersion = 2

type FolderIndexer struct {
	store *Store
}

func NewFolderIndexer(store *Store) *FolderIndexer {
	return &FolderIndexer{store: store}
}

func (i *FolderIndexer) Index(ctx context.Context, source Source) (IndexResult, error) {
	result := IndexResult{}
	root := strings.TrimSpace(source.Path)
	if root == "" {
		return result, nil
	}
	root = filepath.Clean(root)
	seenURIs := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if entry.IsDir() {
			if shouldSkipDir(entry.Name()) && path != root {
				return filepath.SkipDir
			}
			if path == root {
				seenURIs[fileURI(path)] = true
				return nil
			}
			seenURIs[fileURI(path)] = true
			info, err := entry.Info()
			if err != nil {
				return err
			}
			indexed, skipped, chunks, err := i.indexPathDocument(ctx, source, root, path, info, "folder", nil)
			if err != nil {
				return err
			}
			if indexed {
				result.IndexedDocuments++
				result.IndexedChunks += chunks
			} else if skipped {
				result.SkippedDocuments++
			}
			return nil
		}
		seenURIs[fileURI(path)] = true
		info, err := entry.Info()
		if err != nil {
			return err
		}
		// Incremental skip: if a text-like file is unchanged (same mtime+size and
		// current metadata version), avoid reading its contents entirely. Falls
		// through to a full read+reindex only when something actually changed.
		if isTextLikePath(path) {
			if skipped, err := i.skipUnchangedFile(source, root, path, info); err != nil {
				return err
			} else if skipped {
				result.SkippedDocuments++
				return nil
			}
		}
		var data []byte
		if isTextLikePath(path) {
			data, err = os.ReadFile(path)
			if err != nil {
				return err
			}
		}
		indexed, skipped, chunks, err := i.indexPathDocument(ctx, source, root, path, info, "file", data)
		if err != nil {
			return err
		}
		if indexed {
			result.IndexedDocuments++
			result.IndexedChunks += chunks
		} else if skipped {
			result.SkippedDocuments++
		}
		return nil
	})
	if err != nil {
		return result, err
	}
	if _, err := i.store.DeleteDocumentsExcept(ctx, source.ID, seenURIs); err != nil {
		return result, err
	}
	now := time.Now()
	source.LastIndexedAt = &now
	source.Status = SourceStatusIdle
	if err := i.store.UpsertSource(source); err != nil {
		return result, err
	}
	return result, nil
}

func (i *FolderIndexer) indexPathDocument(ctx context.Context, source Source, root, path string, info fs.FileInfo, kind string, data []byte) (bool, bool, int, error) {
	relativePath, _ := filepath.Rel(root, path)
	relativePath = filepath.ToSlash(relativePath)
	parentPath := filepath.ToSlash(filepath.Dir(relativePath))
	if parentPath == "." {
		parentPath = ""
	}
	metadata := folderDocumentMetadata{
		Kind:         kind,
		IndexVersion: folderPathIndexVersion,
		RelativePath: relativePath,
		ParentPath:   parentPath,
		FileName:     filepath.Base(path),
		Extension:    strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
		Size:         info.Size(),
	}
	hash := pathDocumentHash(metadata, data)
	uri := fileURI(path)
	documentID := stableID(source.ID, uri)
	metadataJSON, _ := json.Marshal(metadata)
	if existing, ok, err := i.store.DocumentBySourceURI(source.ID, uri); err != nil {
		return false, false, 0, err
	} else if ok && existing.ContentHash == hash && existing.ModifiedAt.Equal(info.ModTime()) && hasCurrentFolderMetadata(existing.Metadata, metadata) {
		return false, true, 0, nil
	}
	document := Document{
		ID:          documentID,
		SourceID:    source.ID,
		URI:         uri,
		Title:       relativePath,
		ContentHash: hash,
		ModifiedAt:  info.ModTime(),
		Metadata:    string(metadataJSON),
	}
	chunks := pathDocumentChunks(documentID, metadata, string(data))
	if err := i.store.ReplaceDocument(ctx, document, chunks); err != nil {
		return false, false, 0, err
	}
	return true, false, len(chunks), nil
}

// folderFileMetadata builds the metadata a "file" document would carry, derived
// solely from path + FileInfo (no file contents). Used both by the incremental
// skip check and as the canonical metadata for reindexing.
func folderFileMetadata(root, path string, info fs.FileInfo) folderDocumentMetadata {
	relativePath, _ := filepath.Rel(root, path)
	relativePath = filepath.ToSlash(relativePath)
	parentPath := filepath.ToSlash(filepath.Dir(relativePath))
	if parentPath == "." {
		parentPath = ""
	}
	return folderDocumentMetadata{
		Kind:         "file",
		IndexVersion: folderPathIndexVersion,
		RelativePath: relativePath,
		ParentPath:   parentPath,
		FileName:     filepath.Base(path),
		Extension:    strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."),
		Size:         info.Size(),
	}
}

// skipUnchangedFile reports whether an already-indexed file is unchanged based
// on mtime + size + current metadata version, so its contents need not be read.
func (i *FolderIndexer) skipUnchangedFile(source Source, root, path string, info fs.FileInfo) (bool, error) {
	existing, ok, err := i.store.DocumentBySourceURI(source.ID, fileURI(path))
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	if !existing.ModifiedAt.Equal(info.ModTime()) {
		return false, nil
	}
	return hasCurrentFolderMetadata(existing.Metadata, folderFileMetadata(root, path, info)), nil
}

func hasCurrentFolderMetadata(raw string, expected folderDocumentMetadata) bool {
	var metadata folderDocumentMetadata
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &metadata); err != nil {
		return false
	}
	return metadata.Kind == expected.Kind &&
		metadata.IndexVersion == expected.IndexVersion &&
		metadata.RelativePath == expected.RelativePath &&
		metadata.ParentPath == expected.ParentPath &&
		metadata.FileName == expected.FileName &&
		metadata.Extension == expected.Extension &&
		metadata.Size == expected.Size
}

func pathDocumentHash(metadata folderDocumentMetadata, data []byte) string {
	rawMetadata, _ := json.Marshal(metadata)
	sum := sha256.Sum256(append(rawMetadata, data...))
	return hex.EncodeToString(sum[:])
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func pathDocumentChunks(documentID string, metadata folderDocumentMetadata, content string) []Chunk {
	pathText := pathSearchText(metadata)
	chunks := []Chunk{{
		ID:         stableID(documentID, "path"),
		DocumentID: documentID,
		Ordinal:    0,
		Heading:    metadata.Kind,
		Text:       pathText,
	}}
	for _, chunk := range ChunkText(documentID, content) {
		chunk.Ordinal++
		chunk.ID = stableID(documentID, "content", string(rune(chunk.Ordinal)))
		chunks = append(chunks, chunk)
	}
	return chunks
}

func pathSearchText(metadata folderDocumentMetadata) string {
	parts := []string{
		metadata.Kind,
		metadata.FileName,
		metadata.RelativePath,
		metadata.ParentPath,
		pathWithoutExtension(metadata.RelativePath),
	}
	if metadata.Extension != "" {
		parts = append(parts, metadata.Extension)
	}
	parts = append(parts, numericPathAliases(metadata.RelativePath)...)
	parts = append(parts, numericPathAliases(metadata.FileName)...)
	return strings.Join(uniqueNonEmpty(parts), "\n")
}

func pathWithoutExtension(path string) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return path
	}
	return strings.TrimSuffix(path, ext)
}

func uniqueNonEmpty(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}

func numericPathAliases(value string) []string {
	matches := experimentNumberAliasPattern.FindAllStringSubmatchIndex(value, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := map[string]bool{}
	aliases := []string{}
	for _, match := range matches {
		if len(match) < 4 || match[2] < 0 || match[3] < 0 {
			continue
		}
		token := value[match[2]:match[3]]
		for _, alias := range experimentNumberAliases(token) {
			replaced := value[:match[2]] + alias + value[match[3]:]
			if replaced == value || seen[replaced] {
				continue
			}
			seen[replaced] = true
			aliases = append(aliases, replaced)
		}
	}
	return aliases
}

func experimentNumberAliases(token string) []string {
	chineseToArabic := map[string]string{
		"一": "1", "二": "2", "三": "3", "四": "4", "五": "5",
		"六": "6", "七": "7", "八": "8", "九": "9", "十": "10",
	}
	arabicToChinese := map[string]string{
		"1": "一", "2": "二", "3": "三", "4": "四", "5": "五",
		"6": "六", "7": "七", "8": "八", "9": "九", "10": "十",
	}
	if alias, ok := chineseToArabic[token]; ok {
		return []string{alias}
	}
	if alias, ok := arabicToChinese[token]; ok {
		return []string{alias}
	}
	return nil
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func shouldSkipDir(name string) bool {
	return ShouldSkipDirName(name)
}

func ShouldSkipDirName(name string) bool {
	switch name {
	case ".git", "node_modules", ".build", "build", "dist", ".DS_Store", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache", ".venv", "venv", "target", "vendor", "logs", "log", "data", "tmp", "temp", "cache":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}

func isTextLikePath(path string) bool {
	return IsTextLikePath(path)
}

func IsTextLikePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".txt", ".json", ".yaml", ".yml", ".toml", ".go", ".swift", ".js", ".ts", ".tsx", ".jsx", ".py", ".rs", ".java", ".kt", ".sh", ".zsh", ".css", ".html", ".xml", ".sql":
		return true
	default:
		return false
	}
}
