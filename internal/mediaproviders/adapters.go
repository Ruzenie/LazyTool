package mediaproviders

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

type Adapter interface {
	GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error)
	StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error)
	PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error)
}

type UnsupportedAdapter struct{}

func (UnsupportedAdapter) GenerateImage(context.Context, config.Provider, ImageRequest) (ImageResult, error) {
	return ImageResult{}, Error{Code: ErrUnsupportedKind}
}

func (UnsupportedAdapter) StartVideo(context.Context, config.Provider, VideoRequest) (MediaTask, error) {
	return MediaTask{}, Error{Code: ErrUnsupportedKind}
}

func (UnsupportedAdapter) PollTask(context.Context, config.Provider, MediaTask) (MediaTask, error) {
	return MediaTask{}, Error{Code: ErrUnsupportedKind}
}

type OpenAIImagesAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type GeminiImageAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type GeminiVideoAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type StabilityImageAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type ReplicatePredictionsAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type FalQueueAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type RunwayVideoAdapter struct {
	UnsupportedAdapter
	Client *http.Client
}

type CustomHTTPJSONAdapter struct {
	Client *http.Client
}

func DefaultAdapters() map[string]Adapter {
	return map[string]Adapter{
		"openai_images":         OpenAIImagesAdapter{},
		"gemini_image":          GeminiImageAdapter{},
		"gemini_video":          GeminiVideoAdapter{},
		"stability_image":       StabilityImageAdapter{},
		"replicate_predictions": ReplicatePredictionsAdapter{},
		"fal_queue":             FalQueueAdapter{},
		"runway_video":          RunwayVideoAdapter{},
		"custom_http_json":      CustomHTTPJSONAdapter{},
	}
}

func (a OpenAIImagesAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	body := map[string]any{
		"model":           req.Model,
		"prompt":          req.Prompt,
		"response_format": "b64_json",
	}
	if req.Size != "" {
		body["size"] = req.Size
	}
	if req.Format != "" {
		body["output_format"] = req.Format
	}
	if req.Count > 0 {
		body["n"] = req.Count
	}
	mergeOptions(body, req.Options)
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://api.openai.com/v1"), "/images/generations"), provider.APIKey, body, &payload); err != nil {
		return ImageResult{}, err
	}
	return imageResultFromJSON(payload, req, "image/png"), nil
}

func (a GeminiImageAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	endpoint := joinURL(defaultBaseURL(provider, "https://generativelanguage.googleapis.com/v1beta"), "/models/"+req.Model+":generateContent")
	body := map[string]any{
		"contents": []map[string]any{{
			"parts": []map[string]string{{"text": req.Prompt}},
		}},
	}
	mergeOptions(body, req.Options)
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, endpoint, provider.APIKey, body, &payload); err != nil {
		return ImageResult{}, err
	}
	return imageResultFromJSON(payload, req, "image/png"), nil
}

func (a GeminiVideoAdapter) StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error) {
	endpoint := joinURL(defaultBaseURL(provider, "https://generativelanguage.googleapis.com/v1beta"), "/models/"+req.Model+":predictLongRunning")
	body := map[string]any{
		"instances": []map[string]any{{"prompt": req.Prompt}},
		"parameters": map[string]any{
			"duration_seconds": req.DurationSecond,
			"aspect_ratio":     req.AspectRatio,
		},
	}
	if len(req.Options) > 0 {
		if parameters, ok := body["parameters"].(map[string]any); ok {
			mergeOptions(parameters, req.Options)
		}
	}
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, endpoint, provider.APIKey, body, &payload); err != nil {
		return MediaTask{}, err
	}
	task := taskFromJSON(payload, req.Prompt, req.Model)
	if task.RemoteID == "" {
		task.RemoteID = stringValue(payload["name"])
	}
	if task.PollURL == "" && task.RemoteID != "" {
		task.PollURL = joinURL(defaultBaseURL(provider, "https://generativelanguage.googleapis.com/v1beta"), "/"+task.RemoteID)
	}
	return task, nil
}

func (a GeminiVideoAdapter) PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error) {
	endpoint := task.PollURL
	if endpoint == "" {
		endpoint = joinURL(defaultBaseURL(provider, "https://generativelanguage.googleapis.com/v1beta"), "/"+task.RemoteID)
	}
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodGet, endpoint, provider.APIKey, nil, &payload); err != nil {
		return MediaTask{}, err
	}
	updated := taskFromJSON(payload, task.Prompt, task.Model)
	if done, ok := payload["done"].(bool); ok && !done {
		updated.Status = TaskStatusRunning
	}
	return updated, nil
}

