package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/ruzenie/lazy-tool/internal/config"
	"github.com/ruzenie/lazy-tool/internal/discussion"
)

type ProviderProtocolInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type ProviderConfigResponse struct {
	Name             string   `json:"name"`
	APIKeyConfigured bool     `json:"api_key_configured"`
	BaseURL          string   `json:"base_url"`
	DefaultModel     string   `json:"default_model"`
	Protocol         string   `json:"protocol"`
	Models           []string `json:"models"`
	Available        bool     `json:"available"`
}

type UpsertProviderRequest struct {
	Name              string   `json:"name"`
	APIKey            *string  `json:"api_key"`
	ClearAPIKey       bool     `json:"clear_api_key"`
	BaseURL           string   `json:"base_url"`
	DefaultModel      string   `json:"default_model"`
	Protocol          string   `json:"protocol"`
	Models            []string `json:"models"`
	SetAsAgentDefault bool     `json:"set_as_agent_default"`
}

type ProbeProviderModelsRequest struct {
	APIKey   string `json:"api_key"`
	BaseURL  string `json:"base_url"`
	Protocol string `json:"protocol"`
}

var providerNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func (s *Server) ListProviderProtocols(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, []ProviderProtocolInfo{
		{
			ID:          "anthropic_messages",
			Label:       "Anthropic Messages (原生)",
			Description: "Anthropic /messages 协议。",
		},
		{
			ID:          "openai_chat_completions",
			Label:       "OpenAI Chat Completions (需开启路由)",
			Description: "OpenAI 兼容 /chat/completions 协议。",
		},
		{
			ID:          "openai_responses_api",
			Label:       "OpenAI Responses API (需开启路由)",
			Description: "OpenAI /responses 协议。",
		},
		{
			ID:          "gemini_generate_content",
			Label:       "Gemini Native generateContent (需开启路由)",
			Description: "Google Gemini generateContent 协议。",
		},
	})
}

func (s *Server) ListProviders(w http.ResponseWriter, r *http.Request) {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()

	if s.cfg == nil || len(s.cfg.Providers) == 0 {
		writeJSON(w, http.StatusOK, []ProviderConfigResponse{})
		return
	}

	names := make([]string, 0, len(s.cfg.Providers))
	for name, provider := range s.cfg.Providers {
		if providerConfigured(provider) {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	providers := make([]ProviderConfigResponse, 0, len(names))
	for _, name := range names {
		providers = append(providers, providerResponse(name, s.cfg.Providers[name]))
	}
	writeJSON(w, http.StatusOK, providers)
}

func (s *Server) ProbeProviderModels(w http.ResponseWriter, r *http.Request) {
	var req ProbeProviderModelsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		http.Error(w, "api_key is required", http.StatusBadRequest)
		return
	}
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		http.Error(w, "base_url is required", http.StatusBadRequest)
		return
	}
	protocol := config.NormalizeProtocol(req.Protocol)
	if !isSupportedProtocol(protocol) {
		http.Error(w, "unsupported protocol", http.StatusBadRequest)
		return
	}

	client := discussion.NewMultiLLMClient(map[string]config.Provider{
		"probe": {
			APIKey:   apiKey,
			BaseURL:  baseURL,
			Protocol: protocol,
		},
	})
	models, err := client.ListModels(r.Context(), "probe")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": "probe", "models": cleanModels(models)})
}

func (s *Server) CreateProvider(w http.ResponseWriter, r *http.Request) {
	var req UpsertProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		http.Error(w, "provider name is required", http.StatusBadRequest)
		return
	}

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	if _, exists := s.cfg.Providers[name]; exists {
		http.Error(w, "provider already exists", http.StatusConflict)
		return
	}
	provider, err := providerFromRequest(req, config.Provider{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.saveProviderWithOptionsLocked(name, provider, req.SetAsAgentDefault); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, providerResponse(name, provider))
}

func (s *Server) UpsertProvider(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	var req UpsertProviderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	existing := s.cfg.Providers[name]
	provider, err := providerFromRequest(req, existing)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := s.saveProviderWithOptionsLocked(name, provider, req.SetAsAgentDefault); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, providerResponse(name, provider))
}

func (s *Server) DeleteProvider(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()

	if _, exists := s.cfg.Providers[name]; !exists {
		http.Error(w, "provider not found", http.StatusNotFound)
		return
	}
	delete(s.cfg.Providers, name)
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.rebuildLLMClientLocked()
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted", "name": name})
}

