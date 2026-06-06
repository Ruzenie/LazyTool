package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/mediaproviders"
)

type fakeMediaService struct {
	imageReq mediaproviders.ImageRequest
	videoReq mediaproviders.VideoRequest
	taskID   string
	image    mediaproviders.ImageResult
	task     mediaproviders.MediaTask
}

func (s *fakeMediaService) GenerateImage(ctx context.Context, req mediaproviders.ImageRequest) (mediaproviders.ImageResult, error) {
	s.imageReq = req
	return s.image, nil
}

func (s *fakeMediaService) StartVideo(ctx context.Context, req mediaproviders.VideoRequest) (mediaproviders.MediaTask, error) {
	s.videoReq = req
	return s.task, nil
}

func (s *fakeMediaService) GetTask(ctx context.Context, id string) (mediaproviders.MediaTask, error) {
	s.taskID = id
	return s.task, nil
}

func TestMediaServerMethodsUseMediaService(t *testing.T) {
	service := &fakeMediaService{
		image: mediaproviders.ImageResult{Items: []mediaproviders.MediaItem{{ID: "img-1"}}},
		task:  mediaproviders.MediaTask{ID: "task-1", Kind: mediaproviders.KindVideo, Status: mediaproviders.TaskStatusQueued},
	}
	server := &Server{mediaService: service}

	image, err := server.GenerateImage(context.Background(), mediaproviders.ImageRequest{Prompt: "a red kite"})
	if err != nil {
		t.Fatalf("GenerateImage returned error: %v", err)
	}
	if service.imageReq.Prompt != "a red kite" || len(image.Items) != 1 {
		t.Fatalf("GenerateImage result=%#v req=%#v", image, service.imageReq)
	}

	task, err := server.StartVideo(context.Background(), mediaproviders.VideoRequest{Prompt: "city lights"})
	if err != nil {
		t.Fatalf("StartVideo returned error: %v", err)
	}
	if service.videoReq.Prompt != "city lights" || task.ID != "task-1" {
		t.Fatalf("StartVideo result=%#v req=%#v", task, service.videoReq)
	}

	got, err := server.GetMediaTask(context.Background(), "task-1")
	if err != nil {
		t.Fatalf("GetMediaTask returned error: %v", err)
	}
	if service.taskID != "task-1" || got.ID != "task-1" {
		t.Fatalf("GetMediaTask result=%#v taskID=%q", got, service.taskID)
	}
}

func TestServeMediaFileUsesBaseNameUnderOutputDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "safe.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatalf("write safe file: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatalf("write outside file: %v", err)
	}
	server := &Server{cfg: &config.Config{Media: config.MediaConfig{OutputDir: dir}}}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/media/files/../safe.txt", nil)
	server.ServeMediaFile(rec, req, "../safe.txt")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("body = %q, want %q", rec.Body.String(), "ok")
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/media/files/"+filepath.Base(outside), nil)
	server.ServeMediaFile(rec, req, outside)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("outside status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
