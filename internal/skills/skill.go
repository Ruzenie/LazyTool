// Package skills implements LazyTool's built-in skill system: a unified,
// file-driven registry of reusable task recipes ("skills") that any agent or
// pipeline can invoke through the shared agent runtime.
//
// A skill is authored as a single Markdown file with a lightweight frontmatter
// header:
//
//	---
//	id: summarize_local_docs
//	name: 汇总本地文档
//	description: 在本机检索相关文档并汇总要点
//	kind: search
//	scope: local
//	allow_network: false
//	tools: search_local, open_path
//	tags: 文档, 汇总
//	---
//	先用 search_local 找到相关文件，再逐个阅读并汇总…（Markdown 正文即技能提示词/步骤）
//
// The registry layers three sources, mirroring internal/agentcatalog:
//   - built-in skills (shipped with the app, read-only),
//   - user skills (Markdown files the user drops into a directory; a user file
//     shadows a built-in skill with the same id),
//   - an enable/disable overlay (absent means enabled).
package skills

import (
	"bufio"
	"fmt"
	"sort"
	"strings"
)

// Source identifies which layer a skill came from.
type Source string

const (
	SourceBuiltin Source = "builtin"
	SourceUser    Source = "user"
)

// Skill is the parsed, in-memory representation of a single skill file. The
// Body is the Markdown content after the frontmatter — it serves as the
// skill's prompt / step description that the runtime feeds to the agent.
type Skill struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Kind         string   `json:"kind"`          // qa | search | research | action | discussion (routing hint)
	Scope        string   `json:"scope"`         // local | project | global (optional)
	AllowNetwork bool     `json:"allow_network"` // whether the skill may use network tools
	Tools        []string `json:"tools"`         // registry tool names this skill is allowed to call
	Tags         []string `json:"tags"`          // free-form labels for discovery
	Body         string   `json:"body"`          // Markdown body: the skill prompt / steps

	// Provenance, filled by the registry when merging layers.
	Source   Source `json:"source"`
	Editable bool   `json:"editable"`
	Enabled  bool   `json:"enabled"`
	Path     string `json:"path,omitempty"` // source file path (user skills only)
}

// Validate reports whether the skill carries the minimum required fields.
func (s Skill) Validate() error {
	if strings.TrimSpace(s.ID) == "" {
		return fmt.Errorf("skill: id is required")
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("skill %q: name is required", s.ID)
	}
	if strings.TrimSpace(s.Body) == "" {
		return fmt.Errorf("skill %q: body is required", s.ID)
	}
	return nil
}

// ParseSkill parses a single skill file's contents (frontmatter + Markdown
// body). The frontmatter is delimited by a leading "---" line and a closing
// "---" line; keys are case-insensitive "key: value" pairs. List-valued keys
// (tools, tags) are comma-separated. A file without frontmatter is treated as a
// pure body with no metadata (and will fail Validate for missing id/name).
func ParseSkill(content string) (Skill, error) {
	var skill Skill
	front, body, err := splitFrontmatter(content)
	if err != nil {
		return Skill{}, err
	}
	skill.Body = strings.TrimSpace(body)

	for _, line := range front {
		key, value, ok := splitKeyValue(line)
		if !ok {
			continue
		}
		switch strings.ToLower(key) {
		case "id":
			skill.ID = value
		case "name":
			skill.Name = value
		case "description", "desc":
			skill.Description = value
		case "kind", "intent":
			skill.Kind = strings.ToLower(value)
		case "scope":
			skill.Scope = strings.ToLower(value)
		case "allow_network", "network":
			skill.AllowNetwork = parseBool(value)
		case "tools":
			skill.Tools = splitList(value)
		case "tags":
			skill.Tags = splitList(value)
		}
	}
	return skill, nil
}

// splitFrontmatter separates the optional leading "---"…"---" frontmatter block
// from the Markdown body. When no frontmatter is present, all content is body.
func splitFrontmatter(content string) (front []string, body string, err error) {
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	lines := make([]string, 0, 64)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, "", err
	}

	// Find the first non-empty line; frontmatter must start at the top.
	start := 0
	for start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		start++
	}
	if start >= len(lines) || strings.TrimSpace(lines[start]) != "---" {
		return nil, content, nil // no frontmatter
	}

	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			body = strings.Join(lines[i+1:], "\n")
			return lines[start+1 : i], body, nil
		}
	}
	return nil, "", fmt.Errorf("skill: unterminated frontmatter block")
}

func splitKeyValue(line string) (key, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false
	}
	idx := strings.Index(trimmed, ":")
	if idx < 0 {
		return "", "", false
	}
	key = strings.TrimSpace(trimmed[:idx])
	value = strings.TrimSpace(trimmed[idx+1:])
	value = strings.Trim(value, `"'`)
	return key, value, key != ""
}

func splitList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		item := strings.TrimSpace(p)
		if item == "" {
			continue
		}
		if _, dup := seen[item]; dup {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	return out
}

func parseBool(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "y", "on":
		return true
	default:
		return false
	}
}

// sortSkills orders skills deterministically by Name then ID.
func sortSkills(items []Skill) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return items[i].ID < items[j].ID
	})
}
