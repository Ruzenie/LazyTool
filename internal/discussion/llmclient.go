package discussion

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
)

type ImageContent struct {
	MIMEType string
	Data     []byte
}

type LLMClient interface {
	Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error)
	ChatWithImages(ctx context.Context, provider, model, system, prompt string, maxTokens int, images []ImageContent) (string, error)
	IsMultimodal(provider string) bool
	ListProviders() []ProviderInfo
	ListModels(ctx context.Context, provider string) ([]string, error)
}

type StreamingLLMClient interface {
	ChatStream(ctx context.Context, provider, model, system, prompt string, maxTokens int, onDelta func(string) error) (string, error)
}

type ProviderInfo struct {
	Name         string   `json:"name"`
	DefaultModel string   `json:"default_model"`
	Models       []string `json:"models"`
	Available    bool     `json:"available"`
	Multimodal   bool     `json:"multimodal"`
	VisionModels []string `json:"vision_models"`
}

type MultiLLMClient struct {
	providers map[string]config.Provider
	client    *http.Client
}

var sharedTransport = &http.Transport{
	MaxIdleConns:        20,
	MaxIdleConnsPerHost: 5,
	IdleConnTimeout:     90 * time.Second,
}

func NewMultiLLMClient(providers map[string]config.Provider) *MultiLLMClient {
	return &MultiLLMClient{
		providers: providers,
		client: &http.Client{
			Timeout:   60 * time.Second,
			Transport: sharedTransport,
		},
	}
}

func (c *MultiLLMClient) ListProviders() []ProviderInfo {
	var list []ProviderInfo
	for name, p := range c.providers {
		list = append(list, ProviderInfo{
			Name:         name,
			DefaultModel: p.DefaultModel,
			Models:       p.Models,
			Available:    p.APIKey != "",
			Multimodal:   p.Multimodal,
			VisionModels: p.VisionModels,
		})
	}
	return list
}

func (c *MultiLLMClient) Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error) {
	p, ok := c.providers[provider]
	if !ok {
		return "", fmt.Errorf("unknown provider: %s", provider)
	}
	if p.APIKey == "" {
		return "", fmt.Errorf("provider %s has no API key configured", provider)
	}

	switch p.Protocol {
	case "anthropic", "anthropic_messages":
		return c.chatAnthropic(ctx, p, model, system, prompt, maxTokens)
	case "openai", "openai_chat", "openai_chat_completions":
		return c.chatOpenAI(ctx, p, model, system, prompt, maxTokens)
	case "openai_responses", "openai_responses_api":
		return c.chatOpenAIResponses(ctx, p, model, system, prompt, maxTokens)
	case "gemini", "gemini_generate_content":
		return c.chatGemini(ctx, p, model, system, prompt, maxTokens)
	default:
		return c.chatOpenAI(ctx, p, model, system, prompt, maxTokens)
	}
}

func (c *MultiLLMClient) ChatWithImages(ctx context.Context, provider, model, system, prompt string, maxTokens int, images []ImageContent) (string, error) {
	p, ok := c.providers[provider]
	if !ok {
		return "", fmt.Errorf("unknown provider: %s", provider)
	}
	if p.APIKey == "" {
		return "", fmt.Errorf("provider %s has no API key configured", provider)
	}

	switch p.Protocol {
	case "anthropic", "anthropic_messages":
		return c.chatAnthropicImages(ctx, p, model, system, prompt, maxTokens, images)
	case "openai", "openai_chat", "openai_chat_completions":
		return c.chatOpenAIImages(ctx, p, model, system, prompt, maxTokens, images)
	case "openai_responses", "openai_responses_api":
		return c.chatOpenAIResponsesImages(ctx, p, model, system, prompt, maxTokens, images)
	case "gemini", "gemini_generate_content":
		return c.chatGeminiImages(ctx, p, model, system, prompt, maxTokens, images)
	default:
		return c.chatOpenAIImages(ctx, p, model, system, prompt, maxTokens, images)
	}
}

func (c *MultiLLMClient) IsMultimodal(provider string) bool {
	p, ok := c.providers[provider]
	if !ok {
		return false
	}
	if p.Multimodal {
		return true
	}
	return config.IsKnownVisionModel(p.DefaultModel)
}

func (c *MultiLLMClient) ChatStream(ctx context.Context, provider, model, system, prompt string, maxTokens int, onDelta func(string) error) (string, error) {
	p, ok := c.providers[provider]
	if !ok {
		return "", fmt.Errorf("unknown provider: %s", provider)
	}
	if p.APIKey == "" {
		return "", fmt.Errorf("provider %s has no API key configured", provider)
	}

	switch p.Protocol {
	case "openai", "openai_chat", "openai_chat_completions", "":
		return c.chatOpenAIStream(ctx, p, model, system, prompt, maxTokens, onDelta)
	default:
		content, err := c.Chat(ctx, provider, model, system, prompt, maxTokens)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(content) != "" && onDelta != nil {
			if err := onDelta(content); err != nil {
				return content, err
			}
		}
		return content, nil
	}
}

