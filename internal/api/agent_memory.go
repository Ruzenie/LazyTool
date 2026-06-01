package api

import (
	"strings"
	"time"

	"github.com/ruzenie/lazy-tool/internal/search"
)

const (
	agentMemoryMaxTargets = 5
	agentMemoryMaxChoices = 10
	agentMemoryMaxQuery   = 240
	agentMemoryMaxKind    = 40
	agentMemoryMaxTitle   = 120
	agentMemoryMaxPath    = 260
	agentMemoryMaxSummary = 160
)

type AgentSessionMemory struct {
	LastIntent          string                `json:"last_intent,omitempty"`
	LastPipeline        string                `json:"last_pipeline,omitempty"`
	LastSearchQuery     string                `json:"last_search_query,omitempty"`
	LastResolvedTargets []AgentMemoryTarget   `json:"last_resolved_targets,omitempty"`
	LastSearchChoices   []search.SearchChoice `json:"last_search_choices,omitempty"`
	LastSelectedTarget  *AgentMemoryTarget    `json:"last_selected_target,omitempty"`
	ActiveTask          *AgentMemoryTask      `json:"active_task,omitempty"`
	UpdatedAt           string                `json:"updated_at,omitempty"`
}

type AgentMemoryTarget struct {
	Type        string `json:"type,omitempty"`
	Title       string `json:"title,omitempty"`
	URI         string `json:"uri,omitempty"`
	Path        string `json:"path,omitempty"`
	SourceTitle string `json:"source_title,omitempty"`
	Summary     string `json:"summary,omitempty"`
}

type AgentMemoryTask struct {
	Topic  string `json:"topic,omitempty"`
	Status string `json:"status,omitempty"`
}

