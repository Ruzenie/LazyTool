package discussion

import "sort"

// registeredPreset wraps a DiscussionPreset with a display order.
type registeredPreset struct {
	order  int
	preset DiscussionPreset
}

// presetRegistry is populated by each preset file's init() via registerPreset.
// Adding a preset means adding a new preset_<id>.go file — no existing file changes.
var presetRegistry []registeredPreset

// registerPreset adds a preset to the catalog. order controls display position;
// ties break by ID so DiscussionPresets() output is fully deterministic.
func registerPreset(order int, preset DiscussionPreset) {
	presetRegistry = append(presetRegistry, registeredPreset{order: order, preset: preset})
}

func sortedRegisteredPresets() []DiscussionPreset {
	sorted := make([]registeredPreset, len(presetRegistry))
	copy(sorted, presetRegistry)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].order != sorted[j].order {
			return sorted[i].order < sorted[j].order
		}
		return sorted[i].preset.ID < sorted[j].preset.ID
	})
	out := make([]DiscussionPreset, len(sorted))
	for i, entry := range sorted {
		out[i] = entry.preset
	}
	return out
}

// DiscussionPresets returns all registered presets in deterministic display
// order, each a deep copy so callers cannot mutate the catalog.
func DiscussionPresets() []DiscussionPreset {
	presets := sortedRegisteredPresets()
	for i := range presets {
		presets[i] = cloneDiscussionPreset(presets[i])
	}
	return presets
}

// FindDiscussionPreset looks up a registered preset by ID.
func FindDiscussionPreset(id string) (DiscussionPreset, bool) {
	for _, entry := range presetRegistry {
		if entry.preset.ID == id {
			return entry.preset, true
		}
	}
	return DiscussionPreset{}, false
}
