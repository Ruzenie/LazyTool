package mediaproviders

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func TestOpenAIImagesAdapterPostsGenerationAndParsesBase64(t *testing.T) {
	const imageData = "png-bytes"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/generations" {
			t.Fatalf("path = %q", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %q", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Fatalf("Authorization = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["model"] != "gpt-image-1" || body["prompt"] != "a red kite" || body["size"] != "1024x1024" {
			t.Fatalf("unexpected body: %#v", body)
		}
		if body["n"] != float64(2) || body["quality"] != "high" {
			t.Fatalf("advanced body fields missing: %#v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString([]byte(imageData))}},
		})
	}))
	defer srv.Close()

	adapter := OpenAIImagesAdapter{Client: srv.Client()}
	got, err := adapter.GenerateImage(context.Background(), config.Provider{APIKey: "sk-test", BaseURL: srv.URL}, ImageRequest{
		Prompt: "a red kite",
		Model:  "gpt-image-1",
		Size:   "1024x1024",
		Count:  2,
		Options: map[string]any{
			"quality": "high",
			"prompt":  "ignored override",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items = %d", len(got.Items))
	}
	if got.Items[0].Base64Data != base64.StdEncoding.EncodeToString([]byte(imageData)) {
		t.Fatalf("Base64Data = %q", got.Items[0].Base64Data)
	}
	if got.Items[0].MIMEType != "image/png" {
		t.Fatalf("MIMEType = %q", got.Items[0].MIMEType)
	}
}

func TestStabilityImageAdapterParsesBinaryImageResponse(t *testing.T) {
	const imageData = "stable-png"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %q", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Fatalf("Authorization = %q", got)
		}
		if got := r.URL.Path; got != "/v2beta/stable-image/generate/core" {
			t.Fatalf("path = %q", got)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte(imageData))
	}))
	defer srv.Close()

	adapter := StabilityImageAdapter{Client: srv.Client()}
	got, err := adapter.GenerateImage(context.Background(), config.Provider{APIKey: "sk-test", BaseURL: srv.URL}, ImageRequest{
		Prompt: "a glass city",
		Model:  "core",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("items = %d", len(got.Items))
	}
	if got.Items[0].Base64Data != base64.StdEncoding.EncodeToString([]byte(imageData)) {
		t.Fatalf("Base64Data = %q", got.Items[0].Base64Data)
	}
}

func TestReplicatePredictionsAdapterStartsAndPollsSucceededVideo(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/predictions":
			if r.Method != http.MethodPost {
				t.Fatalf("method = %q", r.Method)
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["version"] != "video-model" {
				t.Fatalf("unexpected body: %#v", body)
			}
			input, ok := body["input"].(map[string]any)
			if !ok {
				t.Fatalf("input = %#v", body["input"])
			}
			if input["cfg_scale"] != float64(7) || input["aspect_ratio"] != "16:9" {
				t.Fatalf("advanced input fields missing: %#v", input)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "pred-1",
				"status": "starting",
				"urls":   map[string]string{"get": srv.URL + "/v1/predictions/pred-1"},
			})
		case "/v1/predictions/pred-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":     "pred-1",
				"status": "succeeded",
				"output": []string{"https://cdn.example/video.mp4"},
			})
		default:
			t.Fatalf("path = %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	adapter := ReplicatePredictionsAdapter{Client: srv.Client()}
	started, err := adapter.StartVideo(context.Background(), config.Provider{APIKey: "r8-test", BaseURL: srv.URL}, VideoRequest{
		Prompt:         "city lights",
		Model:          "video-model",
		DurationSecond: 5,
		AspectRatio:    "16:9",
		Options:        map[string]any{"cfg_scale": float64(7), "prompt": "ignored override"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if started.RemoteID != "pred-1" || started.Status != TaskStatusRunning || started.PollURL == "" {
		t.Fatalf("unexpected started task: %#v", started)
	}

	polled, err := adapter.PollTask(context.Background(), config.Provider{APIKey: "r8-test", BaseURL: srv.URL}, started)
	if err != nil {
		t.Fatal(err)
	}
	if polled.Status != TaskStatusSucceeded || len(polled.Result) != 1 || polled.Result[0].OriginalURL != "https://cdn.example/video.mp4" {
		t.Fatalf("unexpected polled task: %#v", polled)
	}
}

func TestRunwayVideoAdapterStartsAndPollsOutputURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/image_to_video":
			if r.Method != http.MethodPost {
				t.Fatalf("method = %q", r.Method)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "run-1", "status": "RUNNING"})
		case "/v1/tasks/run-1":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":          "run-1",
				"status":      "SUCCEEDED",
				"output":      []string{"https://cdn.example/runway.mp4"},
				"progress":    100,
				"failureCode": nil,
			})
		default:
			t.Fatalf("path = %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	adapter := RunwayVideoAdapter{Client: srv.Client()}
	started, err := adapter.StartVideo(context.Background(), config.Provider{APIKey: "rw-test", BaseURL: srv.URL}, VideoRequest{
		Prompt:      "cinematic skyline",
		Model:       "gen4_turbo",
		AspectRatio: "1280:720",
	})
	if err != nil {
		t.Fatal(err)
	}
	if started.RemoteID != "run-1" || started.Status != TaskStatusRunning {
		t.Fatalf("unexpected started task: %#v", started)
	}

	polled, err := adapter.PollTask(context.Background(), config.Provider{APIKey: "rw-test", BaseURL: srv.URL}, started)
	if err != nil {
		t.Fatal(err)
	}
	if polled.Status != TaskStatusSucceeded || len(polled.Result) != 1 || polled.Result[0].OriginalURL != "https://cdn.example/runway.mp4" {
		t.Fatalf("unexpected polled task: %#v", polled)
	}
}

func TestFalQueueAdapterUsesQueueURLs(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/video-model":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id": "fal-1",
				"status":     "IN_QUEUE",
				"status_url": srv.URL + "/queue/fal-1/status",
			})
		case "/queue/fal-1/status":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":   "fal-1",
				"status":       "COMPLETED",
				"response_url": srv.URL + "/queue/fal-1/result",
			})
		case "/queue/fal-1/result":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"video": map[string]string{"url": "https://cdn.example/fal.mp4"},
			})
		default:
			t.Fatalf("path = %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	adapter := FalQueueAdapter{Client: srv.Client()}
	started, err := adapter.StartVideo(context.Background(), config.Provider{APIKey: "fal-test", BaseURL: srv.URL}, VideoRequest{
		Prompt: "slow pan",
		Model:  "video-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	if started.RemoteID != "fal-1" || started.Status != TaskStatusQueued || started.PollURL == "" {
		t.Fatalf("unexpected started task: %#v", started)
	}

	polled, err := adapter.PollTask(context.Background(), config.Provider{APIKey: "fal-test", BaseURL: srv.URL}, started)
	if err != nil {
		t.Fatal(err)
	}
	if polled.Status != TaskStatusSucceeded || len(polled.Result) != 1 || polled.Result[0].OriginalURL != "https://cdn.example/fal.mp4" {
		t.Fatalf("unexpected polled task: %#v", polled)
	}
}