func (c *MultiLLMClient) chatAnthropic(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"system":     system,
		"messages":   []map[string]string{{"role": "user", "content": prompt}},
	}
	data, _ := json.Marshal(body)

	req, _ := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/messages", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("anthropic API %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse anthropic response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if len(result.Content) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return result.Content[0].Text, nil
}

func (c *MultiLLMClient) chatOpenAI(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": prompt},
		},
	}
	data, _ := json.Marshal(body)

	url := p.BaseURL + "/chat/completions"
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s API %d: %s", model, resp.StatusCode, string(respBody))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse openai response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return result.Choices[0].Message.Content, nil
}

func (c *MultiLLMClient) chatOpenAIStream(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int, onDelta func(string) error) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"stream":     true,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": prompt},
		},
	}
	data, _ := json.Marshal(body)

	url := p.BaseURL + "/chat/completions"
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("%s API %d: %s", model, resp.StatusCode, string(respBody))
	}

	var full strings.Builder
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		var event struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			return full.String(), fmt.Errorf("parse openai stream event: %w (event: %s)", err, payload)
		}
		for _, choice := range event.Choices {
			if choice.Delta.Content == "" {
				continue
			}
			full.WriteString(choice.Delta.Content)
			if onDelta != nil {
				if err := onDelta(choice.Delta.Content); err != nil {
					return full.String(), err
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return full.String(), err
	}
	return full.String(), nil
}

func (c *MultiLLMClient) chatOpenAIResponses(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	body := map[string]any{
		"model":             model,
		"instructions":      system,
		"input":             prompt,
		"max_output_tokens": maxTokens,
	}
	data, _ := json.Marshal(body)

	url := p.BaseURL + "/responses"
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s responses API %d: %s", model, resp.StatusCode, string(respBody))
	}

	var result struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse openai responses response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if result.OutputText != "" {
		return result.OutputText, nil
	}
	for _, output := range result.Output {
		if output.Type != "message" {
			continue
		}
		for _, content := range output.Content {
			if content.Type == "output_text" && content.Text != "" {
				return content.Text, nil
			}
		}
	}
	return "", fmt.Errorf("empty response")
}

func (c *MultiLLMClient) chatGemini(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	body := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": []map[string]string{{"text": prompt}}},
		},
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": system}},
		},
		"generationConfig": map[string]any{
			"maxOutputTokens": maxTokens,
		},
	}
	data, _ := json.Marshal(body)

	url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", p.BaseURL, model, p.APIKey)
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("gemini API %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse gemini response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return result.Candidates[0].Content.Parts[0].Text, nil
}

func (c *MultiLLMClient) chatAnthropicImages(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int, images []ImageContent) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	content := []map[string]any{{"type": "text", "text": prompt}}
	for _, img := range images {
		content = append(content, map[string]any{
			"type": "image",
			"source": map[string]string{
				"type":       "base64",
				"media_type": imageMimeType(img),
				"data":       base64.StdEncoding.EncodeToString(img.Data),
			},
		})
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"system":     system,
		"messages":   []map[string]any{{"role": "user", "content": content}},
	}
	data, _ := json.Marshal(body)

	req, _ := http.NewRequestWithContext(ctx, "POST", p.BaseURL+"/messages", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("anthropic API %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse anthropic response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if len(result.Content) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return result.Content[0].Text, nil
}

func (c *MultiLLMClient) chatOpenAIImages(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int, images []ImageContent) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	userContent := []map[string]any{{"type": "text", "text": prompt}}
	for _, img := range images {
		userContent = append(userContent, map[string]any{
			"type": "image_url",
			"image_url": map[string]string{
				"url": dataURLForImage(img),
			},
		})
	}
	body := map[string]any{
		"model":      model,
		"max_tokens": maxTokens,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": userContent},
		},
	}
	data, _ := json.Marshal(body)

	url := p.BaseURL + "/chat/completions"
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s API %d: %s", model, resp.StatusCode, string(respBody))
	}

	var result struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse openai response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return result.Choices[0].Message.Content, nil
}

