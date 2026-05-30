package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type WhitelistKey struct {
	Action           string `json:"action,omitempty"`
	Target           string `json:"target,omitempty"`
	DeviceID         string `json:"device_id"`
	ToolName         string `json:"tool_name,omitempty"`
	CallerScope      string `json:"caller_scope,omitempty"`
	InputFingerprint string `json:"input_fingerprint,omitempty"`
}

type Store struct {
	mu        sync.Mutex
	dir       string
	previews  map[string]Preview
	whitelist map[WhitelistKey]bool
}

func NewStore(dir string) *Store {
	store := &Store{
		dir:       dir,
		previews:  map[string]Preview{},
		whitelist: map[WhitelistKey]bool{},
	}
	_ = os.MkdirAll(dir, 0o755)
	store.loadWhitelist()
	return store
}

func (s *Store) SavePreview(preview Preview) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.previews[preview.ID] = clonePreview(preview)
}

func (s *Store) GetPreview(id string) (Preview, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	preview, ok := s.previews[id]
	if !ok {
		return Preview{}, false
	}
	if !preview.ExpiresAt.IsZero() && time.Now().After(preview.ExpiresAt) {
		delete(s.previews, id)
		return Preview{}, false
	}
	return clonePreview(preview), true
}

func (s *Store) GetPreviewRaw(id string) (Preview, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	preview, ok := s.previews[id]
	if !ok {
		return Preview{}, false
	}
	return clonePreview(preview), true
}

func (s *Store) IsWhitelisted(key WhitelistKey) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.whitelist[key]
}

func (s *Store) SetWhitelist(key WhitelistKey, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	candidate := make(map[WhitelistKey]bool, len(s.whitelist)+1)
	for existingKey, whitelisted := range s.whitelist {
		candidate[existingKey] = whitelisted
	}
	if enabled {
		candidate[key] = true
	} else {
		delete(candidate, key)
	}
	if err := s.saveWhitelistLocked(candidate); err != nil {
		return err
	}
	s.whitelist = candidate
	return nil
}

func (s *Store) AppendAudit(entry AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.readAuditLocked()
	if err != nil {
		return err
	}
	entries = append([]AuditEntry{entry}, entries...)
	if len(entries) > 500 {
		entries = entries[:500]
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.auditPath(), data, 0o644)
}

func (s *Store) ListAudit(limit int) ([]AuditEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := s.readAuditLocked()
	if err != nil {
		return nil, err
	}
	if limit > 0 && len(entries) > limit {
		return entries[:limit], nil
	}
	return entries, nil
}

func (s *Store) loadWhitelist() {
	data, err := os.ReadFile(s.whitelistPath())
	if err != nil {
		return
	}
	var keys []WhitelistKey
	if json.Unmarshal(data, &keys) != nil {
		return
	}
	for _, key := range keys {
		s.whitelist[key] = true
	}
}

func (s *Store) saveWhitelistLocked(whitelist map[WhitelistKey]bool) error {
	keys := make([]WhitelistKey, 0, len(whitelist))
	for key := range whitelist {
		keys = append(keys, key)
	}
	data, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.whitelistPath(), data, 0o644)
}

func (s *Store) readAuditLocked() ([]AuditEntry, error) {
	data, err := os.ReadFile(s.auditPath())
	if os.IsNotExist(err) {
		return []AuditEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []AuditEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *Store) whitelistPath() string {
	return filepath.Join(s.dir, "automation_whitelist.json")
}

func (s *Store) auditPath() string {
	return filepath.Join(s.dir, "automation_audit.json")
}

func clonePreview(preview Preview) Preview {
	if preview.Parameters != nil {
		parameters := make(map[string]string, len(preview.Parameters))
		for key, value := range preview.Parameters {
			parameters[key] = value
		}
		preview.Parameters = parameters
	}
	if preview.Input != nil {
		input := make(map[string]any, len(preview.Input))
		for key, value := range preview.Input {
			input[key] = cloneInputValue(value)
		}
		preview.Input = input
	}
	if preview.Permissions != nil {
		preview.Permissions = append([]Permission(nil), preview.Permissions...)
	}
	return preview
}

func cloneInputValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		cloned := make(map[string]any, len(typed))
		for key, nested := range typed {
			cloned[key] = cloneInputValue(nested)
		}
		return cloned
	case []any:
		cloned := make([]any, len(typed))
		for index, nested := range typed {
			cloned[index] = cloneInputValue(nested)
		}
		return cloned
	case map[string]string:
		cloned := make(map[string]string, len(typed))
		for key, nested := range typed {
			cloned[key] = nested
		}
		return cloned
	case []string:
		return append([]string(nil), typed...)
	default:
		return value
	}
}
