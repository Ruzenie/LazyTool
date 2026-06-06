package api

import (
	"github.com/ruzenie/lazy-tool/internal/config"
)

func (s *Server) ResearchConfigSnapshot() config.ResearchConfig {
	s.cfgMu.RLock()
	defer s.cfgMu.RUnlock()
	if s.cfg == nil {
		return config.ResearchConfig{
			Budget:     config.DefaultResearchBudget(),
			DeepBudget: config.DefaultDeepResearchBudget(),
		}
	}
	return s.cfg.Research
}

func (s *Server) UpdateResearchConfigSnapshot(req config.ResearchConfig) (config.ResearchConfig, error) {
	if s.cfg == nil || s.cfgPath == "" {
		return config.ResearchConfig{}, errString("config is not writable")
	}
	config.NormalizeResearchConfig(&req)
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	s.cfg.Research = req
	if err := config.Save(s.cfgPath, s.cfg); err != nil {
		return config.ResearchConfig{}, err
	}
	return s.cfg.Research, nil
}