func (a StabilityImageAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	modelPath := "/v2beta/stable-image/generate/core"
	if req.Model != "" && req.Model != "core" {
		modelPath = "/v2beta/stable-image/generate/" + strings.TrimPrefix(req.Model, "/")
	}
	body := map[string]any{"prompt": req.Prompt, "output_format": firstNonEmpty(req.Format, "png")}
	mergeOptions(body, req.Options)
	resp, err := doRequest(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://api.stability.ai"), modelPath), provider.APIKey, body)
	if err != nil {
		return ImageResult{}, err
	}
	defer resp.Body.Close()
	if err := requireHTTPSuccess(resp); err != nil {
		return ImageResult{}, err
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return ImageResult{}, Error{Code: ErrProviderFailed, Message: err.Error()}
	}
	mimeType := contentType(resp.Header.Get("Content-Type"), "image/png")
	return ImageResult{Items: []MediaItem{{Kind: KindImage, MIMEType: mimeType, Base64Data: base64.StdEncoding.EncodeToString(data)}}}, nil
}

func (a ReplicatePredictionsAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://api.replicate.com"), "/v1/predictions"), provider.APIKey, replicateImageBody(req), &payload); err != nil {
		return ImageResult{}, err
	}
	return imageResultFromJSON(payload, req, "image/png"), nil
}

func (a ReplicatePredictionsAdapter) StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error) {
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://api.replicate.com"), "/v1/predictions"), provider.APIKey, replicateVideoBody(req), &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, req.Prompt, req.Model), nil
}

func (a ReplicatePredictionsAdapter) PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error) {
	endpoint := task.PollURL
	if endpoint == "" {
		endpoint = joinURL(defaultBaseURL(provider, "https://api.replicate.com"), "/v1/predictions/"+task.RemoteID)
	}
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodGet, endpoint, provider.APIKey, nil, &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, task.Prompt, task.Model), nil
}

func (a FalQueueAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	var payload map[string]any
	body := map[string]any{"prompt": req.Prompt}
	if req.Count > 0 {
		body["num_images"] = req.Count
	}
	mergeOptions(body, req.Options)
	if err := doJSON(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://queue.fal.run"), "/"+req.Model), provider.APIKey, body, &payload); err != nil {
		return ImageResult{}, err
	}
	return imageResultFromJSON(payload, req, "image/png"), nil
}

func (a FalQueueAdapter) StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error) {
	body := map[string]any{"prompt": req.Prompt}
	if req.DurationSecond > 0 {
		body["duration"] = req.DurationSecond
	}
	if req.AspectRatio != "" {
		body["aspect_ratio"] = req.AspectRatio
	}
	mergeOptions(body, req.Options)
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://queue.fal.run"), "/"+req.Model), provider.APIKey, body, &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, req.Prompt, req.Model), nil
}

func (a FalQueueAdapter) PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error) {
	endpoint := task.PollURL
	if endpoint == "" {
		endpoint = joinURL(defaultBaseURL(provider, "https://queue.fal.run"), "/"+task.Model+"/requests/"+task.RemoteID+"/status")
	}
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodGet, endpoint, provider.APIKey, nil, &payload); err != nil {
		return MediaTask{}, err
	}
	updated := taskFromJSON(payload, task.Prompt, task.Model)
	if updated.Status == TaskStatusSucceeded && len(updated.Result) == 0 {
		resultURL := firstNonEmpty(updated.ResultURL, stringValue(payload["response_url"]))
		if resultURL != "" {
			var resultPayload map[string]any
			if err := doJSON(ctx, a.Client, http.MethodGet, resultURL, provider.APIKey, nil, &resultPayload); err != nil {
				return MediaTask{}, err
			}
			updated.Result = mediaItemsFromJSON(resultPayload, KindVideo, "video/mp4")
		}
	}
	return updated, nil
}

func (a RunwayVideoAdapter) StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error) {
	body := map[string]any{
		"model":        req.Model,
		"promptText":   req.Prompt,
		"ratio":        req.AspectRatio,
		"duration":     req.DurationSecond,
		"prompt":       req.Prompt,
		"aspect_ratio": req.AspectRatio,
	}
	mergeOptions(body, req.Options)
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodPost, joinURL(defaultBaseURL(provider, "https://api.dev.runwayml.com"), "/v1/image_to_video"), provider.APIKey, body, &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, req.Prompt, req.Model), nil
}

func (a RunwayVideoAdapter) PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error) {
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodGet, joinURL(defaultBaseURL(provider, "https://api.dev.runwayml.com"), "/v1/tasks/"+task.RemoteID), provider.APIKey, nil, &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, task.Prompt, task.Model), nil
}

