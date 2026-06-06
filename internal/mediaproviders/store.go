package mediaproviders

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

type TaskStore struct {
	mu   sync.Mutex
	path string
}

func NewTaskStore(dir string) *TaskStore {
	_ = os.MkdirAll(dir, 0o755)
	return &TaskStore{path: filepath.Join(dir, "media_tasks.json")}
}

func (s *TaskStore) Save(task MediaTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tasks, err := s.readLocked()
	if err != nil {
		return err
	}
	tasks[task.ID] = task
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o644)
}

func (s *TaskStore) Get(id string) (MediaTask, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tasks, err := s.readLocked()
	if err != nil {
		return MediaTask{}, false, err
	}
	task, ok := tasks[id]
	return task, ok, nil
}

func (s *TaskStore) readLocked() (map[string]MediaTask, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return map[string]MediaTask{}, nil
	}
	if err != nil {
		return nil, err
	}
	tasks := map[string]MediaTask{}
	if err := json.Unmarshal(data, &tasks); err != nil {
		return nil, err
	}
	return tasks, nil
}
