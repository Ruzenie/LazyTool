package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/discussion"
	"github.com/ruzenie/lazy-tool/internal/modelproviders"
)

func (s *Server) ListProviderConfigs() []modelproviders.ConfigResponse {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()

	if s.cfg == nil || len(s.cfg.Providers) == 0 {
		return []modelproviders.ConfigResponse{}
	}

	names := make([]string, 0, len(s.cfg.Providers))
	for name, provider := range s.cfg.Providers {
		if modelproviders.ProviderConfigured(provider) {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	providers := make([]modelproviders.ConfigResponse, 0, len(names))
	for _, name := range names {
		providers = append(providers, modelproviders.ProviderResponse(name, s.cfg.Providers[name]))
	}
	return providers
}

func (s *Server) ProbeProviderModels(ctx context.Context, req modelproviders.ProbeModelsRequest) ([]string, error) {
	kind := config.NormalizeProviderKind(req.Kind)
	if !modelproviders.SupportedKind(kind) {
		return nil, modelproviders.InvalidInput("unsupported provider kind")
	}
	protocol := config.NormalizeProtocol(req.Protocol)
	if !modelproviders.SupportedProtocolForKind(kind, protocol) {
		if kind == "text" {
			return nil, modelproviders.InvalidInput("unsupported protocol")
		}
		return nil, modelproviders.InvalidInput("unsupported protocol for provider kind")
	}
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		return nil, modelproviders.InvalidInput("api_key is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		return nil, modelproviders.InvalidInput("base_url is required")
	}
	if kind != "text" {
		models, err := probeMediaModels(ctx, config.Provider{
			Kind:     kind,
			APIKey:   apiKey,
			BaseURL:  baseURL,
			Protocol: protocol,
		})
		if err != nil {
			return nil, modelproviders.InvalidInput(err.Error())
		}
		return modelproviders.CleanModels(models), nil
	}

	models, err := probeTextModels(ctx, config.Provider{
		Kind:     kind,
		APIKey:   apiKey,
		BaseURL:  baseURL,
		Protocol: protocol,
	})
	if err != nil {
		return nil, modelproviders.InvalidInput(err.Error())
	}
	return modelproviders.CleanModels(models), nil
}

func (s *Server) CreateProviderConfig(req modelproviders.UpsertRequest) (modelproviders.ConfigResponse, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return modelproviders.ConfigResponse{}, modelproviders.InvalidInput("provider name is required")
	}

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	if _, exists := s.cfg.Providers[name]; exists {
		return modelproviders.ConfigResponse{}, modelproviders.ErrProviderExists
	}
	provider, err := modelproviders.ProviderFromRequest(req, config.Provider{})
	if err != nil {
		return modelproviders.ConfigResponse{}, err
	}
	if err := s.saveProviderWithOptionsLocked(name, provider, req.SetAsAgentDefault); err != nil {
		return modelproviders.ConfigResponse{}, err
	}
	return modelproviders.ProviderResponse(name, provider), nil
}

func (s *Server) UpsertProviderConfig(name string, req modelproviders.UpsertRequest) (modelproviders.ConfigResponse, error) {
	name = strings.TrimSpace(name)

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	existing := s.cfg.Providers[name]
	provider, err := modelproviders.ProviderFromRequest(req, existing)
	if err != nil {
		return modelproviders.ConfigResponse{}, err
	}
	if err := s.saveProviderWithOptionsLocked(name, provider, req.SetAsAgentDefault); err != nil {
		return modelproviders.ConfigResponse{}, err
	}
	return modelproviders.ProviderResponse(name, provider), nil
}

func (s *Server) DeleteProviderConfig(name string) (bool, error) {
	name = strings.TrimSpace(name)

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	if _, exists := s.cfg.Providers[name]; !exists {
		return false, nil
	}
	delete(s.cfg.Providers, name)
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return false, err
	}
	s.rebuildLLMClientLocked()
	return true, nil
}