func normalizeAgentSessionMemory(memory AgentSessionMemory) AgentSessionMemory {
	memory.LastIntent = strings.TrimSpace(memory.LastIntent)
	memory.LastPipeline = strings.TrimSpace(memory.LastPipeline)
	memory.LastSearchQuery = clampAgentMemoryText(memory.LastSearchQuery, agentMemoryMaxQuery)
	memory.LastResolvedTargets = normalizeAgentMemoryTargets(memory.LastResolvedTargets)
	memory.LastSearchChoices = normalizeAgentMemoryChoices(memory.LastSearchChoices)

	if memory.LastSelectedTarget != nil {
		selected := normalizeAgentMemoryTargets([]AgentMemoryTarget{*memory.LastSelectedTarget})
		if len(selected) == 0 {
			memory.LastSelectedTarget = nil
		} else {
			memory.LastSelectedTarget = &selected[0]
		}
	}
	if memory.ActiveTask != nil {
		memory.ActiveTask = &AgentMemoryTask{
			Topic:  clampAgentMemoryText(memory.ActiveTask.Topic, agentMemoryMaxTitle),
			Status: strings.TrimSpace(memory.ActiveTask.Status),
		}
	}
	if strings.TrimSpace(memory.UpdatedAt) == "" {
		memory.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	return memory
}

func agentMemorySearchContext(memory AgentSessionMemory) string {
	memory = normalizeAgentSessionMemory(memory)
	parts := []string{memory.LastSearchQuery}
	if memory.LastSelectedTarget != nil {
		parts = append(parts, memory.LastSelectedTarget.Title, memory.LastSelectedTarget.Path, memory.LastSelectedTarget.Summary)
	}
	for _, target := range memory.LastResolvedTargets {
		parts = append(parts, target.Title, target.Path, target.Summary)
	}
	return strings.Join(uniqueStrings(nonEmptyAgentMemoryParts(parts)), " ")
}

func memoryTargetsFromKnowledge(items []AgentKnowledgeItem) []AgentMemoryTarget {
	targets := make([]AgentMemoryTarget, 0, len(items))
	for _, item := range items {
		path := strings.TrimSpace(item.RelativePath)
		if path == "" {
			path = strings.TrimSpace(item.ParentPath)
		}
		targets = append(targets, AgentMemoryTarget{
			Type:        item.SourceType,
			Title:       item.Title,
			Path:        path,
			SourceTitle: item.SourceTitle,
			Summary:     item.Content,
		})
	}
	return normalizeAgentMemoryTargets(targets)
}

func memoryForAgentResponse(req AgentChatRequest, response AgentChatResponse) AgentSessionMemory {
	memory := normalizeAgentSessionMemory(req.Memory)
	pipeline := strings.TrimSpace(response.Pipeline)
	if pipeline != "" {
		memory.LastPipeline = pipeline
		memory.LastIntent = pipeline
	}
	if response.SearchPerformed {
		searchQuery := agentMemoryResponseSearchQuery(req)
		memory.LastSearchQuery = searchQuery
		memory.LastResolvedTargets = memoryTargetsFromKnowledge(response.Knowledge)
		memory.LastSearchChoices = response.SearchChoices
		status := "answered"
		if response.NeedsSelection {
			status = "selecting"
		}
		memory.ActiveTask = &AgentMemoryTask{Topic: searchQuery, Status: status}
	}
	memory.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return normalizeAgentSessionMemory(memory)
}

func agentMemoryResponseSearchQuery(req AgentChatRequest) string {
	message := strings.TrimSpace(req.Message)
	if isShortAgentFollowup(message) {
		if query := strings.TrimSpace(req.Memory.LastSearchQuery); query != "" {
			return query
		}
		if query := latestSearchContext(req.History); query != "" {
			return query
		}
	}
	return message
}

func normalizeAgentMemoryTargets(targets []AgentMemoryTarget) []AgentMemoryTarget {
	if len(targets) > agentMemoryMaxTargets {
		targets = targets[:agentMemoryMaxTargets]
	}
	normalized := make([]AgentMemoryTarget, 0, len(targets))
	for _, target := range targets {
		target.Type = strings.TrimSpace(target.Type)
		target.Title = clampAgentMemoryText(target.Title, agentMemoryMaxTitle)
		target.URI = strings.TrimSpace(target.URI)
		target.Path = clampAgentMemoryText(target.Path, agentMemoryMaxPath)
		target.SourceTitle = clampAgentMemoryText(target.SourceTitle, agentMemoryMaxTitle)
		target.Summary = clampAgentMemoryText(target.Summary, agentMemoryMaxSummary)
		normalized = append(normalized, target)
	}
	return normalized
}

func normalizeAgentMemoryChoices(choices []search.SearchChoice) []search.SearchChoice {
	if len(choices) > agentMemoryMaxChoices {
		choices = choices[:agentMemoryMaxChoices]
	}
	normalized := make([]search.SearchChoice, 0, len(choices))
	for _, choice := range choices {
		choice.ID = clampAgentMemoryText(choice.ID, agentMemoryMaxPath)
		choice.Kind = clampAgentMemoryText(choice.Kind, agentMemoryMaxKind)
		choice.SourceID = clampAgentMemoryText(choice.SourceID, agentMemoryMaxPath)
		choice.SourceTitle = clampAgentMemoryText(choice.SourceTitle, agentMemoryMaxTitle)
		choice.DocumentID = clampAgentMemoryText(choice.DocumentID, agentMemoryMaxPath)
		choice.PathPrefix = clampAgentMemoryText(choice.PathPrefix, agentMemoryMaxPath)
		choice.Title = clampAgentMemoryText(choice.Title, agentMemoryMaxTitle)
		choice.RelativePath = clampAgentMemoryText(choice.RelativePath, agentMemoryMaxPath)
		choice.ParentPath = clampAgentMemoryText(choice.ParentPath, agentMemoryMaxPath)
		choice.Snippet = clampAgentMemoryText(choice.Snippet, agentMemoryMaxSummary)
		normalized = append(normalized, choice)
	}
	return normalized
}

func nonEmptyAgentMemoryParts(parts []string) []string {
	nonEmpty := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" {
			nonEmpty = append(nonEmpty, part)
		}
	}
	return nonEmpty
}

func clampAgentMemoryText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes])
}
