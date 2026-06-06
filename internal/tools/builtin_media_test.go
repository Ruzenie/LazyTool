package tools

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/automation"
)

type fakeMediaProvider struct {
	gotImage MediaImageRequest
	imageOut MediaImageResult
	gotVideo MediaVideoRequest
	videoOut MediaTask
}

func (f *fakeMediaProvider) GenerateImage(ctx context.Context, req MediaImageRequest) (MediaImageResult, error) {
	f.gotImage = req
	return f.imageOut, nil
}

func (f *fakeMediaProvider) StartVideo(ctx context.Context, req MediaVideoRequest) (MediaTask, error) {
	f.gotVideo = req
	return f.videoOut, nil
}

func TestMediaBuiltinsRegister(t *testing.T) {
	reg := NewRegistry()
	if err := RegisterDefaults(reg, DefaultExecutors{Media: &fakeMediaProvider{}}); err != nil {
		t.Fatalf("register defaults: %v", err)
	}
	for _, name := range []string{"media.generate_image", "media.generate_video"} {
		def, ok := reg.Get(name)
		if !ok {
			t.Fatalf("tool %s not registered", name)
		}
		if !def.SupportsPreview || def.AllowWhitelist {
			t.Fatalf("%s preview/whitelist policy = supports %v whitelist %v", name, def.SupportsPreview, def.AllowWhitelist)
		}
		if len(def.Permissions) != 1 || def.Permissions[0] != automation.PermissionNetwork {
			t.Fatalf("%s permissions = %#v", name, def.Permissions)
		}
	}
}

func TestMediaGenerateImageExecutorReturnsJSONResult(t *testing.T) {
	fake := &fakeMediaProvider{imageOut: MediaImageResult{Items: []MediaItem{{
		ID:       "img-1",
		Kind:     "image",
		LocalURL: "/api/media/files/img-1.png",
	}}}}
	def := mediaGenerateImageDefinition(fake)
	preview := automation.Preview{Input: map[string]any{
		"prompt":   "a quiet workbench",
		"provider": "openai",
		"model":    "gpt-image-1",
		"size":     "1024x1024",
		"count":    float64(1),
		"options":  map[string]any{"quality": "high"},
	}}

	receipt, err := def.Executor.Execute(context.Background(), Context{}, preview)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if fake.gotImage.Prompt != "a quiet workbench" || fake.gotImage.Provider != "openai" || fake.gotImage.Model != "gpt-image-1" || fake.gotImage.Size != "1024x1024" || fake.gotImage.Count != 1 {
		t.Fatalf("provider got %#v", fake.gotImage)
	}
	if fake.gotImage.Options["quality"] != "high" {
		t.Fatalf("options = %#v", fake.gotImage.Options)
	}
	var decoded MediaImageResult
	if err := json.Unmarshal([]byte(receipt.Summary), &decoded); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if len(decoded.Items) != 1 || decoded.Items[0].LocalURL != "/api/media/files/img-1.png" {
		t.Fatalf("unexpected result %#v", decoded)
	}
}

func TestMediaGenerateVideoExecutorReturnsJSONTask(t *testing.T) {
	fake := &fakeMediaProvider{videoOut: MediaTask{
		ID:     "task-1",
		Kind:   "video",
		Status: "queued",
	}}
	def := mediaGenerateVideoDefinition(fake)
	preview := automation.Preview{Input: map[string]any{
		"prompt":           "camera pans across a desk",
		"provider":         "openai",
		"model":            "sora",
		"duration_seconds": float64(8),
		"aspect_ratio":     "16:9",
		"options":          map[string]any{"fps": float64(24)},
	}}

	receipt, err := def.Executor.Execute(context.Background(), Context{}, preview)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if fake.gotVideo.Prompt != "camera pans across a desk" || fake.gotVideo.Provider != "openai" || fake.gotVideo.Model != "sora" || fake.gotVideo.DurationSeconds != 8 || fake.gotVideo.AspectRatio != "16:9" {
		t.Fatalf("provider got %#v", fake.gotVideo)
	}
	if fake.gotVideo.Options["fps"] != float64(24) {
		t.Fatalf("options = %#v", fake.gotVideo.Options)
	}
	var decoded MediaTask
	if err := json.Unmarshal([]byte(receipt.Summary), &decoded); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	if decoded.ID != "task-1" || decoded.Kind != "video" || decoded.Status != "queued" {
		t.Fatalf("unexpected task %#v", decoded)
	}
}