func (a CustomHTTPJSONAdapter) GenerateImage(ctx context.Context, provider config.Provider, req ImageRequest) (ImageResult, error) {
	var payload map[string]any
	body := map[string]any{"prompt": req.Prompt, "model": req.Model, "size": req.Size, "format": req.Format}
	if req.Count > 0 {
		body["count"] = req.Count
	}
	mergeOptions(body, req.Options)
	if err := doJSON(ctx, a.Client, http.MethodPost, defaultBaseURL(provider, ""), provider.APIKey, body, &payload); err != nil {
		return ImageResult{}, err
	}
	return imageResultFromJSON(payload, req, "image/png"), nil
}

func (a CustomHTTPJSONAdapter) StartVideo(ctx context.Context, provider config.Provider, req VideoRequest) (MediaTask, error) {
	var payload map[string]any
	body := map[string]any{"prompt": req.Prompt, "model": req.Model, "duration_seconds": req.DurationSecond, "aspect_ratio": req.AspectRatio}
	mergeOptions(body, req.Options)
	if err := doJSON(ctx, a.Client, http.MethodPost, defaultBaseURL(provider, ""), provider.APIKey, body, &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, req.Prompt, req.Model), nil
}

func (a CustomHTTPJSONAdapter) PollTask(ctx context.Context, provider config.Provider, task MediaTask) (MediaTask, error) {
	endpoint := firstNonEmpty(task.PollURL, defaultBaseURL(provider, ""))
	var payload map[string]any
	if err := doJSON(ctx, a.Client, http.MethodGet, endpoint, provider.APIKey, nil, &payload); err != nil {
		return MediaTask{}, err
	}
	return taskFromJSON(payload, task.Prompt, task.Model), nil
}

func replicateImageBody(req ImageRequest) map[string]any {
	input := map[string]any{"prompt": req.Prompt}
	if req.Size != "" {
		input["size"] = req.Size
	}
	if req.Format != "" {
		input["format"] = req.Format
	}
	if req.Count > 0 {
		input["num_outputs"] = req.Count
		input["num_images"] = req.Count
	}
	mergeOptions(input, req.Options)
	return map[string]any{"version": req.Model, "input": input}
}

func replicateVideoBody(req VideoRequest) map[string]any {
	input := map[string]any{"prompt": req.Prompt}
	if req.DurationSecond > 0 {
		input["duration"] = req.DurationSecond
		input["duration_seconds"] = req.DurationSecond
	}
	if req.AspectRatio != "" {
		input["aspect_ratio"] = req.AspectRatio
	}
	mergeOptions(input, req.Options)
	return map[string]any{"version": req.Model, "input": input}
}

func mergeOptions(dst map[string]any, options map[string]any) {
	for key, value := range options {
		if strings.TrimSpace(key) == "" {
			continue
		}
		if _, exists := dst[key]; exists {
			continue
		}
		dst[key] = value
	}
}

func doJSON(ctx context.Context, client *http.Client, method, endpoint, apiKey string, body any, out *map[string]any) error {
	resp, err := doRequest(ctx, client, method, endpoint, apiKey, body)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := requireHTTPSuccess(resp); err != nil {
		return err
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return Error{Code: ErrProviderFailed, Message: err.Error()}
	}
	return nil
}

func doRequest(ctx context.Context, client *http.Client, method, endpoint, apiKey string, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, Error{Code: ErrInvalidRequest, Message: err.Error()}
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, Error{Code: ErrInvalidRequest, Message: err.Error()}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := httpClient(client).Do(req)
	if err != nil {
		return nil, Error{Code: ErrProviderFailed, Message: err.Error()}
	}
	return resp, nil
}

func requireHTTPSuccess(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return Error{Code: ErrProviderFailed, Message: strings.TrimSpace(string(data))}
}

func httpClient(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return http.DefaultClient
}

func defaultBaseURL(provider config.Provider, fallback string) string {
	if strings.TrimSpace(provider.BaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	}
	return strings.TrimRight(fallback, "/")
}

func joinURL(base, suffix string) string {
	if strings.HasPrefix(suffix, "http://") || strings.HasPrefix(suffix, "https://") {
		return suffix
	}
	parsed, err := url.Parse(base)
	if err != nil {
		return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(suffix, "/")
	}
	parsed.Path = path.Join(parsed.Path, suffix)
	return parsed.String()
}

func imageResultFromJSON(payload map[string]any, req ImageRequest, defaultMIME string) ImageResult {
	items := mediaItemsFromJSON(payload, KindImage, defaultMIME)
	for i := range items {
		items[i].Prompt = req.Prompt
		items[i].Model = req.Model
	}
	return ImageResult{Items: items}
}