func (s *Server) ListModels(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	s.cfgMu.RLock()
	llmClient := s.llmClient
	s.cfgMu.RUnlock()

	if llmClient == nil {
		http.Error(w, "no LLM providers configured", http.StatusServiceUnavailable)
		return
	}
	models, err := llmClient.ListModels(r.Context(), name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": name, "models": models})
}

func providerFromRequest(req UpsertProviderRequest, existing config.Provider) (config.Provider, error) {
	protocol := config.NormalizeProtocol(req.Protocol)
	if !isSupportedProtocol(protocol) {
		return config.Provider{}, errString("unsupported protocol")
	}

	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		return config.Provider{}, errString("base_url is required")
	}
	defaultModel := strings.TrimSpace(req.DefaultModel)
	if defaultModel == "" {
		return config.Provider{}, errString("default_model is required")
	}

	apiKey := existing.APIKey
	if req.APIKey != nil {
		apiKey = strings.TrimSpace(*req.APIKey)
	}
	if req.ClearAPIKey {
		apiKey = ""
	}

	return config.Provider{
		APIKey:       apiKey,
		BaseURL:      baseURL,
		DefaultModel: defaultModel,
		Protocol:     protocol,
		Models:       cleanModels(req.Models),
	}, nil
}

func (s *Server) saveProviderLocked(name string, provider config.Provider) error {
	return s.saveProviderWithOptionsLocked(name, provider, false)
}

func (s *Server) saveProviderWithOptionsLocked(name string, provider config.Provider, setAsAgentDefault bool) error {
	if !providerNameRe.MatchString(name) {
		return errString("provider name must start with a letter or digit and contain only letters, digits, underscore, or dash")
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
	if strings.TrimSpace(provider.APIKey) == "" {
		return errString("agent provider has no API key")
	}
	model := strings.TrimSpace(provider.DefaultModel)
	if model == "" {
		return errString("agent model is required")
	}
	s.cfg.Agent = config.AgentConfig{
		Provider: name,
		Model:    model,
	}
	return nil
}

func (s *Server) ensureAgentDefaultProviderLocked(name string, provider config.Provider) {
	if strings.TrimSpace(provider.APIKey) == "" || strings.TrimSpace(provider.DefaultModel) == "" {
		return
	}
	if providerName, _, _ := configuredAgentProvider(s.cfg.Agent, s.cfg.Providers); providerName != "" {
		return
	}
	s.cfg.Agent = config.AgentConfig{
		Provider: name,
		Model:    strings.TrimSpace(provider.DefaultModel),
	}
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
		if strings.TrimSpace(provider.APIKey) != "" && strings.TrimSpace(provider.DefaultModel) != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return false, nil
	}
	name := names[0]
	s.cfg.Agent = config.AgentConfig{
		Provider: name,
		Model:    strings.TrimSpace(s.cfg.Providers[name].DefaultModel),
	}
	if strings.TrimSpace(s.cfgPath) == "" {
		return true, nil
	}
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Server) rebuildLLMClientLocked() {
	if len(s.cfg.Providers) == 0 {
		s.llmClient = nil
		return
	}
	s.llmClient = discussion.NewMultiLLMClient(s.cfg.Providers)
}

func providerResponse(name string, provider config.Provider) ProviderConfigResponse {
	protocol := config.NormalizeProtocol(provider.Protocol)
	if protocol == "" {
		protocol = provider.Protocol
	}
	return ProviderConfigResponse{
		Name:             name,
		APIKeyConfigured: provider.APIKey != "",
		BaseURL:          provider.BaseURL,
		DefaultModel:     provider.DefaultModel,
		Protocol:         protocol,
		Models:           cleanModels(provider.Models),
		Available:        provider.APIKey != "",
	}
}

func providerConfigured(provider config.Provider) bool {
	return strings.TrimSpace(provider.APIKey) != ""
}

func cleanModels(models []string) []string {
	seen := map[string]bool{}
	cleaned := make([]string, 0, len(models))
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" || seen[model] {
			continue
		}
		seen[model] = true
		cleaned = append(cleaned, model)
	}
	return cleaned
}

func isSupportedProtocol(protocol string) bool {
	switch protocol {
	case "anthropic_messages", "openai_chat_completions", "openai_responses_api", "gemini_generate_content":
		return true
	default:
		return false
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(payload)
}

type errString string

func (e errString) Error() string { return string(e) }
