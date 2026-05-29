package api

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type AgentCommandSuggestion struct {
	Command     string `json:"command"`
	InsertText  string `json:"insert_text"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Executor    string `json:"executor"`
}

func (s *Server) ListAgentCommands(w http.ResponseWriter, r *http.Request) {
	executor := normalizeAgentExecutor(r.URL.Query().Get("executor"))
	workdir := strings.TrimSpace(r.URL.Query().Get("workdir"))
	suggestions := discoverAgentCommands(executor, workdir)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(suggestions)
}

func normalizeAgentExecutor(executor string) string {
	switch strings.TrimSpace(executor) {
	case "claude", "claude-code":
		return "claude-code"
	case "opencode":
		return "opencode"
	default:
		return "codex"
	}
}

func discoverAgentCommands(executor, workdir string) []AgentCommandSuggestion {
	seen := map[string]AgentCommandSuggestion{}
	add := func(suggestion AgentCommandSuggestion) {
		suggestion.Command = normalizeSlashCommand(suggestion.Command)
		if suggestion.Command == "" {
			return
		}
		if suggestion.InsertText == "" {
			suggestion.InsertText = suggestion.Command
		}
		if suggestion.Title == "" {
			suggestion.Title = suggestion.Command
		}
		suggestion.Executor = executor
		key := strings.ToLower(suggestion.Command)
		if existing, ok := seen[key]; ok {
			if suggestion.Source != "" && !strings.Contains(existing.Source, suggestion.Source) {
				if existing.Source == "" {
					existing.Source = suggestion.Source
				} else {
					existing.Source = existing.Source + ", " + suggestion.Source
				}
			}
			if existing.Description == "" {
				existing.Description = suggestion.Description
			}
			seen[key] = existing
			return
		}
		seen[key] = suggestion
	}

	for _, suggestion := range nativeHelpCommands(executor) {
		add(suggestion)
	}
	for _, suggestion := range fileBackedAgentCommands(executor, workdir) {
		add(suggestion)
	}

	items := make([]AgentCommandSuggestion, 0, len(seen))
	for _, suggestion := range seen {
		items = append(items, suggestion)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].Command < items[j].Command
	})
	return items
}

func nativeHelpCommands(executor string) []AgentCommandSuggestion {
	binary := "codex"
	if executor == "claude-code" {
		binary = "claude"
	} else if executor == "opencode" {
		binary = "opencode"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
	defer cancel()
	output, err := exec.CommandContext(ctx, binary, "--help").CombinedOutput()
	if err != nil && len(output) == 0 {
		return nil
	}
	return parseNativeHelpCommands(executor, string(output))
}

func parseNativeHelpCommands(executor, helpText string) []AgentCommandSuggestion {
	var suggestions []AgentCommandSuggestion
	scanner := bufio.NewScanner(strings.NewReader(helpText))
	inCommands := false
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "Commands:" {
			inCommands = true
			continue
		}
		if inCommands && isHelpSectionHeader(trimmed) {
			inCommands = false
		}
		if inCommands {
			command, description := parseHelpCommandLine(line)
			if command != "" {
				suggestions = append(suggestions, AgentCommandSuggestion{
					Command:     "/" + command,
					Title:       "/" + command,
					Description: description,
					Source:      executor + " --help",
				})
			}
		}
		if strings.Contains(line, "--resume") {
			suggestions = append(suggestions, AgentCommandSuggestion{
				Command:     "/resume",
				Title:       "/resume",
				Description: "Resume a native session",
				Source:      executor + " --help",
			})
		}
		if strings.Contains(line, "--continue") {
			suggestions = append(suggestions, AgentCommandSuggestion{
				Command:     "/continue",
				Title:       "/continue",
				Description: "Continue the most recent native session",
				Source:      executor + " --help",
			})
		}
	}
	return suggestions
}

func isHelpSectionHeader(trimmed string) bool {
	if trimmed == "" || strings.HasPrefix(trimmed, "-") || strings.HasPrefix(trimmed, "[") {
		return false
	}
	return strings.HasSuffix(trimmed, ":") && !strings.Contains(trimmed, " ")
}

func parseHelpCommandLine(line string) (string, string) {
	if len(line) < 3 || !strings.HasPrefix(line, "  ") || line[2] == ' ' {
		return "", ""
	}
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return "", ""
	}
	name := strings.Split(fields[0], "|")[0]
	name = strings.Trim(name, ",")
	if !isValidHelpCommandName(name) {
		return "", ""
	}
	description := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), fields[0]))
	return name, description
}

func isValidHelpCommandName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") || strings.Contains(name, "<") || strings.Contains(name, "[") {
		return false
	}
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			continue
		}
		return false
	}
	return true
}

func fileBackedAgentCommands(executor, workdir string) []AgentCommandSuggestion {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	var suggestions []AgentCommandSuggestion
	if executor == "codex" {
		if fileExists(filepath.Join(home, ".codex", "session_index.jsonl")) || fileExists(filepath.Join(home, ".codex", "history.jsonl")) {
			suggestions = append(suggestions, AgentCommandSuggestion{
				Command:     "/resume",
				Title:       "/resume",
				Description: "Detected from Codex session history",
				Source:      "~/.codex sessions",
			})
		}
		if hasAnyFile(filepath.Join(home, ".codex", "plugins")) {
			suggestions = append(suggestions, AgentCommandSuggestion{
				Command:     "/plugin",
				Title:       "/plugin",
				Description: "Detected from Codex plugin cache",
				Source:      "~/.codex plugins",
			})
		}
	}
	if executor == "claude-code" {
		if hasAnyFile(filepath.Join(home, ".claude", "transcripts")) || hasAnyFile(filepath.Join(home, ".claude", "projects")) {
			suggestions = append(suggestions, AgentCommandSuggestion{
				Command:     "/resume",
				Title:       "/resume",
				Description: "Detected from Claude transcript history",
				Source:      "~/.claude sessions",
			})
		}
		if fileExists(filepath.Join(home, ".claude", "plugins", "installed_plugins.json")) {
			suggestions = append(suggestions, AgentCommandSuggestion{
				Command:     "/plugin",
				Title:       "/plugin",
				Description: "Detected from Claude plugin registry",
				Source:      "~/.claude plugins",
			})
		}
	}

	for _, dir := range commandDirectories(executor, home, workdir) {
		suggestions = append(suggestions, commandsFromDirectory(dir, executor)...)
	}
	return suggestions
}

func commandDirectories(executor, home, workdir string) []string {
	var dirs []string
	roots := []string{}
	switch executor {
	case "claude-code":
		dirs = append(dirs, filepath.Join(home, ".claude", "commands"))
		roots = append(roots, filepath.Join(home, ".claude", "plugins", "cache"))
	case "codex":
		dirs = append(dirs,
			filepath.Join(home, ".codex", "helloagents", "user", "commands"),
			filepath.Join(home, ".codex", "commands"),
		)
		roots = append(roots, filepath.Join(home, ".codex", "plugins", "cache"))
	}
	if strings.TrimSpace(workdir) != "" {
		if executor == "claude-code" {
			dirs = append(dirs, filepath.Join(workdir, ".claude", "commands"))
		}
		if executor == "codex" {
			dirs = append(dirs, filepath.Join(workdir, ".codex", "commands"))
		}
	}
	for _, root := range roots {
		dirs = append(dirs, nestedCommandDirectories(root)...)
	}
	return dirs
}

func nestedCommandDirectories(root string) []string {
	var dirs []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		switch d.Name() {
		case ".git", "node_modules", "tests", "docs":
			return filepath.SkipDir
		case "commands":
			dirs = append(dirs, path)
			return filepath.SkipDir
		default:
			return nil
		}
	})
	return dirs
}

func commandsFromDirectory(dir, executor string) []AgentCommandSuggestion {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var suggestions []AgentCommandSuggestion
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), "_") || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		title, description := markdownCommandSummary(path, name)
		suggestions = append(suggestions, AgentCommandSuggestion{
			Command:     "/" + name,
			Title:       title,
			Description: description,
			Source:      sourceLabelForPath(path, executor),
		})
	}
	return suggestions
}

func markdownCommandSummary(path, fallback string) (string, string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "/" + fallback, ""
	}
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "#")), ""
		}
		if line != "" && !strings.HasPrefix(line, "---") {
			return "/" + fallback, strings.Trim(line, "# ")
		}
	}
	return "/" + fallback, ""
}

func sourceLabelForPath(path, executor string) string {
	if strings.Contains(path, ".claude") {
		return "Claude command file"
	}
	if strings.Contains(path, ".codex") {
		return "Codex command file"
	}
	return executor + " command file"
}

func normalizeSlashCommand(command string) string {
	command = strings.TrimSpace(command)
	if command == "" {
		return ""
	}
	if !strings.HasPrefix(command, "/") {
		command = "/" + command
	}
	return command
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func hasAnyFile(root string) bool {
	entries, err := os.ReadDir(root)
	return err == nil && len(entries) > 0
}
