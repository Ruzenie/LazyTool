package agentcatalog

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ruzenie/lazy-tool/internal/agent"
)

type Item struct {
	ID               string   `json:"id"`
	Source           string   `json:"source"`
	Editable         bool     `json:"editable"`
	Enabled          bool     `json:"enabled"`
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	Role             string   `json:"role"`
	Capabilities     []string `json:"capabilities"`
	DefaultProvider  string   `json:"default_provider,omitempty"`
	DefaultModel     string   `json:"default_model,omitempty"`
	SystemPrompt     string   `json:"system_prompt"`
	StyleRules       []string `json:"style_rules"`
	OutputContract   string   `json:"output_contract"`
	AvailableIn      []string `json:"available_in"`
	AvatarSymbol     string   `json:"avatar_symbol,omitempty"`
	AvatarAccent     string   `json:"avatar_accent,omitempty"`
	AvatarBackground string   `json:"avatar_background,omitempty"`
	AvatarImage      string   `json:"avatar_image,omitempty"`
}

type CustomAgentRequest struct {
	Name             string   `json:"name"`
	Category         string   `json:"category"`
	Role             string   `json:"role"`
	Capabilities     []string `json:"capabilities"`
	DefaultProvider  string   `json:"default_provider"`
	DefaultModel     string   `json:"default_model"`
	SystemPrompt     string   `json:"system_prompt"`
	StyleRules       []string `json:"style_rules"`
	OutputContract   string   `json:"output_contract"`
	AvailableIn      []string `json:"available_in"`
	AvatarSymbol     string   `json:"avatar_symbol"`
	AvatarAccent     string   `json:"avatar_accent"`
	AvatarBackground string   `json:"avatar_background"`
	AvatarImage      string   `json:"avatar_image"`
}