func (s *Server) ListProviderModels(ctx context.Context, name string) ([]string, error) {
	s.cfgMu.RLock()
	llmClient := s.llmClient
	provider, ok := s.cfg.Providers[strings.TrimSpace(name)]
	s.cfgMu.RUnlock()

	if !ok {
		return nil, modelproviders.ErrProviderNotFound
	}
	kind := config.NormalizeProviderKind(provider.Kind)
	if kind != "text" {
		models, err := probeMediaModels(ctx, provider)
		if err != nil {
			return nil, modelproviders.InvalidInput(err.Error())
		}
		return modelproviders.CleanModels(models), nil
	}
	if llmClient == nil {
		return nil, modelproviders.ErrNoLLMProviders
	}
	models, err := llmClient.ListModels(ctx, name)
	if err != nil {
		return nil, modelproviders.InvalidInput(err.Error())
	}
	return modelproviders.CleanModels(models), nil
}

func probeMediaModels(ctx context.Context, provider config.Provider) ([]string, error) {
	if strings.TrimSpace(provider.APIKey) == "" {
		return nil, fmt.Errorf("api_key is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("base_url is required")
	}
	protocol := config.NormalizeProtocol(provider.Protocol)
	switch protocol {
	case "openai_chat_completions", "openai_responses_api", "openai_images":
		return listOpenAICompatibleModels(ctx, baseURL, provider.APIKey)
	case "gemini_image", "gemini_video":
		return listGeminiModels(ctx, baseURL, provider.APIKey)
	case "stability_image":
		return listStabilityModels(ctx, baseURL, provider.APIKey)
	case "replicate_predictions":
		return listReplicateModels(ctx, baseURL, provider.APIKey)
	case "fal_queue", "runway_video", "custom_http_json":
		return nil, fmt.Errorf("provider protocol does not support model probing; enter the model id manually")
	default:
		return nil, fmt.Errorf("unsupported protocol for provider kind")
	}
}

func probeTextModels(ctx context.Context, provider config.Provider) ([]string, error) {
	if strings.TrimSpace(provider.APIKey) == "" {
		return nil, fmt.Errorf("api_key is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("base_url is required")
	}
	protocol := config.NormalizeProtocol(provider.Protocol)
	switch protocol {
	case "openai_chat_completions", "openai_responses_api":
		return listOpenAICompatibleModels(ctx, baseURL, provider.APIKey)
	case "gemini_generate_content":
		return listGeminiModels(ctx, baseURL, provider.APIKey)
	case "anthropic_messages":
		return listAnthropicModels(ctx, baseURL, provider.APIKey)
	default:
		return nil, fmt.Errorf("unsupported protocol")
	}
}

func listOpenAICompatibleModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	var lastErr error
	for _, reqURL := range modelproviders.OpenAICompatibleModelURLs(baseURL) {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		modelproviders.ApplyModelListHeaders(req)
		req.Header.Set("Authorization", "Bearer "+apiKey)
		var result struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := decodeModelList(req, &result); err != nil {
			lastErr = err
			if isModelListEndpointMismatch(err) {
				continue
			}
			return nil, err
		}
		models := make([]string, 0, len(result.Data))
		for _, item := range result.Data {
			models = append(models, item.ID)
		}
		return models, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return []string{}, nil
}

func isModelListEndpointMismatch(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "parse model list response") ||
		strings.Contains(msg, "model list API returned HTTP 404:")
}

func listAnthropicModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	modelproviders.ApplyModelListHeaders(req)
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := decodeModelList(req, &result); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(result.Data))
	for _, item := range result.Data {
		models = append(models, item.ID)
	}
	return models, nil
}

func listGeminiModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	reqURL := baseURL + "/models?key=" + url.QueryEscape(apiKey)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	modelproviders.ApplyModelListHeaders(req)
	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := decodeModelList(req, &result); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(result.Models))
	for _, item := range result.Models {
		models = append(models, strings.TrimPrefix(item.Name, "models/"))
	}
	return models, nil
}

func listStabilityModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/v1/engines/list", nil)
	modelproviders.ApplyModelListHeaders(req)
	req.Header.Set("Authorization", "Bearer "+apiKey)
	var result []struct {
		ID string `json:"id"`
	}
	if err := decodeModelList(req, &result); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(result))
	for _, item := range result {
		models = append(models, item.ID)
	}
	return models, nil
}

func listReplicateModels(ctx context.Context, baseURL, apiKey string) ([]string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	modelproviders.ApplyModelListHeaders(req)
	req.Header.Set("Authorization", "Bearer "+apiKey)
	var result struct {
		Results []struct {
			Owner string `json:"owner"`
			Name  string `json:"name"`
		} `json:"results"`
	}
	if err := decodeModelList(req, &result); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(result.Results))
	for _, item := range result.Results {
		if item.Owner != "" && item.Name != "" {
			models = append(models, item.Owner+"/"+item.Name)
		}
	}
	return models, nil
}

