package assets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

type Indexer struct {
	store *Store
}

func NewIndexer(store *Store) *Indexer {
	return &Indexer{store: store}
}

func (i *Indexer) ScanWatchedFolder(ctx context.Context, source Source) (ScanResult, error) {
	root := filepath.Clean(source.Path)
	seen := map[string]struct{}{}
	result := ScanResult{}
	var scanErr error

	if err := preflightWatchedFolderRoot(root); err != nil {
		return result, err
	}

	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			if entry != nil && entry.IsDir() {
				scanErr = errors.Join(scanErr, fmt.Errorf("scan directory %s: %w", path, walkErr))
				return filepath.SkipDir
			}
			scanErr = errors.Join(scanErr, fmt.Errorf("scan path %s: %w", path, walkErr))
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && isHiddenOrSecret(name) {
				return filepath.SkipDir
			}
			if path != root && shouldSkipDir(name) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&os.ModeType != 0 || isHiddenOrSecret(name) {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			scanErr = errors.Join(scanErr, fmt.Errorf("stat file %s: %w", path, err))
			return nil
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		uri := fileURI(path)
		hash, err := hashFile(ctx, path)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			seen[uri] = struct{}{}
			scanErr = errors.Join(scanErr, fmt.Errorf("hash file %s: %w", path, err))
			return nil
		}
		seen[uri] = struct{}{}
		existing, ok, err := i.store.AssetBySourceURI(ctx, source.ID, uri)
		if err != nil {
			return err
		}
		if ok && existing.ContentHash == hash && existing.ModifiedAt.Equal(info.ModTime().UTC()) && existing.Status == AssetStatusAvailable {
			result.SkippedAssets++
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := i.store.UpsertAsset(assetFromFile(source, root, path, info, hash)); err != nil {
			return err
		}
		result.IndexedAssets++
		return nil
	})
	if err != nil {
		return result, err
	}
	if scanErr != nil {
		return result, scanErr
	}

	assets, err := i.store.ListAssetsBySource(ctx, source.ID)
	if err != nil {
		return result, err
	}
	for _, asset := range assets {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if _, ok := seen[asset.URI]; ok || asset.Status == AssetStatusMissing {
			continue
		}
		if err := i.store.MarkAssetStatus(ctx, asset.ID, AssetStatusMissing); err != nil {
			return result, err
		}
		result.MissingAssets++
	}
	return result, nil
}

func preflightWatchedFolderRoot(root string) error {
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("stat watched folder root: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("watched folder root is not a directory: %s", root)
	}
	if _, err := os.ReadDir(root); err != nil {
		return fmt.Errorf("read watched folder root: %w", err)
	}
	return nil
}

func assetFromFile(source Source, root, path string, info os.FileInfo, hash string) Asset {
	uri := fileURI(path)
	extension := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = filepath.Base(path)
	}
	rel = filepath.ToSlash(rel)
	return Asset{
		ID:           NewAssetID(source.ID, uri),
		SourceID:     source.ID,
		Kind:         kindForExtension(extension),
		Title:        filepath.Base(path),
		OriginalPath: path,
		URI:          uri,
		MimeType:     mime.TypeByExtension("." + extension),
		Extension:    extension,
		Size:         info.Size(),
		ContentHash:  hash,
		ModifiedAt:   info.ModTime().UTC(),
		OriginType:   OriginTypeFolder,
		OriginRefID:  source.ID + ":" + rel,
		Status:       AssetStatusAvailable,
	}
}

func hashFile(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	hash := sha256.New()
	buf := make([]byte, 32*1024)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := file.Read(buf)
		if n > 0 {
			if _, writeErr := hash.Write(buf[:n]); writeErr != nil {
				return "", writeErr
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func kindForExtension(extension string) AssetKind {
	switch strings.ToLower(strings.TrimPrefix(extension, ".")) {
	case "md", "txt", "pdf", "doc", "docx", "pages", "rtf":
		return AssetKindDocument
	case "png", "jpg", "jpeg", "gif", "webp", "heic", "svg":
		return AssetKindImage
	case "mp4", "mov", "m4v", "webm", "avi":
		return AssetKindVideo
	case "mp3", "wav", "m4a", "flac":
		return AssetKindAudio
	case "zip", "tar", "gz", "rar", "7z":
		return AssetKindArchive
	default:
		return AssetKindOther
	}
}

func shouldSkipDir(name string) bool {
	switch name {
	case ".git", "node_modules", ".build", "build", "dist", ".cache":
		return true
	default:
		return false
	}
}

func isHiddenOrSecret(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(name, ".") ||
		lower == ".env" ||
		strings.Contains(lower, "secret") ||
		strings.Contains(lower, "credential")
}
