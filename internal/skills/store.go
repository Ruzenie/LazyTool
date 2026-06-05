package skills

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed builtin/*.md
var builtinFS embed.FS

const (
	userSkillExt    = ".md"
	prefsFileName   = "skill_preferences.json"
	builtinSkillDir = "builtin"
)

// preferences is the enable/disable overlay. Absent means enabled, so a skill
// id only appears here once the user has explicitly toggled it.
type preferences struct {
	Enabled map[string]bool `json:"enabled"`
}

// Store is the layered skill registry: embedded built-in skills, user skills
// loaded from a directory (a user file shadows a built-in with the same id),
// and an enable/disable overlay persisted next to the user skills.
//
// Unlike agentcatalog, the Store re-scans on every read so that dropping or
// editing a skill file takes effect without a restart. Only the overlay is
// cached in memory and persisted.
type Store struct {
	mu       sync.Mutex
	userDir  string
	prefsDir string
	prefs    preferences
	loaded   bool
}

// NewStore creates a registry whose user skills live in userDir. The overlay
// file is stored in the same directory. userDir may be empty (built-in only).
func NewStore(userDir string) *Store {
	return &Store{
		userDir:  userDir,
		prefsDir: userDir,
		prefs:    preferences{Enabled: map[string]bool{}},
	}
}

// List returns all skills merged across layers, deterministically ordered. User
// skills shadow built-ins of the same id. Each skill's Enabled reflects the
// overlay.
func (s *Store) List() ([]Skill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadPrefsLocked(); err != nil {
		return nil, err
	}
	merged, err := s.mergedLocked()
	if err != nil {
		return nil, err
	}
	out := make([]Skill, 0, len(merged))
	for _, sk := range merged {
		out = append(out, sk)
	}
	sortSkills(out)
	return out, nil
}

// ListEnabled returns only the skills currently enabled by the overlay.
func (s *Store) ListEnabled() ([]Skill, error) {
	all, err := s.List()
	if err != nil {
		return nil, err
	}
	out := make([]Skill, 0, len(all))
	for _, sk := range all {
		if sk.Enabled {
			out = append(out, sk)
		}
	}
	return out, nil
}

// Find returns a single skill by id (post-merge), reporting whether it exists.
func (s *Store) Find(id string) (Skill, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Skill{}, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadPrefsLocked(); err != nil {
		return Skill{}, false, err
	}
	merged, err := s.mergedLocked()
	if err != nil {
		return Skill{}, false, err
	}
	sk, ok := merged[id]
	return sk, ok, nil
}

// SetEnabled toggles a skill in the overlay. It refuses unknown ids.
func (s *Store) SetEnabled(id string, enabled bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("skill: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadPrefsLocked(); err != nil {
		return err
	}
	merged, err := s.mergedLocked()
	if err != nil {
		return err
	}
	if _, ok := merged[id]; !ok {
		return fmt.Errorf("skill %q not found", id)
	}
	if s.prefs.Enabled == nil {
		s.prefs.Enabled = map[string]bool{}
	}
	s.prefs.Enabled[id] = enabled
	return s.savePrefsLocked()
}

// mergedLocked builds the id→Skill map across built-in and user layers, applying
// shadowing (user wins) and the enable/disable overlay.
func (s *Store) mergedLocked() (map[string]Skill, error) {
	merged := map[string]Skill{}

	builtins, err := loadBuiltinSkills()
	if err != nil {
		return nil, err
	}
	for _, sk := range builtins {
		sk.Source = SourceBuiltin
		sk.Editable = false
		sk.Enabled = s.enabledLocked(sk.ID)
		merged[sk.ID] = sk
	}

	userSkills, err := s.loadUserSkillsLocked()
	if err != nil {
		return nil, err
	}
	for _, sk := range userSkills {
		sk.Source = SourceUser
		sk.Editable = true
		sk.Enabled = s.enabledLocked(sk.ID)
		merged[sk.ID] = sk // user shadows built-in of same id
	}
	return merged, nil
}

// enabledLocked reports the overlay state; absent means enabled.
func (s *Store) enabledLocked(id string) bool {
	if s.prefs.Enabled == nil {
		return true
	}
	enabled, ok := s.prefs.Enabled[id]
	if !ok {
		return true
	}
	return enabled
}

// loadBuiltinSkills parses every embedded built-in skill file.
func loadBuiltinSkills() ([]Skill, error) {
	entries, err := builtinFS.ReadDir(builtinSkillDir)
	if err != nil {
		return nil, fmt.Errorf("skills: read builtin dir: %w", err)
	}
	skills := make([]Skill, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), userSkillExt) {
			continue
		}
		data, err := fs.ReadFile(builtinFS, filepath.ToSlash(filepath.Join(builtinSkillDir, e.Name())))
		if err != nil {
			return nil, fmt.Errorf("skills: read builtin %s: %w", e.Name(), err)
		}
		sk, err := ParseSkill(string(data))
		if err != nil {
			return nil, fmt.Errorf("skills: parse builtin %s: %w", e.Name(), err)
		}
		if err := sk.Validate(); err != nil {
			return nil, fmt.Errorf("skills: invalid builtin %s: %w", e.Name(), err)
		}
		skills = append(skills, sk)
	}
	sortSkills(skills)
	return skills, nil
}

// loadUserSkillsLocked scans the user directory for *.md skill files. Files that
// fail to parse/validate are skipped (best-effort) so one broken file does not
// take down the whole registry. Missing directory yields no user skills.
func (s *Store) loadUserSkillsLocked() ([]Skill, error) {
	if strings.TrimSpace(s.userDir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(s.userDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("skills: read user dir: %w", err)
	}
	var skills []Skill
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), userSkillExt) {
			continue
		}
		path := filepath.Join(s.userDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		sk, err := ParseSkill(string(data))
		if err != nil {
			continue
		}
		if err := sk.Validate(); err != nil {
			continue
		}
		sk.Path = path
		skills = append(skills, sk)
	}
	sortSkills(skills)
	return skills, nil
}

func (s *Store) loadPrefsLocked() error {
	if s.loaded {
		return nil
	}
	s.loaded = true
	if s.prefs.Enabled == nil {
		s.prefs.Enabled = map[string]bool{}
	}
	if strings.TrimSpace(s.prefsDir) == "" {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(s.prefsDir, prefsFileName))
	if err != nil {
		return nil // missing overlay is fine
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil
	}
	var p preferences
	if err := json.Unmarshal(data, &p); err != nil {
		return nil // tolerate corrupt overlay: treat as empty
	}
	if p.Enabled == nil {
		p.Enabled = map[string]bool{}
	}
	s.prefs = p
	return nil
}

// savePrefsLocked persists the overlay atomically (temp file + rename).
func (s *Store) savePrefsLocked() error {
	if strings.TrimSpace(s.prefsDir) == "" {
		return fmt.Errorf("skills: no directory configured for preferences")
	}
	if err := os.MkdirAll(s.prefsDir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.prefs, "", "  ")
	if err != nil {
		return err
	}
	finalPath := filepath.Join(s.prefsDir, prefsFileName)
	tmp, err := os.CreateTemp(s.prefsDir, prefsFileName+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return os.Rename(tmpPath, finalPath)
}

// SaveUserSkill writes a user skill file (create or overwrite) and returns the
// parsed skill. The file name is derived from the id.
func (s *Store) SaveUserSkill(content string) (Skill, error) {
	sk, err := ParseSkill(content)
	if err != nil {
		return Skill{}, err
	}
	if err := sk.Validate(); err != nil {
		return Skill{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(s.userDir) == "" {
		return Skill{}, fmt.Errorf("skills: no user directory configured")
	}
	if err := os.MkdirAll(s.userDir, 0o755); err != nil {
		return Skill{}, err
	}
	path := filepath.Join(s.userDir, sanitizeFileName(sk.ID)+userSkillExt)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return Skill{}, err
	}
	sk.Source = SourceUser
	sk.Editable = true
	sk.Path = path
	return sk, nil
}

// DeleteUserSkill removes a user skill file by id. It refuses to delete a
// built-in (there is no file to remove).
func (s *Store) DeleteUserSkill(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("skills: id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.TrimSpace(s.userDir) == "" {
		return fmt.Errorf("skills: no user directory configured")
	}
	userSkills, err := s.loadUserSkillsLocked()
	if err != nil {
		return err
	}
	var target string
	for _, sk := range userSkills {
		if sk.ID == id {
			target = sk.Path
			break
		}
	}
	if target == "" {
		return fmt.Errorf("user skill %q not found", id)
	}
	if err := os.Remove(target); err != nil {
		return err
	}
	if err := s.loadPrefsLocked(); err == nil && s.prefs.Enabled != nil {
		delete(s.prefs.Enabled, id)
		_ = s.savePrefsLocked()
	}
	return nil
}

func sanitizeFileName(id string) string {
	replacer := strings.NewReplacer("/", "_", "\\", "_", "..", "_", " ", "_")
	cleaned := replacer.Replace(strings.TrimSpace(id))
	cleaned = strings.Trim(cleaned, "._")
	if cleaned == "" {
		cleaned = "skill"
	}
	return cleaned
}