func (c *MultiLLMClient) chatOpenAIResponsesImages(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int, images []ImageContent) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	input := []map[string]any{{"type": "input_text", "text": prompt}}
	for _, img := range images {
		input = append(input, map[string]any{
			"type":      "input_image",
			"image_url": dataURLForImage(img),
		})
	}
	body := map[string]any{
		"model":             model,
		"instructions":      system,
		"input":             input,
		"max_output_tokens": maxTokens,
	}
	data, _ := json.Marshal(body)

	url := p.BaseURL + "/responses"
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("%s responses API %d: %s", model, resp.StatusCode, string(respBody))
	}

	var result struct {
		OutputText string `json:"output_text"`
		Output     []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse openai responses response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if result.OutputText != "" {
		return result.OutputText, nil
	}
	for _, output := range result.Output {
		if output.Type != "message" {
			continue
		}
		for _, content := range output.Content {
			if content.Type == "output_text" && content.Text != "" {
				return content.Text, nil
			}
		}
	}
	return "", fmt.Errorf("empty response")
}

func (c *MultiLLMClient) chatGeminiImages(ctx context.Context, p config.Provider, model, system, prompt string, maxTokens int, images []ImageContent) (string, error) {
	if model == "" {
		model = p.DefaultModel
	}
	parts := []map[string]any{{"text": prompt}}
	for _, img := range images {
		parts = append(parts, map[string]any{
			"inlineData": map[string]string{
				"mimeType": imageMimeType(img),
				"data":     base64.StdEncoding.EncodeToString(img.Data),
			},
		})
	}
	body := map[string]any{
		"contents": []map[string]any{
			{"role": "user", "parts": parts},
		},
		"systemInstruction": map[string]any{
			"parts": []map[string]string{{"text": system}},
		},
		"generationConfig": map[string]any{
			"maxOutputTokens": maxTokens,
		},
	}
	data, _ := json.Marshal(body)

	url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", p.BaseURL, model, p.APIKey)
	req, _ := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("gemini API %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse gemini response: %w (body: %s)", err, bodySnippet(respBody))
	}
	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response")
	}
	return result.Candidates[0].Content.Parts[0].Text, nil
}

func imageMimeType(img ImageContent) string {
	if img.MIMEType != "" {
		return img.MIMEType
	}
	return "image/png"
}

func dataURLForImage(img ImageContent) string {
	return fmt.Sprintf("data:%s;base64,%s", imageMimeType(img), base64.StdEncoding.EncodeToString(img.Data))
}

func (c *MultiLLMClient) ListModels(ctx context.Context, provider string) ([]string, error) {
	p, ok := c.providers[provider]
	if !ok {
		return nil, fmt.Errorf("unknown provider: %s", provider)
	}
	if p.APIKey == "" {
		return nil, fmt.Errorf("provider %s has no API key", provider)
	}

	switch p.Protocol {
	case "anthropic", "anthropic_messages":
		return c.listModelsAnthropic(ctx, p)
	case "openai", "openai_chat", "openai_chat_completions", "openai_responses", "openai_responses_api":
		return c.listModelsOpenAI(ctx, p)
	case "gemini", "gemini_generate_content":
		return c.listModelsGemini(ctx, p)
	default:
		return c.listModelsOpenAI(ctx, p)
	}
}

func (c *MultiLLMClient) listModelsOpenAI(ctx context.Context, p config.Provider) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", modelproviders.OpenAICompatibleModelsURL(p.BaseURL), nil)
	modelproviders.ApplyModelListHeaders(req)
	req.Header.Set("Authorization", "Bearer "+p.APIKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return p.Models, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return p.Models, nil
	}

	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	var models []string
	for _, m := range result.Data {
		models = append(models, m.ID)
	}
	if len(models) == 0 {
		return p.Models, nil
	}
	return models, nil
}

func (c *MultiLLMClient) listModelsAnthropic(ctx context.Context, p config.Provider) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, "GET", p.BaseURL+"/models", nil)
	modelproviders.ApplyModelListHeaders(req)
	req.Header.Set("x-api-key", p.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.client.Do(req)
	if err != nil {
		return p.Models, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return p.Models, nil
	}

	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	var models []string
	for _, m := range result.Data {
		models = append(models, m.ID)
	}
	if len(models) == 0 {
		return p.Models, nil
	}
	return models, nil
}

func (c *MultiLLMClient) listModelsGemini(ctx context.Context, p config.Provider) ([]string, error) {
	url := fmt.Sprintf("%s/models?key=%s", p.BaseURL, p.APIKey)
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	modelproviders.ApplyModelListHeaders(req)

	resp, err := c.client.Do(req)
	if err != nil {
		return p.Models, nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return p.Models, nil
	}

	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	json.NewDecoder(resp.Body).Decode(&result)

	var models []string
	for _, m := range result.Models {
		models = append(models, m.Name)
	}
	if len(models) == 0 {
		return p.Models, nil
	}
	return models, nil
}

func bodySnippet(b []byte) string {
	const max = 200
	s := strings.TrimSpace(string(b))
	if len(s) > max {
		return s[:max] + "..."
	}
	return s
}
