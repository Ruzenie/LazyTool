package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
			return nil
		}
		if !isTextLikePath(path) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		hash := contentHash(data)
		uri := fileURI(path)
		if existing, ok, err := i.store.DocumentBySourceURI(source.ID, uri); err != nil {
			return err
		} else if ok && existing.ContentHash == hash && existing.ModifiedAt.Equal(info.ModTime()) {
			result.SkippedDocuments++
			return nil
		}
		documentID := stableID(source.ID, uri)
		document := Document{
			ID:          documentID,
			SourceID:    source.ID,
			URI:         uri,
			Title:       filepath.Base(path),
			ContentHash: hash,
			ModifiedAt:  info.ModTime(),
		}
		chunks := ChunkText(documentID, string(data))
		if len(chunks) == 0 {
			chunks = []Chunk{{
				ID:         stableID(documentID, "empty"),
				DocumentID: documentID,
				Ordinal:    0,
				Text:       "",
			}}
		}
		if err := i.store.ReplaceDocument(document, chunks); err != nil {
			return err
		}
		result.IndexedDocuments++
		result.IndexedChunks += len(chunks)
		return nil
	})
	if err != nil {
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

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileURI(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func shouldSkipDir(name string) bool {
	switch name {
	case ".git", "node_modules", ".build", "build", "dist", ".DS_Store":
		return true
	default:
		return strings.HasPrefix(name, ".")
	}
}

func isTextLikePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".txt", ".json", ".yaml", ".yml", ".toml", ".go", ".swift", ".js", ".ts", ".tsx", ".jsx", ".py", ".rs", ".java", ".kt", ".sh", ".zsh", ".css", ".html", ".xml", ".sql":
		return true
	default:
		return false
	}
}
