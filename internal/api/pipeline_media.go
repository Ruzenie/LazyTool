package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
	"github.com/ruzenie/lazy-tool/internal/agentruntime/pipeline"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/outputcapture"
	"github.com/ruzenie/lazy-tool/internal/search"
)

var imageGenerationHTTPClient = &http.Client{Timeout: 2 * time.Minute}

func init() {
	registerAgentPipeline(agentPipeline{
		Intent:     AgentIntentMedia,
		Order:      25,
		RouterHint: "media：用户想生成、绘制或创建图片/照片/图像，使用设置里的媒体生成默认图片模型。",
		Examples: []agentRouteExample{
			{Input: "生成一张小狗的照片", Intent: AgentIntentMedia, Query: "一张小狗的照片", Reason: "图片生成请求"},
		},
		Handle: func(s *Server, ctx context.Context, route AgentRoute, req agentapi.ChatRequest, _ func(step agentapi.SearchStep)) agentapi.ChatResponse {
			return s.runAgentMediaPipeline(ctx, route, req)
		},
	})
}

func (s *Server) runAgentMediaPipeline(ctx context.Context, route AgentRoute, req agentapi.ChatRequest) agentapi.ChatResponse {
	prompt := mediaPromptForRequest(route, req)
	response := agentapi.ChatResponse{
		Actions:         []agentapi.Action{},
		Knowledge:       []agentapi.KnowledgeItem{},
		SearchPerformed: false,
		Pipeline:        string(AgentIntentMedia),
	}
	if prompt == "" {
		response.Message = "请告诉我要生成什么图片。"
		response.Memory = memoryForAgentResponse(req, response)
		return response
	}

	media, providerName, err := s.generateImageMedia(ctx, prompt)
	if err != nil {
		response.Message = "图片生成失败：" + err.Error()
		response.Memory = memoryForAgentResponse(req, response)
		return response
	}
	media = s.captureGeneratedMedia(ctx, media, req, prompt)
	response.Message = "已生成图片。"
	response.Provider = providerName
	response.Media = media
	response.Memory = memoryForAgentResponse(req, response)
	return response
}

type agentTurnMediaHandler struct {
	s *Server
}

func (h agentTurnMediaHandler) Handle(ctx context.Context, turn pipeline.Turn, emit pipeline.EventSink) (contract.AgentTurnResult, error) {
	if emit != nil {
		emit(contract.EventPipelineStarted, map[string]any{"kind": string(contract.IntentKindMedia), "handler": "media"})
	}
	if h.s == nil {
		return contract.AgentTurnResult{}, fmt.Errorf("media handler server is nil")
	}
	req := agentapi.ChatRequest{
		SessionID: turn.Request.SessionID,
		Message:   turn.Request.Message,
		History:   turn.Request.History,
	}
	response := h.s.runAgentMediaPipeline(ctx, agentRouteForMediaTurn(turn), req)
	artifact := contract.AgentArtifact{
		Type:  "media.generated",
		Title: "生成媒体",
		Payload: map[string]any{
			"media": response.Media,
		},
	}
	if len(response.Media) == 0 {
		artifact.Payload = map[string]any{}
	}
	return contract.AgentTurnResult{
		Message:   response.Message,
		Artifacts: []contract.AgentArtifact{artifact},
		Trace: []contract.TraceItem{
			{
				Component: "router",
				Message:   "media route selected",
				Data:      map[string]any{"kind": string(contract.IntentKindMedia), "name": turn.Route.Name},
			},
			{
				Component: "media",
				Message:   "image generation completed",
				Data:      map[string]any{"media_count": len(response.Media), "provider": response.Provider},
			},
		},
	}, nil
}

func agentRouteForMediaTurn(turn pipeline.Turn) AgentRoute {
	query := strings.TrimSpace(turn.Route.Query)
	if query == "" {
		query = strings.TrimSpace(turn.Request.Message)
	}
	return AgentRoute{
		Intent:     AgentIntentMedia,
		Query:      query,
		Confidence: turn.Route.Confidence,
		Source:     "router",
	}
}

func mediaPromptForRequest(route AgentRoute, req agentapi.ChatRequest) string {
	prompt := strings.TrimSpace(route.SearchQuery())
	if prompt == "" {
		prompt = strings.TrimSpace(req.Message)
	}
	return trimImageGenerationWording(prompt)
}

func trimImageGenerationWording(prompt string) string {
	prompt = strings.TrimSpace(prompt)
	replacements := []string{
		"帮我", "请", "麻烦", "生成一张", "生成一个", "生成", "画一张", "画一个", "画",
		"创建一张", "创建一个", "创建", "做一张", "出一张",
	}
	for _, old := range replacements {
		prompt = strings.ReplaceAll(prompt, old, " ")
	}
	prompt = strings.Join(strings.Fields(prompt), " ")
	return strings.Trim(prompt, " \t\r\n，。；;：:,.!?！？“”\"'")
}