type customRecord struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Category         string    `json:"category"`
	Role             string    `json:"role"`
	Capabilities     []string  `json:"capabilities"`
	DefaultProvider  string    `json:"default_provider,omitempty"`
	DefaultModel     string    `json:"default_model,omitempty"`
	SystemPrompt     string    `json:"system_prompt"`
	StyleRules       []string  `json:"style_rules"`
	OutputContract   string    `json:"output_contract"`
	AvailableIn      []string  `json:"available_in"`
	AvatarSymbol     string    `json:"avatar_symbol,omitempty"`
	AvatarAccent     string    `json:"avatar_accent,omitempty"`
	AvatarBackground string    `json:"avatar_background,omitempty"`
	AvatarImage      string    `json:"avatar_image,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type preferences struct {
	Enabled map[string]bool `json:"enabled"`
}

type Store struct {
	mu         sync.Mutex
	customPath string
	prefsPath  string
	loaded     bool
	custom     []customRecord
	prefs      preferences
}

func NewStore(dir string) *Store {
	return &Store{
		customPath: filepath.Join(dir, "custom_agents.json"),
		prefsPath:  filepath.Join(dir, "agent_preferences.json"),
		prefs:      preferences{Enabled: map[string]bool{}},
	}
}

func (s *Store) List() ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	return s.listLocked(), nil
}

func (s *Store) Find(id string) (Item, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Item{}, false, err
	}
	for _, item := range s.listLocked() {
		if item.ID == id {
			return item, true, nil
		}
	}
	return Item{}, false, nil
}

func (s *Store) SetEnabled(id string, enabled bool) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Item{}, err
	}
	if !s.existsLocked(id) {
		return Item{}, fmt.Errorf("agent not found: %s", id)
	}
	if s.prefs.Enabled == nil {
		s.prefs.Enabled = map[string]bool{}
	}
	s.prefs.Enabled[id] = enabled
	if err := s.savePrefsLocked(); err != nil {
		return Item{}, err
	}
	for _, item := range s.listLocked() {
		if item.ID == id {
			return item, nil
		}
	}
	return Item{}, fmt.Errorf("agent not found: %s", id)
}

func (s *Store) CreateCustom(req CustomAgentRequest) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Item{}, err
	}
	record, err := customRecordFromRequest("custom_"+randomID(), req, time.Now().UTC())
	if err != nil {
		return Item{}, err
	}
	for s.existsLocked(record.ID) {
		record.ID = "custom_" + randomID()
	}
	s.custom = append(s.custom, record)
	if s.prefs.Enabled == nil {
		s.prefs.Enabled = map[string]bool{}
	}
	s.prefs.Enabled[record.ID] = true
	if err := s.saveCustomLocked(); err != nil {
		return Item{}, err
	}
	if err := s.savePrefsLocked(); err != nil {
		return Item{}, err
	}
	return s.itemFromCustomLocked(record), nil
}

func (s *Store) UpdateCustom(id string, req CustomAgentRequest) (Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return Item{}, err
	}
	for index, existing := range s.custom {
		if existing.ID != id {
			continue
		}
		record, err := customRecordFromRequest(id, req, existing.CreatedAt)
		if err != nil {
			return Item{}, err
		}
		record.UpdatedAt = time.Now().UTC()
		s.custom[index] = record
		if err := s.saveCustomLocked(); err != nil {
			return Item{}, err
		}
		return s.itemFromCustomLocked(record), nil
	}
	if _, ok := agent.FindSystemAgent(id); ok {
		return Item{}, fmt.Errorf("system agent is read-only: %s", id)
	}
	return Item{}, fmt.Errorf("custom agent not found: %s", id)
}

func (s *Store) DeleteCustom(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	for index, existing := range s.custom {
		if existing.ID != id {
			continue
		}
		s.custom = append(s.custom[:index], s.custom[index+1:]...)
		delete(s.prefs.Enabled, id)
		if err := s.saveCustomLocked(); err != nil {
			return err
		}
		return s.savePrefsLocked()
	}
	if _, ok := agent.FindSystemAgent(id); ok {
		return fmt.Errorf("system agent is read-only: %s", id)
	}
	return fmt.Errorf("custom agent not found: %s", id)
}

func (s *Store) loadLocked() error {
	if s.loaded {
		return nil
	}
	s.loaded = true
	if data, err := os.ReadFile(s.customPath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &s.custom); err != nil {
			s.custom = nil
		}
	}
	if data, err := os.ReadFile(s.prefsPath); err == nil && len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &s.prefs); err != nil {
			s.prefs = preferences{}
		}
	}
	if s.prefs.Enabled == nil {
		s.prefs.Enabled = map[string]bool{}
	}
	return nil
}

func (s *Store) listLocked() []Item {
	systemAgents := agent.SystemAgents()
	items := make([]Item, 0, len(systemAgents)+len(s.custom))
	for _, systemAgent := range systemAgents {
		items = append(items, s.itemFromSystemLocked(systemAgent))
	}
	custom := append([]customRecord(nil), s.custom...)
	sort.SliceStable(custom, func(i, j int) bool {
		if custom[i].Name != custom[j].Name {
			return custom[i].Name < custom[j].Name
		}
		return custom[i].ID < custom[j].ID
	})
	for _, record := range custom {
		items = append(items, s.itemFromCustomLocked(record))
	}
	return items
}

func (s *Store) existsLocked(id string) bool {
	if _, ok := agent.FindSystemAgent(id); ok {
		return true
	}
	for _, record := range s.custom {
		if record.ID == id {
			return true
		}
	}
	return false
}

func (s *Store) itemFromSystemLocked(systemAgent agent.SystemAgent) Item {
	return Item{
		ID:              systemAgent.ID,
		Source:          "system",
		Editable:        false,
		Enabled:         s.enabledLocked(systemAgent.ID),
		Name:            systemAgent.Name,
		Category:        systemAgent.Category,
		Role:            systemAgent.Role,
		Capabilities:    append([]string(nil), systemAgent.Capabilities...),
		DefaultProvider: systemAgent.DefaultProvider,
		DefaultModel:    systemAgent.DefaultModel,
		SystemPrompt:    systemAgent.SystemPrompt,
		StyleRules:      append([]string(nil), systemAgent.StyleRules...),
		OutputContract:  systemAgent.OutputContract,
		AvailableIn:     append([]string(nil), systemAgent.AvailableIn...),
	}
}

func (s *Store) itemFromCustomLocked(record customRecord) Item {
	return Item{
		ID:               record.ID,
		Source:           "custom",
		Editable:         true,
		Enabled:          s.enabledLocked(record.ID),
		Name:             record.Name,
		Category:         record.Category,
		Role:             record.Role,
		Capabilities:     append([]string(nil), record.Capabilities...),
		DefaultProvider:  record.DefaultProvider,
		DefaultModel:     record.DefaultModel,
		SystemPrompt:     record.SystemPrompt,
		StyleRules:       append([]string(nil), record.StyleRules...),
		OutputContract:   record.OutputContract,
		AvailableIn:      append([]string(nil), record.AvailableIn...),
		AvatarSymbol:     record.AvatarSymbol,
		AvatarAccent:     record.AvatarAccent,
		AvatarBackground: record.AvatarBackground,
		AvatarImage:      record.AvatarImage,
	}
}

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

func (s *Store) saveCustomLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.customPath), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.custom, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.customPath, data, 0o600)
}

func (s *Store) savePrefsLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.prefsPath), 0o755); err != nil {
		return err
	}
	if s.prefs.Enabled == nil {
		s.prefs.Enabled = map[string]bool{}
	}
	data, err := json.MarshalIndent(s.prefs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.prefsPath, data, 0o600)
}

func customRecordFromRequest(id string, req CustomAgentRequest, createdAt time.Time) (customRecord, error) {
	record := customRecord{
		ID:               id,
		Name:             strings.TrimSpace(req.Name),
		Category:         strings.TrimSpace(req.Category),
		Role:             strings.TrimSpace(req.Role),
		Capabilities:     cleanStringList(req.Capabilities),
		DefaultProvider:  strings.TrimSpace(req.DefaultProvider),
		DefaultModel:     strings.TrimSpace(req.DefaultModel),
		SystemPrompt:     strings.TrimSpace(req.SystemPrompt),
		StyleRules:       cleanStringList(req.StyleRules),
		OutputContract:   strings.TrimSpace(req.OutputContract),
		AvailableIn:      cleanStringList(req.AvailableIn),
		AvatarSymbol:     strings.TrimSpace(req.AvatarSymbol),
		AvatarAccent:     strings.TrimSpace(req.AvatarAccent),
		AvatarBackground: strings.TrimSpace(req.AvatarBackground),
		AvatarImage:      strings.TrimSpace(req.AvatarImage),
		CreatedAt:        createdAt,
		UpdatedAt:        time.Now().UTC(),
	}
	if record.Name == "" {
		return customRecord{}, fmt.Errorf("name is required")
	}
	if record.Role == "" {
		return customRecord{}, fmt.Errorf("role is required")
	}
	if record.SystemPrompt == "" {
		return customRecord{}, fmt.Errorf("system_prompt is required")
	}
	if record.OutputContract == "" {
		return customRecord{}, fmt.Errorf("output_contract is required")
	}
	if err := validateAvatarImage(record.AvatarImage); err != nil {
		return customRecord{}, err
	}
	if record.Category == "" {
		record.Category = "custom"
	}
	if len(record.AvailableIn) == 0 {
		record.AvailableIn = []string{"discussion"}
	}
	return record, nil
}

func validateAvatarImage(value string) error {
	if value == "" {
		return nil
	}
	if len(value) > 700_000 {
		return fmt.Errorf("avatar_image is too large")
	}
	if strings.HasPrefix(value, "data:image/png;base64,") ||
		strings.HasPrefix(value, "data:image/jpeg;base64,") ||
		strings.HasPrefix(value, "data:image/jpg;base64,") {
		return nil
	}
	return fmt.Errorf("avatar_image must be a png or jpeg data URL")
}

func ToSystemAgent(item Item) agent.SystemAgent {
	return agent.SystemAgent{
		ID:              item.ID,
		Name:            item.Name,
		Category:        item.Category,
		Role:            item.Role,
		Capabilities:    append([]string(nil), item.Capabilities...),
		DefaultProvider: item.DefaultProvider,
		DefaultModel:    item.DefaultModel,
		SystemPrompt:    item.SystemPrompt,
		StyleRules:      append([]string(nil), item.StyleRules...),
		OutputContract:  item.OutputContract,
		AvailableIn:     append([]string(nil), item.AvailableIn...),
	}
}

func randomID() string {
	var bytes [8]byte
	if _, err := rand.Read(bytes[:]); err == nil {
		return hex.EncodeToString(bytes[:])
	}
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func cleanStringList(values []string) []string {
	seen := map[string]bool{}
	cleaned := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		cleaned = append(cleaned, value)
	}
	return cleaned
}
