package contract

import (
	"fmt"
	"net/url"
	"path"
	"reflect"
	"regexp"
	"strings"
	"unicode"
)

type SearchParams struct {
	SourceID   string `json:"source_id,omitempty"`
	PathPrefix string `json:"path_prefix,omitempty"`
	DocumentID string `json:"document_id,omitempty"`
}

type ActionParams struct {
	Capability string `json:"capability,omitempty"`
	Target     string `json:"target,omitempty"`
	URL        string `json:"url,omitempty"`
	PID        string `json:"pid,omitempty"`
	Shortcut   string `json:"shortcut,omitempty"`
	DeviceID   string `json:"device_id,omitempty"`
}

type ActionPreviewParams struct {
	PreviewID            string `json:"preview_id,omitempty"`
	Capability           string `json:"capability,omitempty"`
	Target               string `json:"target,omitempty"`
	Risk                 string `json:"risk,omitempty"`
	RequiresConfirmation bool   `json:"requires_confirmation"`
}

type ActionExecuteParams struct {
	PreviewID string `json:"preview_id,omitempty"`
	Confirmed bool   `json:"confirmed"`
}

type ActionRiskParams struct {
	Risk                 string `json:"risk,omitempty"`
	Reason               string `json:"reason,omitempty"`
	RequiresConfirmation bool   `json:"requires_confirmation"`
}

type DiscussionParams struct {
	Topic     string   `json:"topic,omitempty"`
	PresetID  string   `json:"preset_id,omitempty"`
	AgentIDs  []string `json:"agent_ids,omitempty"`
	MaxRounds int      `json:"max_rounds,omitempty"`
}

type DiscussionProposalStatus string

const (
	DiscussionProposalCreated DiscussionProposalStatus = "proposal_created"
	DiscussionUserConfirmed   DiscussionProposalStatus = "user_confirmed"
	DiscussionSessionCreated  DiscussionProposalStatus = "session_created"
	DiscussionRunning         DiscussionProposalStatus = "running"
	DiscussionCompleted       DiscussionProposalStatus = "completed"
)

type DiscussionProposalParams struct {
	ProposalID string                   `json:"proposal_id,omitempty"`
	Topic      string                   `json:"topic,omitempty"`
	Status     DiscussionProposalStatus `json:"status,omitempty"`
}

type DiscussionStartParams struct {
	ProposalID string   `json:"proposal_id,omitempty"`
	Topic      string   `json:"topic,omitempty"`
	PresetID   string   `json:"preset_id,omitempty"`
	AgentIDs   []string `json:"agent_ids,omitempty"`
	MaxRounds  int      `json:"max_rounds,omitempty"`
}

type ResearchParams struct {
	SourceHint    string         `json:"source_hint,omitempty"`
	FreshnessHint string         `json:"freshness_hint,omitempty"`
	BudgetHint    map[string]any `json:"budget_hint,omitempty"`
}

type ResearchRunParams struct {
	ResearchRunID string `json:"research_run_id,omitempty"`
	StreamURL     string `json:"stream_url,omitempty"`
	Status        string `json:"status,omitempty"`
}

type ResearchEscalationMode string

const (
	ResearchEscalationUserOverride ResearchEscalationMode = "user_override"
	ResearchEscalationSmart        ResearchEscalationMode = "smart"
)

type ResearchEscalationReason struct {
	Reason       string                 `json:"reason,omitempty"`
	Mode         ResearchEscalationMode `json:"mode,omitempty"`
	AllowNetwork bool                   `json:"allow_network"`
}

type ResearchSourceHint string

const (
	ResearchSourceHintGeneral ResearchSourceHint = "general"
	ResearchSourceHintPaper   ResearchSourceHint = "paper"
	ResearchSourceHintGitHub  ResearchSourceHint = "github"
	ResearchSourceHintDocs    ResearchSourceHint = "docs"
)