func (s *Server) generateImageMedia(ctx context.Context, prompt string) ([]search.MediaResult, string, error) {
	s.cfgMu.RLock()
	if s.cfg == nil {
		s.cfgMu.RUnlock()
		return nil, "", fmt.Errorf("媒体生成配置不可用")
	}
	mediaCfg := s.cfg.Media.Image
	providerName := strings.TrimSpace(mediaCfg.Provider)
	model := strings.TrimSpace(mediaCfg.Model)
	provider, ok := s.cfg.Providers[providerName]
	s.cfgMu.RUnlock()

	if providerName == "" || model == "" {
		return nil, "", fmt.Errorf("请先在设置里配置图片生成默认模型")
	}
	if !ok {
		return nil, "", fmt.Errorf("图片 provider 不存在：%s", providerName)
	}
	if config.NormalizeProviderKind(provider.Kind) != "image" {
		return nil, "", fmt.Errorf("图片 provider 类型不是 image")
	}
	if strings.TrimSpace(provider.APIKey) == "" {
		return nil, "", fmt.Errorf("图片 provider 未配置 API Key")
	}

	protocol := config.NormalizeProtocol(provider.Protocol)
	switch protocol {
	case "openai_images", "openai_chat_completions", "openai_responses_api":
		media, err := generateOpenAICompatibleImage(ctx, provider, model, prompt)
		return media, providerName, err
	default:
		return nil, providerName, fmt.Errorf("当前图片协议 %s 还未接入直接生成，请使用 OpenAI Images 或 OpenAI 兼容图片 provider", protocol)
	}
}

func generateOpenAICompatibleImage(ctx context.Context, provider config.Provider, model, prompt string) ([]search.MediaResult, error) {
	endpoint, err := openAICompatibleImageGenerationURL(provider.BaseURL)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"model":  model,
		"prompt": prompt,
		"n":      1,
		"size":   "1024x1024",
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+provider.APIKey)
	req.Header.Set("User-Agent", "LazyTool/1.0")

	resp, err := imageGenerationHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := responseSnippet(respBody)
		if detail == "" {
			return nil, fmt.Errorf("图片生成 API 返回 HTTP %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("图片生成 API 返回 HTTP %d：%s", resp.StatusCode, detail)
	}

	var result struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("解析图片生成响应失败：%w；body: %s", err, responseSnippet(respBody))
	}
	media := make([]search.MediaResult, 0, len(result.Data))
	for index, item := range result.Data {
		if strings.TrimSpace(item.B64JSON) == "" && strings.TrimSpace(item.URL) == "" {
			continue
		}
		media = append(media, search.MediaResult{
			ID:         fmt.Sprintf("generated-image-%d-%d", time.Now().UnixNano(), index),
			Kind:       search.MediaImage,
			Title:      "生成图片",
			MediaURL:   strings.TrimSpace(item.URL),
			Base64Data: strings.TrimSpace(item.B64JSON),
			MIMEType:   "image/png",
		})
	}
	if len(media) == 0 {
		return nil, fmt.Errorf("图片生成响应里没有可展示图片")
	}
	return media, nil
}

func (s *Server) captureGeneratedMedia(ctx context.Context, media []search.MediaResult, req agentapi.ChatRequest, prompt string) []search.MediaResult {
	if len(media) == 0 {
		return media
	}
	var assetRegistrar outputcapture.AssetRegistrar
	if s.assetService != nil {
		assetRegistrar = s.assetService
	}
	capture := outputcapture.NewService(outputcapture.Options{Assets: assetRegistrar})
	for index := range media {
		item := &media[index]
		captured := capture.Capture(ctx, outputcapture.Request{
			Type:       outputcapture.OutputTypeImage,
			Title:      item.Title,
			URI:        item.MediaURL,
			Base64Data: captureBase64Payload(item.Base64Data),
			MIMEType:   item.MIMEType,
			Source: outputcapture.Source{
				Type: outputcapture.SourceTypeConversation,
				ID:   mediaOriginID(req, item.ID),
			},
			Metadata: map[string]string{
				"prompt":       prompt,
				"media_id":     item.ID,
				"session_id":   strings.TrimSpace(req.SessionID),
				"source_url":   strings.TrimSpace(item.SourceURL),
				"capture_path": "agent_media_pipeline",
			},
		})
		item.AssetID = captured.AssetID
		item.CaptureStatus = string(captured.Status)
		item.CaptureError = captured.Error
		if captured.Status == outputcapture.StatusStored && strings.TrimSpace(captured.URI) != "" {
			item.MediaURL = strings.TrimSpace(captured.URI)
		}
	}
	return media
}

func captureBase64Payload(payload string) string {
	payload = strings.TrimSpace(payload)
	if strings.HasPrefix(strings.ToLower(payload), "data:") {
		_, value, ok := strings.Cut(payload, ",")
		if ok {
			return strings.TrimSpace(value)
		}
	}
	return payload
}

func mediaOriginID(req agentapi.ChatRequest, mediaID string) string {
	parts := []string{}
	if sessionID := strings.TrimSpace(req.SessionID); sessionID != "" {
		parts = append(parts, sessionID)
	}
	if message := strings.TrimSpace(req.Message); message != "" {
		parts = append(parts, "message="+message)
	}
	if mediaID = strings.TrimSpace(mediaID); mediaID != "" {
		parts = append(parts, "media="+mediaID)
	}
	return strings.Join(parts, ":")
}

func openAICompatibleImageGenerationURL(baseURL string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if trimmed == "" {
		return "", fmt.Errorf("图片 provider base_url 为空")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", fmt.Errorf("图片 provider base_url 无效")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) >= 2 && parts[len(parts)-2] == "images" && parts[len(parts)-1] == "generations" {
		return parsed.String(), nil
	}
	if len(parts) == 1 && parts[0] == "" {
		parts = []string{"v1", "images", "generations"}
	} else if mediaPathContainsVersion(parts) {
		parts = append(parts, "images", "generations")
	} else {
		parts = append(parts, "v1", "images", "generations")
	}
	parsed.Path = "/" + strings.Join(parts, "/")
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String(), nil
}

func mediaPathContainsVersion(parts []string) bool {
	for _, part := range parts {
		if len(part) < 2 || part[0] != 'v' {
			continue
		}
		allDigits := true
		for _, r := range part[1:] {
			if r < '0' || r > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return true
		}
	}
	return false
}
