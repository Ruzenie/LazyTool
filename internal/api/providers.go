package api

import (
	"context"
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
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		return nil, modelproviders.InvalidInput("api_key is required")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(req.BaseURL), "/")
	if baseURL == "" {
		return nil, modelproviders.InvalidInput("base_url is required")
	}
	protocol := config.NormalizeProtocol(req.Protocol)
	if !modelproviders.SupportedProtocol(protocol) {
		return nil, modelproviders.InvalidInput("unsupported protocol")
	}

	client := discussion.NewMultiLLMClient(map[string]config.Provider{
		"probe": {
			APIKey:   apiKey,
			BaseURL:  baseURL,
			Protocol: protocol,
		},
	})
	models, err := client.ListModels(ctx, "probe")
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
	if config.NormalizeProviderKind(provider.Kind) != "text" {
		return nil, modelproviders.InvalidInput("provider kind does not support model listing")
	}
	if llmClient == nil {
		return nil, modelproviders.ErrNoLLMProviders
	}
	models, err := llmClient.ListModels(ctx, name)
	if err != nil {
		return nil, modelproviders.InvalidInput(err.Error())
	}
	return models, nil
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
