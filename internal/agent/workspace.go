package agent

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ──────────────────────────────────────────────
// SharedKnowledgeBase — 三层共享知识库
// ──────────────────────────────────────────────

// SharedKnowledgeBase is the central knowledge repository for a discussion.
// Three-layer structure:
//
//	Layer 1 (TaskContext)   — immutable, loaded once at discussion start
//	Layer 2 (Artifacts)     — cumulative structured outputs from agents
//	Layer 3 (DomainRules)   — pre-loaded domain knowledge, filtered by agent role
//
// DeepSeek prefix cache optimisation: Layer 1 + Layer 3 are rendered first in
// every agent's system prompt and remain byte-stable for the entire discussion,
// maximising cache-hit rate (~90% cost reduction on the shared prefix).
type SharedKnowledgeBase struct {
	ID           string                   `json:"id"`
	DiscussionID string                   `json:"discussion_id"`
	CreatedAt    time.Time                `json:"created_at"`
	TaskContext  TaskContext              `json:"task_context"`
	Artifacts    map[string]Artifact      `json:"artifacts"`
	domainRules  map[string][]DomainRule  // not serialised — loaded from config files
}

// NewSharedKnowledgeBase creates an empty KB for the given discussion.
func NewSharedKnowledgeBase(discussionID string) *SharedKnowledgeBase {
	return &SharedKnowledgeBase{
		ID:           uuid.New().String(),
		DiscussionID: discussionID,
		CreatedAt:    time.Now().UTC(),
		Artifacts:    map[string]Artifact{},
		domainRules:  map[string][]DomainRule{},
	}
}

// ── Layer 1: TaskContext ──────────────────────

// TaskContext holds the immutable discussion context loaded once at start.
// It is byte-stable for the entire discussion — never mutate it after load.
type TaskContext struct {
	Title       string            `json:"title"`
	Background  string            `json:"background"`
	Scope       []string          `json:"scope,omitempty"`
	Constraints []string          `json:"constraints,omitempty"`
	Diff        string            `json:"diff,omitempty"`
	Files       map[string]string `json:"files,omitempty"`   // path → content
	Tree        string            `json:"tree,omitempty"`    // project directory tree
	Configs     map[string]string `json:"configs,omitempty"` // key config files
}

// LoadTaskContext sets Layer 1. Call once, never mutate afterwards.
func (kb *SharedKnowledgeBase) LoadTaskContext(tc TaskContext) {
	kb.TaskContext = tc
}

// RenderTaskContext serialises Layer 1 into a cache-stable string for system prompt injection.
// Must produce byte-identical output for the same TaskContext across all agents.
func (kb *SharedKnowledgeBase) RenderTaskContext() string {
	if kb == nil {
		return ""
	}
	tc := kb.TaskContext
	var sb strings.Builder
	if tc.Title == "" && tc.Background == "" && tc.Diff == "" && len(tc.Files) == 0 {
		return ""
	}

	sb.WriteString("\n=== 共享任务上下文 (TaskContext) ===\n")
	if tc.Title != "" {
		sb.WriteString("【任务】")
		sb.WriteString(tc.Title)
		sb.WriteByte('\n')
	}
	if tc.Background != "" {
		sb.WriteString("【背景】")
		sb.WriteString(tc.Background)
		sb.WriteByte('\n')
	}
	if len(tc.Scope) > 0 {
		sb.WriteString("【范围】\n")
		for _, s := range tc.Scope {
			sb.WriteString("  - ")
			sb.WriteString(s)
			sb.WriteByte('\n')
		}
	}
	if len(tc.Constraints) > 0 {
		sb.WriteString("【约束】\n")
		for _, c := range tc.Constraints {
			sb.WriteString("  - ")
			sb.WriteString(c)
			sb.WriteByte('\n')
		}
	}
	if tc.Tree != "" {
		sb.WriteString("【项目结构】\n")
		sb.WriteString(tc.Tree)
		sb.WriteByte('\n')
	}
	if tc.Diff != "" {
		sb.WriteString("【代码变更 (diff)】\n")
		sb.WriteString(tc.Diff)
		sb.WriteByte('\n')
	}
	if len(tc.Files) > 0 {
		sb.WriteString("【相关文件】\n")
		for path, content := range tc.Files {
			fmt.Fprintf(&sb, "--- %s ---\n%s\n", path, content)
		}
	}
	if len(tc.Configs) > 0 {
		sb.WriteString("【关键配置】\n")
		for name, content := range tc.Configs {
			fmt.Fprintf(&sb, "--- %s ---\n%s\n", name, content)
		}
	}
	return sb.String()
}

// ── Layer 2: Artifacts ────────────────────────