type ResearchSourceHints struct {
	SourceHint    ResearchSourceHint `json:"source_hint,omitempty"`
	FreshnessHint string             `json:"freshness_hint,omitempty"`
	SourceTitle   string             `json:"source_title,omitempty"`
	SourceURI     string             `json:"source_uri,omitempty"`
	Domains       []string           `json:"domains,omitempty"`
	Tags          []string           `json:"tags,omitempty"`
}

var (
	embeddedUnixAbsolutePathPattern    = regexp.MustCompile(`(^|[\s"'(\[{=,;])/[^\s"']+`)
	embeddedWindowsAbsolutePathPattern = regexp.MustCompile(`(?i)(^|[\s"'(\[{=,;])[a-z]:[\\/][^\s"']+`)
)

func (p ResearchRunParams) ToMap() map[string]any {
	out := map[string]any{}
	if value := strings.TrimSpace(p.ResearchRunID); value != "" {
		out["research_run_id"] = value
	}
	if value := strings.TrimSpace(p.StreamURL); value != "" {
		out["stream_url"] = value
	}
	if value := strings.TrimSpace(p.Status); value != "" {
		out["status"] = value
	}
	return out
}

func UserResearchEscalation(reason string, allowNetwork bool) ResearchEscalationReason {
	return ResearchEscalationReason{
		Reason:       strings.TrimSpace(reason),
		Mode:         ResearchEscalationUserOverride,
		AllowNetwork: allowNetwork,
	}
}

func SmartResearchEscalation(reason string, allowNetwork bool) ResearchEscalationReason {
	return ResearchEscalationReason{
		Reason:       strings.TrimSpace(reason),
		Mode:         ResearchEscalationSmart,
		AllowNetwork: allowNetwork,
	}
}

func (r ResearchEscalationReason) ToMap() map[string]any {
	out := map[string]any{"allow_network": r.AllowNetwork}
	if value := strings.TrimSpace(r.Reason); value != "" {
		out["reason"] = value
	}
	if r.Mode != "" {
		out["mode"] = string(r.Mode)
	}
	return out
}

func (r ResearchEscalationReason) ToTraceData() map[string]any {
	return r.ToMap()
}

func (h ResearchSourceHints) ToMap() map[string]any {
	out := map[string]any{}
	if value, ok := safeResearchString(string(h.SourceHint)); ok {
		out["source_hint"] = value
	}
	if value, ok := safeResearchString(h.FreshnessHint); ok {
		out["freshness_hint"] = value
	}
	if value, ok := safeResearchTitle(h.SourceTitle); ok {
		out["source_title"] = value
	}
	if value, ok := safeResearchString(h.SourceURI); ok {
		out["source_uri"] = value
	}
	if values := safeResearchStringSlice(h.Domains); len(values) > 0 {
		out["domains"] = values
	}
	if values := safeResearchStringSlice(h.Tags); len(values) > 0 {
		out["tags"] = values
	}
	return out
}

func (p ResearchParams) ToMap() map[string]any {
	out := ResearchSourceHints{
		SourceHint:    ResearchSourceHint(p.SourceHint),
		FreshnessHint: p.FreshnessHint,
	}.ToMap()
	if value, ok := sanitizeResearchValue(p.BudgetHint); ok {
		out["budget_hint"] = value
	}
	return out
}

func (p ActionParams) ToMap() map[string]any {
	out := map[string]any{}
	if p.Capability != "" {
		out["capability"] = p.Capability
	}
	if p.Target != "" {
		out["target"] = p.Target
	}
	if p.URL != "" {
		out["url"] = p.URL
	}
	if p.PID != "" {
		out["pid"] = p.PID
	}
	if p.Shortcut != "" {
		out["shortcut"] = p.Shortcut
	}
	if p.DeviceID != "" {
		out["device_id"] = p.DeviceID
	}
	return out
}

func (p ActionPreviewParams) ToMap() map[string]any {
	out := map[string]any{}
	if value := strings.TrimSpace(p.PreviewID); value != "" {
		out["preview_id"] = value
	}
	if value := strings.TrimSpace(p.Capability); value != "" {
		out["capability"] = value
	}
	if value := strings.TrimSpace(p.Target); value != "" {
		out["target"] = value
	}
	if value := strings.TrimSpace(p.Risk); value != "" {
		out["risk"] = value
	}
	out["requires_confirmation"] = p.RequiresConfirmation
	return out
}

