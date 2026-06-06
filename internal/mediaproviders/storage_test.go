package mediaproviders

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStorageStoresBase64Media(t *testing.T) {
	storage := NewStorage(t.TempDir(), "/media")
	data := base64.StdEncoding.EncodeToString([]byte("png bytes"))
	item := MediaItem{
		ID:         "image-1",
		Kind:       KindImage,
		MIMEType:   "image/png",
		Base64Data: data,
	}

	got, err := storage.StoreBase64(item)
	if err != nil {
		t.Fatal(err)
	}
	if got.StorageStatus != StorageStatusStored {
		t.Fatalf("got status %q", got.StorageStatus)
	}
	if got.LocalPath == "" || filepath.Ext(got.LocalPath) != ".png" {
		t.Fatalf("unexpected local path %q", got.LocalPath)
	}
	if got.LocalURL != "/media/image-1.png" {
		t.Fatalf("unexpected local url %q", got.LocalURL)
	}
	if got.SizeBytes != int64(len("png bytes")) {
		t.Fatalf("unexpected size %d", got.SizeBytes)
	}
	written, err := os.ReadFile(got.LocalPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != "png bytes" {
		t.Fatalf("unexpected written data %q", string(written))
	}
}

func TestStorageStoreURLDownloadsMedia(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("jpeg bytes"))
	}))
	defer server.Close()

	storage := NewStorage(t.TempDir(), "/media")
	got, err := storage.StoreURL(MediaItem{
		ID:          "remote-1",
		Kind:        KindImage,
		OriginalURL: server.URL + "/image",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.StorageStatus != StorageStatusStored {
		t.Fatalf("got status %q", got.StorageStatus)
	}
	if got.MIMEType != "image/jpeg" {
		t.Fatalf("unexpected mime type %q", got.MIMEType)
	}
	if got.LocalURL != "/media/remote-1.jpg" {
		t.Fatalf("unexpected local url %q", got.LocalURL)
	}
	if got.SizeBytes != int64(len("jpeg bytes")) {
		t.Fatalf("unexpected size %d", got.SizeBytes)
	}
}

func TestStorageStoreURLWithoutURLLeavesRemoteOnly(t *testing.T) {
	storage := NewStorage(t.TempDir(), "/media")
	got, err := storage.StoreURL(MediaItem{ID: "remote-1", Kind: KindVideo})
	if err != nil {
		t.Fatal(err)
	}
	if got.StorageStatus != StorageStatusRemoteOnly {
		t.Fatalf("got status %q", got.StorageStatus)
	}
}
