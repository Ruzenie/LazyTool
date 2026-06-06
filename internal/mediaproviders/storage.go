package mediaproviders

import (
	"encoding/base64"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Storage struct {
	outputDir string
	baseURL   string
	client    *http.Client
}

func NewStorage(outputDir, baseURL string) *Storage {
	return &Storage{
		outputDir: outputDir,
		baseURL:   strings.TrimRight(baseURL, "/"),
		client:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (s *Storage) StoreBase64(item MediaItem) (MediaItem, error) {
	data, err := base64.StdEncoding.DecodeString(item.Base64Data)
	if err != nil {
		item.StorageStatus = StorageStatusStoreFailed
		return item, err
	}
	if err := s.writeItem(&item, data, item.MIMEType); err != nil {
		item.StorageStatus = StorageStatusStoreFailed
		return item, err
	}
	return item, nil
}

func (s *Storage) StoreURL(item MediaItem) (MediaItem, error) {
	if strings.TrimSpace(item.OriginalURL) == "" {
		item.StorageStatus = StorageStatusRemoteOnly
		return item, nil
	}
	resp, err := s.client.Get(item.OriginalURL)
	if err != nil {
		item.StorageStatus = StorageStatusStoreFailed
		return item, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		item.StorageStatus = StorageStatusStoreFailed
		return item, Error{Code: ErrStoreFailed, Message: resp.Status}
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		item.StorageStatus = StorageStatusStoreFailed
		return item, err
	}
	contentType := resp.Header.Get("Content-Type")
	if mediaType, _, err := mime.ParseMediaType(contentType); err == nil {
		item.MIMEType = mediaType
	} else if item.MIMEType == "" {
		item.MIMEType = http.DetectContentType(data)
	}
	if err := s.writeItem(&item, data, item.MIMEType); err != nil {
		item.StorageStatus = StorageStatusStoreFailed
		return item, err
	}
	return item, nil
}

func (s *Storage) writeItem(item *MediaItem, data []byte, mimeType string) error {
	if err := os.MkdirAll(s.outputDir, 0o755); err != nil {
		return err
	}
	ext := extensionForMIME(mimeType)
	path := filepath.Join(s.outputDir, item.ID+ext)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return err
	}
	item.LocalPath = path
	item.LocalURL = s.baseURL + "/" + item.ID + ext
	item.SizeBytes = int64(len(data))
	item.StorageStatus = StorageStatusStored
	return nil
}

func extensionForMIME(mimeType string) string {
	mediaType, _, err := mime.ParseMediaType(mimeType)
	if err == nil {
		mimeType = mediaType
	}
	switch strings.ToLower(strings.TrimSpace(mimeType)) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/quicktime":
		return ".mov"
	case "video/webm":
		return ".webm"
	default:
		exts, err := mime.ExtensionsByType(mimeType)
		if err == nil && len(exts) > 0 {
			return exts[0]
		}
		return ".bin"
	}
}