func (p ActionPreviewParams) Validate() error {
	if strings.TrimSpace(p.PreviewID) == "" {
		return fmt.Errorf("preview_id is required")
	}
	return nil
}

func (p ActionExecuteParams) ToMap() map[string]any {
	out := map[string]any{}
	if value := strings.TrimSpace(p.PreviewID); value != "" {
		out["preview_id"] = value
	}
	out["confirmed"] = p.Confirmed
	return out
}

func (p ActionExecuteParams) Validate() error {
	if strings.TrimSpace(p.PreviewID) == "" {
		return fmt.Errorf("preview_id is required")
	}
	if !p.Confirmed {
		return fmt.Errorf("confirmed must be true")
	}
	return nil
}

func (p ActionRiskParams) ToMap() map[string]any {
	out := map[string]any{}
	if value := strings.TrimSpace(p.Risk); value != "" {
		out["risk"] = value
	}
	if value := strings.TrimSpace(p.Reason); value != "" {
		out["reason"] = value
	}
	out["requires_confirmation"] = p.RequiresConfirmation
	return out
}

func (p DiscussionProposalParams) ToMap() map[string]any {
	out := map[string]any{}
	if value := strings.TrimSpace(p.ProposalID); value != "" {
		out["proposal_id"] = value
	}
	if value := strings.TrimSpace(p.Topic); value != "" {
		out["topic"] = value
	}
	status := p.Status
	if status == "" {
		status = DiscussionProposalCreated
	}
	out["status"] = string(status)
	return out
}

func (p DiscussionProposalParams) Validate() error {
	if strings.TrimSpace(p.ProposalID) == "" {
		return fmt.Errorf("proposal_id is required")
	}
	if strings.TrimSpace(p.Topic) == "" {
		return fmt.Errorf("topic is required")
	}
	return nil
}

func (p DiscussionStartParams) ToMap() map[string]any {
	out := map[string]any{}
	if value := strings.TrimSpace(p.ProposalID); value != "" {
		out["proposal_id"] = value
	}
	if value := strings.TrimSpace(p.Topic); value != "" {
		out["topic"] = value
	}
	if value := strings.TrimSpace(p.PresetID); value != "" {
		out["preset_id"] = value
	}
	if values := trimmedDiscussionStrings(p.AgentIDs); len(values) > 0 {
		out["agent_ids"] = values
	}
	if p.MaxRounds > 0 {
		out["max_rounds"] = p.MaxRounds
	}
	return out
}

func (p DiscussionStartParams) Validate() error {
	if strings.TrimSpace(p.ProposalID) == "" {
		return fmt.Errorf("proposal_id is required")
	}
	if strings.TrimSpace(p.Topic) == "" {
		return fmt.Errorf("topic is required")
	}
	return nil
}

func trimmedDiscussionStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func DecodeActionParams(raw map[string]any) (ActionParams, error) {
	if raw == nil {
		return ActionParams{}, nil
	}
	value := func(key string) (string, error) {
		if raw[key] == nil {
			return "", nil
		}
		text, ok := raw[key].(string)
		if !ok {
			return "", fmt.Errorf("param %s must be string", key)
		}
		return text, nil
	}
	capability, err := value("capability")
	if err != nil {
		return ActionParams{}, err
	}
	target, err := value("target")
	if err != nil {
		return ActionParams{}, err
	}
	urlValue, err := value("url")
	if err != nil {
		return ActionParams{}, err
	}
	pid, err := value("pid")
	if err != nil {
		return ActionParams{}, err
	}
	shortcut, err := value("shortcut")
	if err != nil {
		return ActionParams{}, err
	}
	deviceID, err := value("device_id")
	if err != nil {
		return ActionParams{}, err
	}
	return ActionParams{Capability: capability, Target: target, URL: urlValue, PID: pid, Shortcut: shortcut, DeviceID: deviceID}, nil
}

