package executors

import (
	"context"
	"fmt"
	"sync"
)

type Manager struct {
	mu        sync.RWMutex
	executors map[string]Executor
}

func NewManager() *Manager {
	return &Manager{executors: make(map[string]Executor)}
}

func (m *Manager) Register(e Executor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.executors[e.Name()] = e
}

func (m *Manager) Get(name string) (Executor, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	e, ok := m.executors[name]
	if !ok {
		return nil, fmt.Errorf("executor %q not found", name)
	}
	return e, nil
}

func (m *Manager) Execute(ctx context.Context, executorName string, task Task) (Result, error) {
	e, err := m.Get(executorName)
	if err != nil {
		return Result{}, err
	}
	return e.Execute(ctx, task)
}

func (m *Manager) List() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	names := make([]string, 0, len(m.executors))
	for name := range m.executors {
		names = append(names, name)
	}
	return names
}