func taskFromJSON(payload map[string]any, prompt, model string) MediaTask {
	remoteID := firstNonEmpty(stringValue(payload["id"]), stringValue(payload["request_id"]), stringValue(payload["name"]))
	status := mapTaskStatus(firstNonEmpty(stringValue(payload["status"]), stringValue(payload["state"])))
	if status == "" {
		status = TaskStatusRunning
	}
	task := MediaTask{
		RemoteID:  remoteID,
		Kind:      KindVideo,
		Status:    status,
		Model:     model,
		Prompt:    prompt,
		PollURL:   firstNonEmpty(nestedString(payload, "urls", "get"), stringValue(payload["status_url"]), stringValue(payload["poll_url"]), stringValue(payload["url"])),
		ResultURL: firstNonEmpty(stringValue(payload["response_url"]), stringValue(payload["result_url"])),
		Error:     firstNonEmpty(stringValue(payload["error"]), stringValue(payload["failure"]), stringValue(payload["failureCode"])),
		Progress:  intValue(payload["progress"]),
	}
	task.Result = mediaItemsFromJSON(payload, KindVideo, "video/mp4")
	return task
}

func mediaItemsFromJSON(payload map[string]any, kind Kind, defaultMIME string) []MediaItem {
	var items []MediaItem
	collectMediaItems(payload["data"], kind, defaultMIME, &items)
	collectMediaItems(payload["output"], kind, defaultMIME, &items)
	collectMediaItems(payload["result"], kind, defaultMIME, &items)
	collectMediaItems(payload["video"], kind, "video/mp4", &items)
	collectMediaItems(payload["image"], kind, "image/png", &items)
	if len(items) == 0 {
		collectMediaItems(payload, kind, defaultMIME, &items)
	}
	return items
}

func collectMediaItems(value any, kind Kind, defaultMIME string, items *[]MediaItem) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			collectMediaItems(item, kind, defaultMIME, items)
		}
	case []string:
		for _, item := range v {
			collectMediaItems(item, kind, defaultMIME, items)
		}
	case map[string]any:
		if b64 := firstNonEmpty(stringValue(v["b64_json"]), stringValue(v["base64"]), stringValue(v["base64_data"])); b64 != "" {
			*items = append(*items, MediaItem{Kind: kind, MIMEType: firstNonEmpty(stringValue(v["mime_type"]), defaultMIME), Base64Data: b64})
			return
		}
		if inlineData, ok := v["inlineData"].(map[string]any); ok {
			if data := stringValue(inlineData["data"]); data != "" {
				*items = append(*items, MediaItem{Kind: kind, MIMEType: firstNonEmpty(stringValue(inlineData["mimeType"]), defaultMIME), Base64Data: data})
				return
			}
		}
		if url := firstNonEmpty(stringValue(v["url"]), stringValue(v["uri"]), stringValue(v["video_url"]), stringValue(v["image_url"])); url != "" {
			*items = append(*items, MediaItem{Kind: kind, MIMEType: firstNonEmpty(stringValue(v["mime_type"]), defaultMIME), OriginalURL: url})
			return
		}
	case map[string]string:
		if b64 := firstNonEmpty(v["b64_json"], v["base64"], v["base64_data"]); b64 != "" {
			*items = append(*items, MediaItem{Kind: kind, MIMEType: firstNonEmpty(v["mime_type"], defaultMIME), Base64Data: b64})
			return
		}
		if url := firstNonEmpty(v["url"], v["uri"], v["video_url"], v["image_url"]); url != "" {
			*items = append(*items, MediaItem{Kind: kind, MIMEType: firstNonEmpty(v["mime_type"], defaultMIME), OriginalURL: url})
			return
		}
	case string:
		if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
			*items = append(*items, MediaItem{Kind: kind, MIMEType: defaultMIME, OriginalURL: v})
		}
	}
}

func mapTaskStatus(status string) TaskStatus {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "queued", "pending", "in_queue":
		return TaskStatusQueued
	case "running", "starting", "processing", "in_progress", "executing":
		return TaskStatusRunning
	case "succeeded", "success", "completed", "complete", "done":
		return TaskStatusSucceeded
	case "failed", "failure", "error":
		return TaskStatusFailed
	case "canceled", "cancelled":
		return TaskStatusCanceled
	default:
		return ""
	}
}

func nestedString(payload map[string]any, key, nested string) string {
	if value, ok := payload[key].(map[string]any); ok {
		return stringValue(value[nested])
	}
	if value, ok := payload[key].(map[string]string); ok {
		return value[nested]
	}
	return ""
}

func stringValue(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	default:
		return ""
	}
}

func intValue(value any) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case json.Number:
		i, _ := v.Int64()
		return int(i)
	default:
		return 0
	}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func contentType(header, fallback string) string {
	if mediaType, _, err := mime.ParseMediaType(header); err == nil && mediaType != "" {
		return mediaType
	}
	return fallback
}
