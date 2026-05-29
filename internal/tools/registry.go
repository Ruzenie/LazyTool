package tools

import (
	"sort"
	"strings"
	"sync"
)

type Registry struct {
	mu    sync.RWMutex
	tools map[string]ToolDefinition
}

func NewRegistry() *Registry {
	return &Registry{tools: map[string]ToolDefinition{}}
}

func (r *Registry) Register(def ToolDefinition) *ToolError {
	def.Name = strings.TrimSpace(def.Name)
	def.Title = strings.TrimSpace(def.Title)
	def.Description = strings.TrimSpace(def.Description)
	if def.Name == "" {
		err := ErrInvalidInput
		err.Message = "tool name is required"
		return &err
	}
	if def.Title == "" {
		def.Title = def.Name
	}
	if def.Description == "" {
		err := ErrInvalidInput
		err.Message = "tool description is required"
		return &err
	}
	if def.Risk == "" {
		err := ErrInvalidInput
		err.Message = "tool risk is required"
		return &err
	}
	if def.Fingerprint == nil {
		err := ErrInvalidInput
		err.Message = "tool fingerprint is required"
		return &err
	}
	if def.Summary == nil {
		err := ErrInvalidInput
		err.Message = "tool summary is required"
		return &err
	}
	if def.Executor == nil {
		def.Executor = noopExecutor{}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[def.Name]; exists {
		err := ErrInvalidInput
		err.Message = "tool already registered: " + def.Name
		return &err
	}
	def.Permissions = append([]Permission(nil), def.Permissions...)
	def.Scopes = append([]string(nil), def.Scopes...)
	r.tools[def.Name] = def
	return nil
}

func (r *Registry) Get(name string) (ToolDefinition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	def, ok := r.tools[name]
	if !ok {
		return ToolDefinition{}, false
	}
	def.Permissions = append([]Permission(nil), def.Permissions...)
	def.Scopes = append([]string(nil), def.Scopes...)
	return def, true
}

func (r *Registry) List() []PublicDefinition {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]PublicDefinition, 0, len(r.tools))
	for _, def := range r.tools {
		items = append(items, publicDefinition(def))
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})
	return items
}

func publicDefinition(def ToolDefinition) PublicDefinition {
	return PublicDefinition{
		Name:            def.Name,
		Title:           def.Title,
		Description:     def.Description,
		Category:        def.Category,
		InputSchema:     def.InputSchema,
		OutputSchema:    def.OutputSchema,
		Risk:            def.Risk,
		Permissions:     append([]Permission(nil), def.Permissions...),
		Scopes:          append([]string(nil), def.Scopes...),
		SupportsPreview: def.SupportsPreview,
		AllowWhitelist:  def.AllowWhitelist,
	}
}
