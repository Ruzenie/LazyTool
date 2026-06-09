package api

import (
	"strings"

	"github.com/ruzenie/lazy-tool/internal/config"
)

func (s *Server) MediaConfigSnapshot() config.MediaConfig {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		return config.MediaConfig{}
	}
	return s.cfg.Media
}

func (s *Server) UpdateMediaConfigSnapshot(req config.MediaConfig) (config.MediaConfig, error) {
	if s.cfg == nil || s.cfgPath == "" {
		return config.MediaConfig{}, errString("config is not writable")
	}
	if err := s.validateMediaConfig(req); err != nil {
		return config.MediaConfig{}, err
	}

	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.cfg.Media = req
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return config.MediaConfig{}, err
	}
	return s.cfg.Media, nil
}

func (s *Server) validateMediaConfig(req config.MediaConfig) error {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if err := validateMediaModelConfig(req.Image, "image", s.cfg.Providers, "image"); err != nil {
		return err
	}
	if err := validateMediaModelConfig(req.Video, "video", s.cfg.Providers, "video"); err != nil {
		return err
	}
	return nil
}

func validateMediaModelConfig(media config.MediaProviderConfig, label string, providers map[string]config.Provider, requiredKind string) error {
	providerName := strings.TrimSpace(media.Provider)
	model := strings.TrimSpace(media.Model)
	if providerName == "" && model == "" {
		return nil
	}
	if providerName == "" {
		return errString(label + " provider is required")
	}
	if model == "" {
		return errString(label + " model is required")
	}
	provider, ok := providers[providerName]
	if !ok {
		return errString(label + " provider not found")
	}
	if strings.TrimSpace(provider.APIKey) == "" {
		return errString(label + " provider has no API key")
	}
	if config.NormalizeProviderKind(provider.Kind) != requiredKind {
		return errString(label + " provider kind mismatch")
	}
	return nil
}
