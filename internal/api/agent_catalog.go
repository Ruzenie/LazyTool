package api

import (
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentcatalog"
)

func (s *Server) ListAgentCatalogItems(enabledOnly bool, availableIn string) ([]agentcatalog.Item, error) {
	items, err := s.agentCatalogStore().List()
	if err != nil {
		return nil, err
	}
	filtered := make([]agentcatalog.Item, 0, len(items))
	for _, item := range items {
		if enabledOnly && !item.Enabled {
			continue
		}
		if strings.TrimSpace(availableIn) != "" && !containsCatalogString(item.AvailableIn, availableIn) {
			continue
		}
		filtered = append(filtered, item)
	}
	return filtered, nil
}

func (s *Server) SetAgentCatalogEnabled(id string, enabled bool) (agentcatalog.Item, error) {
	return s.agentCatalogStore().SetEnabled(id, enabled)
}

func (s *Server) CreateCustomAgentCatalog(req agentcatalog.CustomAgentRequest) (agentcatalog.Item, error) {
	return s.agentCatalogStore().CreateCustom(req)
}

func (s *Server) UpdateCustomAgentCatalog(id string, req agentcatalog.CustomAgentRequest) (agentcatalog.Item, error) {
	return s.agentCatalogStore().UpdateCustom(id, req)
}

func (s *Server) DeleteCustomAgentCatalog(id string) error {
	return s.agentCatalogStore().DeleteCustom(id)
}

func (s *Server) agentCatalogStore() *agentcatalog.Store {
	if s.agentCatalog == nil {
		s.agentCatalog = agentcatalog.NewStore(userAutomationDirectory())
	}
	return s.agentCatalog
}

func containsCatalogString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
