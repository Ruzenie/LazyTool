package agent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ──────────────────────────────────────────────
// Persistence — KB 序列化/反序列化
// ──────────────────────────────────────────────

// Save serialises the KB to a JSON file. Only Layer 1 (TaskContext) and
// Layer 2 (Artifacts) are persisted. Layer 3 (DomainRules) is reloaded
// from config/defaults on each session and is not serialised.
func (kb *SharedKnowledgeBase) Save(path string) error {
	if kb == nil {
		return fmt.Errorf("cannot save nil KB")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(kb, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadSharedKnowledgeBase deserialises a KB from a JSON file.
// Layer 3 (DomainRules) must be reloaded separately via LoadDefaultDomainRules
// or LoadDomainRulesFromDir after loading.
func LoadSharedKnowledgeBase(path string) (*SharedKnowledgeBase, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var kb SharedKnowledgeBase
	if err := json.Unmarshal(data, &kb); err != nil {
		return nil, err
	}
	if kb.Artifacts == nil {
		kb.Artifacts = map[string]Artifact{}
	}
	kb.domainRules = map[string][]DomainRule{}
	return &kb, nil
}

// KBFile returns the canonical file path for a KB given a data directory
// and discussion ID. This is the recommended path convention for persistence.
func KBFile(dataDir, discussionID string) string {
	return filepath.Join(dataDir, "kb", discussionID+".json")
}