func decodeModelList(req *http.Request, target any) error {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail := responseSnippet(respBody)
		if detail == "" {
			return fmt.Errorf("model list API returned HTTP %d", resp.StatusCode)
		}
		return fmt.Errorf("model list API returned HTTP %d: %s", resp.StatusCode, detail)
	}
	if err := json.Unmarshal(respBody, target); err != nil {
		return fmt.Errorf(
			"parse model list response from %s (HTTP %d, Content-Type %s): %w; body: %s",
			req.URL.String(),
			resp.StatusCode,
			resp.Header.Get("Content-Type"),
			err,
			responseSnippet(respBody),
		)
	}
	return nil
}

func responseSnippet(body []byte) string {
	const max = 200
	detail := strings.TrimSpace(string(body))
	detail = strings.Join(strings.Fields(detail), " ")
	if len(detail) > max {
		return detail[:max] + "..."
	}
	return detail
}

func (s *Server) saveProviderLocked(name string, provider config.Provider) error {
	return s.saveProviderWithOptionsLocked(name, provider, false)
}

func (s *Server) saveProviderWithOptionsLocked(name string, provider config.Provider, setAsAgentDefault bool) error {
	if err := modelproviders.ValidateName(name); err != nil {
		return err
	}
	if s.cfg.Providers == nil {
		s.cfg.Providers = map[string]config.Provider{}
	}
	s.cfg.Providers[name] = provider
	if setAsAgentDefault {
		if err := s.setAgentDefaultProviderLocked(name, provider); err != nil {
			return err
		}
	} else {
		s.ensureAgentDefaultProviderLocked(name, provider)
	}
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return err
	}
	s.rebuildLLMClientLocked()
	return nil
}

func (s *Server) setAgentDefaultProviderLocked(name string, provider config.Provider) error {
	if config.NormalizeProviderKind(provider.Kind) != "text" {
		return errString("agent provider must be text")
	}
	if strings.TrimSpace(provider.APIKey) == "" {
		return errString("agent provider has no API key")
	}
	model := strings.TrimSpace(provider.DefaultModel)
	if model == "" {
		return errString("agent model is required")
	}
	s.cfg.Agent.Provider = name
	s.cfg.Agent.Model = model
	return nil
}

func (s *Server) ensureAgentDefaultProviderLocked(name string, provider config.Provider) {
	if config.NormalizeProviderKind(provider.Kind) != "text" {
		return
	}
	if strings.TrimSpace(provider.APIKey) == "" || strings.TrimSpace(provider.DefaultModel) == "" {
		return
	}
	if providerName, _, _ := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers); providerName != "" {
		return
	}
	s.cfg.Agent.Provider = name
	s.cfg.Agent.Model = strings.TrimSpace(provider.DefaultModel)
}

func (s *Server) ensureAgentDefaultFromProvidersLocked() (bool, error) {
	if s.cfg == nil || len(s.cfg.Providers) == 0 {
		return false, nil
	}
	if providerName, _, _ := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers); providerName != "" {
		return false, nil
	}
	names := make([]string, 0, len(s.cfg.Providers))
	for name, provider := range s.cfg.Providers {
		if config.NormalizeProviderKind(provider.Kind) == "text" && strings.TrimSpace(provider.APIKey) != "" && strings.TrimSpace(provider.DefaultModel) != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return false, nil
	}
	name := names[0]
	s.cfg.Agent.Provider = name
	s.cfg.Agent.Model = strings.TrimSpace(s.cfg.Providers[name].DefaultModel)
	if strings.TrimSpace(s.cfgPath) == "" {
		return true, nil
	}
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Server) rebuildLLMClientLocked() {
	textProviders := map[string]config.Provider{}
	for name, provider := range s.cfg.Providers {
		if config.NormalizeProviderKind(provider.Kind) == "text" {
			textProviders[name] = provider
		}
	}
	if len(textProviders) == 0 {
		s.llmClient = nil
		return
	}
	s.llmClient = discussion.NewMultiLLMClient(textProviders)
}
