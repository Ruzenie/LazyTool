package mediaproviders

import (
	"context"
	"encoding/base64"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type fakeAdapter struct {
	generateImageReq ImageRequest
	startVideoReq    VideoRequest
	pollTask         MediaTask

	imageResult ImageResult
	videoTask   MediaTask
	pollResult  MediaTask
}

func (a *fakeAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	a.generateImageReq = req
	return a.imageResult, nil
}

func (a *fakeAdapter) StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error) {
	a.startVideoReq = req
	return a.videoTask, nil
}

func (a *fakeAdapter) PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error) {
	a.pollTask = task
	return a.pollResult, nil
}

type fakeStorage struct {
	base64Items []MediaItem
	urlItems    []MediaItem
}

func (s *fakeStorage) StoreBase64(item MediaItem) (MediaItem, error) {
	s.base64Items = append(s.base64Items, item)
	item.LocalURL = "/media/" + item.ID + ".png"
	item.StorageStatus = StorageStatusStored
	return item, nil
}

func (s *fakeStorage) StoreURL(item MediaItem) (MediaItem, error) {
	s.urlItems = append(s.urlItems, item)
	item.LocalURL = "/media/" + item.ID
	item.StorageStatus = StorageStatusStored
	return item, nil
}

type fakeTaskStore struct {
	tasks map[string]MediaTask
	saved []MediaTask
}

func newFakeTaskStore() *fakeTaskStore {
	return &fakeTaskStore{tasks: map[string]MediaTask{}}
}

func (s *fakeTaskStore) Save(task MediaTask) error {
	s.tasks[task.ID] = task
	s.saved = append(s.saved, task)
	return nil
}

func (s *fakeTaskStore) Get(id string) (MediaTask, bool, error) {
	task, ok := s.tasks[id]
	return task, ok, nil
}

func TestGenerateImageUsesDefaultProviderAndStoresBase64Result(t *testing.T) {
	adapter := &fakeAdapter{
		imageResult: ImageResult{Items: []MediaItem{{
			ID:         "image-1",
			Kind:       KindImage,
			MIMEType:   "image/png",
			Base64Data: base64.StdEncoding.EncodeToString([]byte("png bytes")),
		}}},
	}
	storage := &fakeStorage{}
	service := NewService(ServiceOptions{
		Config: config.Config{
			Providers: map[string]config.Provider{
				"openai-image": {
					Kind:         "image",
					APIKey:       "sk-test",
					Protocol:     "openai_images",
					DefaultModel: "gpt-image-1",
					Models:       []string{"gpt-image-1"},
				},
			},
			Media: config.MediaConfig{
				Image: config.MediaProviderConfig{Provider: "openai-image", Model: "gpt-image-1"},
			},
		},
		Adapters: map[string]Adapter{"openai_images": adapter},
		Storage:  storage,
		Tasks:    newFakeTaskStore(),
	})

	got, err := service.GenerateImage(context.Background(), ImageRequest{Prompt: "a red kite"})
	if err != nil {
		t.Fatal(err)
	}

	if adapter.generateImageReq.Provider != "openai-image" || adapter.generateImageReq.Model != "gpt-image-1" {
		t.Fatalf("default provider/model not resolved: %#v", adapter.generateImageReq)
	}
	if len(storage.base64Items) != 1 {
		t.Fatalf("expected one base64 store, got %d", len(storage.base64Items))
	}
	if len(got.Items) != 1 || got.Items[0].LocalURL != "/media/image-1.png" || got.Items[0].StorageStatus != StorageStatusStored {
		t.Fatalf("unexpected stored result: %#v", got)
	}
}

func TestGenerateImageWrongProviderKindReturnsProviderKindMismatch(t *testing.T) {
	service := NewService(ServiceOptions{
		Config: config.Config{
			Providers: map[string]config.Provider{
				"text": {
					Kind:         "text",
					APIKey:       "sk-test",
					Protocol:     "openai_images",
					DefaultModel: "gpt-4o",
					Models:       []string{"gpt-4o"},
				},
			},
		},
		Adapters: map[string]Adapter{"openai_images": &fakeAdapter{}},
		Storage:  &fakeStorage{},
		Tasks:    newFakeTaskStore(),
	})

	_, err := service.GenerateImage(context.Background(), ImageRequest{Prompt: "a red kite", Provider: "text", Model: "gpt-4o"})
	if got := errorCode(err); got != ErrProviderKindMismatch {
		t.Fatalf("expected %q, got %q err=%v", ErrProviderKindMismatch, got, err)
	}
}

func TestStartVideoSavesTaskAndGetTaskPollsToSucceeded(t *testing.T) {
	adapter := &fakeAdapter{
		videoTask: MediaTask{
			RemoteID: "remote-1",
			Status:   TaskStatusRunning,
			PollURL:  "https://example.test/poll",
		},
		pollResult: MediaTask{
			ID:       "task-1",
			RemoteID: "remote-1",
			Kind:     KindVideo,
			Status:   TaskStatusSucceeded,
			Result: []MediaItem{{
				ID:          "video-1",
				Kind:        KindVideo,
				OriginalURL: "https://example.test/video.mp4",
			}},
		},
	}
	storage := &fakeStorage{}
	tasks := newFakeTaskStore()
	service := NewService(ServiceOptions{
		Config: config.Config{
			Providers: map[string]config.Provider{
				"runway": {
					Kind:         "video",
					APIKey:       "sk-test",
					Protocol:     "runway_video",
					DefaultModel: "gen-3",
					Models:       []string{"gen-3"},
				},
			},
			Media: config.MediaConfig{
				Video: config.MediaProviderConfig{Provider: "runway", Model: "gen-3"},
			},
		},
		Adapters: map[string]Adapter{"runway_video": adapter},
		Storage:  storage,
		Tasks:    tasks,
	})

	started, err := service.StartVideo(context.Background(), VideoRequest{Prompt: "city lights"})
	if err != nil {
		t.Fatal(err)
	}
	if started.ID == "" || started.CreatedAt.IsZero() || started.UpdatedAt.IsZero() {
		t.Fatalf("expected service-assigned task metadata: %#v", started)
	}
	if started.Provider != "runway" || started.Model != "gen-3" || started.Prompt != "city lights" {
		t.Fatalf("expected resolved task fields: %#v", started)
	}
	if len(tasks.saved) != 1 {
		t.Fatalf("expected start save, got %d saves", len(tasks.saved))
	}

	updated, err := service.GetTask(context.Background(), started.ID)
	if err != nil {
		t.Fatal(err)
	}
	if adapter.pollTask.ID != started.ID {
		t.Fatalf("expected poll of saved task, got %#v", adapter.pollTask)
	}
	if updated.Status != TaskStatusSucceeded || len(updated.Result) != 1 || updated.Result[0].LocalURL != "/media/video-1" {
		t.Fatalf("unexpected updated task: %#v", updated)
	}
	if updated.UpdatedAt.Before(started.UpdatedAt) && !updated.UpdatedAt.Equal(started.UpdatedAt) {
		t.Fatalf("updated timestamp moved backward: start=%s updated=%s", started.UpdatedAt, updated.UpdatedAt)
	}
	if len(storage.urlItems) != 1 {
		t.Fatalf("expected one url store, got %d", len(storage.urlItems))
	}
	if len(tasks.saved) != 2 {
		t.Fatalf("expected start and poll saves, got %d", len(tasks.saved))
	}
}

func errorCode(err error) ErrorCode {
	if err == nil {
		return ""
	}
	if mediaErr, ok := err.(Error); ok {
		return mediaErr.Code
	}
	return ""
}
