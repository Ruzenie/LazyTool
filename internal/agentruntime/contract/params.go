package contract

import "fmt"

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

type DiscussionParams struct {
	Topic     string   `json:"topic,omitempty"`
	PresetID  string   `json:"preset_id,omitempty"`
	AgentIDs  []string `json:"agent_ids,omitempty"`
	MaxRounds int      `json:"max_rounds,omitempty"`
}

type ResearchParams struct {
	SourceHint    string         `json:"source_hint,omitempty"`
	FreshnessHint string         `json:"freshness_hint,omitempty"`
	BudgetHint    map[string]any `json:"budget_hint,omitempty"`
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