func safeResearchStringSlice(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if safe, ok := safeResearchString(value); ok {
			out = append(out, safe)
		}
	}
	return out
}

func safeResearchString(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || looksLikeLocalReference(value) {
		return "", false
	}
	return value, true
}

func safeResearchTitle(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	if !looksLikeLocalReference(value) {
		return value, true
	}
	if base := localReferenceBaseName(value); base != "" {
		return base, true
	}
	return "", false
}

func sanitizeResearchValue(value any) (any, bool) {
	switch typed := value.(type) {
	case nil:
		return nil, false
	case string:
		return safeResearchString(typed)
	case []string:
		values := safeResearchStringSlice(typed)
		if len(values) == 0 {
			return nil, false
		}
		return values, true
	case []any:
		values := make([]any, 0, len(typed))
		for _, item := range typed {
			if safe, ok := sanitizeResearchValue(item); ok {
				values = append(values, safe)
			}
		}
		if len(values) == 0 {
			return nil, false
		}
		return values, true
	case map[string]any:
		out := map[string]any{}
		for key, item := range typed {
			if _, ok := safeResearchString(key); !ok {
				continue
			}
			if safe, ok := sanitizeResearchValue(item); ok {
				out[key] = safe
			}
		}
		if len(out) == 0 {
			return nil, false
		}
		return out, true
	default:
		return sanitizeResearchReflectValue(reflect.ValueOf(value))
	}
}

func looksLikeLocalReference(value string) bool {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if embeddedUnixAbsolutePathPattern.MatchString(value) || embeddedWindowsAbsolutePathPattern.MatchString(value) {
		return true
	}
	if strings.Contains(lower, "file://") || strings.Contains(value, "~/") || strings.Contains(value, `~\`) {
		return true
	}
	if strings.Contains(value, "/Users/") || strings.Contains(value, "/private/") || strings.Contains(value, "/tmp/") || strings.Contains(value, "/var/") {
		return true
	}
	if strings.HasPrefix(value, "/") {
		return true
	}
	if len(value) >= 3 && unicode.IsLetter(rune(value[0])) && value[1] == ':' && (value[2] == '\\' || value[2] == '/') {
		return true
	}
	return strings.Contains(value, `:\`)
}

func sanitizeResearchReflectValue(value reflect.Value) (any, bool) {
	if !value.IsValid() {
		return nil, false
	}
	for value.Kind() == reflect.Pointer || value.Kind() == reflect.Interface {
		if value.IsNil() {
			return nil, false
		}
		value = value.Elem()
	}
	switch value.Kind() {
	case reflect.String:
		return safeResearchString(value.String())
	case reflect.Map:
		if value.Type().Key().Kind() != reflect.String {
			return nil, false
		}
		out := map[string]any{}
		iter := value.MapRange()
		for iter.Next() {
			key := iter.Key().String()
			if _, ok := safeResearchString(key); !ok {
				continue
			}
			if safe, ok := sanitizeResearchValue(iter.Value().Interface()); ok {
				out[key] = safe
			}
		}
		if len(out) == 0 {
			return nil, false
		}
		return out, true
	case reflect.Slice, reflect.Array:
		out := make([]any, 0, value.Len())
		for i := 0; i < value.Len(); i++ {
			if safe, ok := sanitizeResearchValue(value.Index(i).Interface()); ok {
				out = append(out, safe)
			}
		}
		if len(out) == 0 {
			return nil, false
		}
		return out, true
	default:
		return value.Interface(), true
	}
}

func localReferenceBaseName(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if parsed, err := url.Parse(value); err == nil && strings.EqualFold(parsed.Scheme, "file") {
		if unescaped, err := url.PathUnescape(parsed.Path); err == nil {
			value = unescaped
		} else {
			value = parsed.Path
		}
	}
	value = strings.TrimPrefix(value, "file://")
	value = strings.ReplaceAll(value, "\\", "/")
	value = strings.TrimRight(value, "/")
	base := path.Base(value)
	if base == "." || base == "/" {
		return ""
	}
	return base
}
