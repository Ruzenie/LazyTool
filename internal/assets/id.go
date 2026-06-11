package assets

import (
	"crypto/sha1"
	"encoding/hex"
	"net/url"
	"path/filepath"
	"strings"
)

func stableID(parts ...string) string {
	hash := sha1.New()
	for _, part := range parts {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func NewSourceID(sourceType SourceType, title, path string) string {
	return stableID("source", string(sourceType), title, path)
}

func NewAssetID(sourceID, uri string) string {
	return stableID("asset", sourceID, uri)
}

func NewTagID(name string) string {
	return stableID("tag", strings.ToLower(strings.TrimSpace(name)))
}

func NewCollectionID(name string) string {
	return stableID("collection", strings.ToLower(strings.TrimSpace(name)))
}

func fileURI(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return (&url.URL{Scheme: "file", Path: filepath.Clean(abs)}).String()
}