// Artifact is a structured output produced by an agent and stored in Layer 2.
// Downstream agents consume artifacts by referencing their Schema field.
type Artifact struct {
	ID         string          `json:"id"`
	AgentID    string          `json:"agent_id"`
	AgentName  string          `json:"agent_name"`
	Schema     string          `json:"schema"`
	Content    json.RawMessage `json:"content"`
	Status     string          `json:"status"` // "completed" | "skipped" | "partial"
	Error      string          `json:"error,omitempty"`
	ProducedAt int64           `json:"produced_at"`
	ConsumedBy []string        `json:"consumed_by,omitempty"`
}

// AddArtifact stores an agent's output in Layer 2.
func (kb *SharedKnowledgeBase) AddArtifact(artifact Artifact) {
	if kb == nil {
		return
	}
	artifact.ProducedAt = time.Now().Unix()
	kb.Artifacts[artifact.ID] = artifact
}

// GetArtifactsByAgent returns all artifacts produced by a given agent.
func (kb *SharedKnowledgeBase) GetArtifactsByAgent(agentID string) []Artifact {
	if kb == nil {
		return nil
	}
	var out []Artifact
	for _, a := range kb.Artifacts {
		if a.AgentID == agentID {
			out = append(out, a)
		}
	}
	return out
}

// RenderExistingArtifacts serialises Layer 2 for system prompt injection.
// Only renders completed artifacts so agents don't see in-progress work.
func (kb *SharedKnowledgeBase) RenderExistingArtifacts() string {
	if kb == nil || len(kb.Artifacts) == 0 {
		return ""
	}
	var sb strings.Builder
	rendered := false
	for _, a := range kb.Artifacts {
		if a.Status != "completed" {
			continue
		}
		if !rendered {
			sb.WriteString("\n=== 已有的分析产出 (Artifacts) ===\n")
			rendered = true
		}
		fmt.Fprintf(&sb, "\n【%s】（由 %s 产出）\n", a.Schema, a.AgentName)
		sb.Write(a.Content)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// ── Layer 3: DomainRules ──────────────────────

// DomainRule is a knowledge rule that agents can apply during analysis.
type DomainRule struct {
	ID          string `json:"id" yaml:"id"`
	Category    string `json:"category" yaml:"category"`
	Severity    string `json:"severity" yaml:"severity"`
	Pattern     string `json:"pattern" yaml:"pattern"`
	Description string `json:"description" yaml:"description"`
	Fix         string `json:"fix" yaml:"fix"`
}

// LoadDomainRules loads rules for a category into Layer 3.
func (kb *SharedKnowledgeBase) LoadDomainRules(category string, rules []DomainRule) {
	if kb == nil {
		return
	}
	kb.domainRules[category] = rules
}

// DomainRulesForAgent returns Layer 3 rules filtered by agent capabilities.
// An agent sees rules whose category matches one of its capabilities,
// plus rules in the "general" category which are visible to everyone.
func (kb *SharedKnowledgeBase) DomainRulesForAgent(agent SystemAgent) []DomainRule {
	if kb == nil || len(kb.domainRules) == 0 {
		return nil
	}
	relevant := map[string]bool{"general": true}
	for _, cap := range agent.Capabilities {
		relevant[cap] = true
	}
	var rules []DomainRule
	for category, categoryRules := range kb.domainRules {
		if relevant[category] {
			rules = append(rules, categoryRules...)
		}
	}
	return rules
}

// RenderDomainRules serialises Layer 3 rules filtered for the given agent.
func (kb *SharedKnowledgeBase) RenderDomainRules(agent SystemAgent) string {
	if kb == nil {
		return ""
	}
	rules := kb.DomainRulesForAgent(agent)
	if len(rules) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\n=== 领域知识规则 (DomainRules) ===\n")
	for _, r := range rules {
		sb.WriteString("---\n")
		fmt.Fprintf(&sb, "规则 [%s] (%s/%s)\n", r.ID, r.Category, r.Severity)
		sb.WriteString("描述: ")
		sb.WriteString(r.Description)
		sb.WriteByte('\n')
		if r.Pattern != "" {
			sb.WriteString("模式: ")
			sb.WriteString(r.Pattern)
			sb.WriteByte('\n')
		}
		if r.Fix != "" {
			sb.WriteString("修复: ")
			sb.WriteString(r.Fix)
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// ── Composite renderers ───────────────────────

// RenderSharedPrefix renders Layer 1 + Layer 3 for the agent.
// This is the cache-stable prefix prepended to every agent call.
// Deploy it before the agent-specific role prompt to maximise DeepSeek prefix cache hits.
func (kb *SharedKnowledgeBase) RenderSharedPrefix(agent SystemAgent) string {
	if kb == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(kb.RenderTaskContext())
	sb.WriteString(kb.RenderExistingArtifacts())
	sb.WriteString(kb.RenderDomainRules(agent))
	return sb.String()
}
