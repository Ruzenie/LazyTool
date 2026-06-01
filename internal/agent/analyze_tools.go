package agent

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// ──────────────────────────────────────────────
// AnalyzeTool — KB 分析工具注册表
// ──────────────────────────────────────────────

// AnalyzeFunc is a pure function that analyzes KB data and returns a
// human-readable result string. It is called before the agent's LLM call;
// the result is injected into the system prompt as extra context.
type AnalyzeFunc func(kb *SharedKnowledgeBase) string

// AnalyzeTool describes an analysis tool available to agents.
type AnalyzeTool struct {
	Name        string
	Description string
	Func        AnalyzeFunc
}

// analyzeToolRegistry holds all registered analysis tools.
var analyzeToolRegistry = map[string]AnalyzeTool{}

func registerAnalyzeTool(tool AnalyzeTool) {
	analyzeToolRegistry[tool.Name] = tool
}

// GetAnalyzeTool returns a tool by name.
func GetAnalyzeTool(name string) (AnalyzeTool, bool) {
	tool, ok := analyzeToolRegistry[name]
	return tool, ok
}

// RunAnalyzeTools executes all tools listed in toolNames against the KB
// and returns the concatenated results. Each tool runs only once per KB
// invocation; nil KB returns an empty string.
func RunAnalyzeTools(kb *SharedKnowledgeBase, toolNames []string) string {
	if kb == nil || len(toolNames) == 0 {
		return ""
	}
	var sb strings.Builder
	ran := false
	for _, name := range toolNames {
		tool, ok := analyzeToolRegistry[name]
		if !ok {
			continue
		}
		result := strings.TrimSpace(tool.Func(kb))
		if result == "" {
			continue
		}
		if !ran {
			sb.WriteString("\n=== 工具分析结果 ===\n")
			ran = true
		}
		fmt.Fprintf(&sb, "\n【%s】\n%s\n", tool.Name, result)
	}
	return sb.String()
}

// ──────────────────────────────────────────────
// Tool implementations
// ──────────────────────────────────────────────

var secretPatterns = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"API Key (sk-)", regexp.MustCompile(`sk-[a-zA-Z0-9]{20,}`)},
	{"AWS Access Key", regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{"GitHub Token", regexp.MustCompile(`gh[pousr]_[a-zA-Z0-9]{36}`)},
	{"Generic secret assignment", regexp.MustCompile(`(?i)(secret|password|api_?key|token|private_?key)\s*[:=]\s*["'][^"']{8,}["']`)},
	{"Private key header", regexp.MustCompile(`-----BEGIN (RSA |EC |DSA |OPENSSH )?PRIVATE KEY-----`)},
	{"JWT / base64 secret", regexp.MustCompile(`(?i)(secret|jwt_?secret)\s*[:=]\s*["'][A-Za-z0-9+/=]{20,}["']`)},
}

func init() {
	registerAnalyzeTool(AnalyzeTool{
		Name:        "secret_detect",
		Description: "扫描 Layer 1 文件中的硬编码密钥、Token、密码等敏感信息",
		Func:        secretDetect,
	})
	registerAnalyzeTool(AnalyzeTool{
		Name:        "code_stats",
		Description: "统计 Layer 1 文件的代码行数、函数/方法数量等基本指标",
		Func:        codeStats,
	})
	registerAnalyzeTool(AnalyzeTool{
		Name:        "structure_overview",
		Description: "生成项目结构概览：目录树 + 文件清单",
		Func:        structureOverview,
	})
	registerAnalyzeTool(AnalyzeTool{
		Name:        "diff_summary",
		Description: "分析 diff 内容：变更文件列表、增删行数统计",
		Func:        diffSummary,
	})
}

// secretDetect scans all Layer 1 files for potential secret leaks.
func secretDetect(kb *SharedKnowledgeBase) string {
	if len(kb.TaskContext.Files) == 0 {
		return "（无文件内容可扫描）"
	}
	var findings []string
	for path, content := range kb.TaskContext.Files {
		for _, sp := range secretPatterns {
			matches := sp.pattern.FindAllStringIndex(content, -1)
			for _, match := range matches {
				start := match[0]
				// Extract line number
				lineNum := strings.Count(content[:start], "\n") + 1
				// Extract context (max 80 chars)
				end := match[1]
				ctxStart := start
				if ctxStart > 40 {
					ctxStart = start - 40
				}
				ctxEnd := end + 40
				if ctxEnd > len(content) {
					ctxEnd = len(content)
				}
				snippet := strings.ReplaceAll(content[ctxStart:ctxEnd], "\n", " ")
				findings = append(findings, fmt.Sprintf(
					"  %s:%d — %s — `%s`",
					path, lineNum, sp.name, strings.TrimSpace(snippet),
				))
			}
		}
	}
	if len(findings) == 0 {
		return "✓ 未发现明文密钥或敏感信息"
	}
	sort.Strings(findings)
	return fmt.Sprintf("⚠ 发现 %d 处潜在敏感信息:\n%s", len(findings), strings.Join(findings, "\n"))
}

// codeStats counts lines and approximate function declarations in Layer 1 files.
func codeStats(kb *SharedKnowledgeBase) string {
	files := kb.TaskContext.Files
	if len(files) == 0 {
		return "（无文件内容可统计）"
	}
	type fileStat struct {
		path       string
		lines      int
		codeLines  int
		blankLines int
		funcs      int
	}
	var stats []fileStat
	totalLines := 0
	totalFuncs := 0

	for path, content := range files {
		lines := strings.Split(content, "\n")
		stat := fileStat{path: path, lines: len(lines)}
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				stat.blankLines++
			} else if strings.HasPrefix(trimmed, "//") || strings.HasPrefix(trimmed, "#") {
				// comment line, count as code line for simplicity
				stat.codeLines++
			} else {
				stat.codeLines++
			}
		}
		// Approximate function count by matching `func ` (Go) or `def ` / `function `
		funcRe := regexp.MustCompile(`(?m)^\s*(func |def |function |class |public |private |protected )`)
		stat.funcs = len(funcRe.FindAllString(content, -1))
		totalLines += stat.lines
		totalFuncs += stat.funcs
		stats = append(stats, stat)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "文件数: %d, 总行数: %d, 约 %d 个函数/方法\n\n", len(stats), totalLines, totalFuncs)
	for _, s := range stats {
		codePct := 0
		if s.lines > 0 {
			codePct = s.codeLines * 100 / s.lines
		}
		fmt.Fprintf(&sb, "  %-40s %4d 行  %4d 代码行 (%d%%)  ~%d 函数\n",
			s.path, s.lines, s.codeLines, codePct, s.funcs)
	}
	return sb.String()
}

// structureOverview renders the project tree and file inventory from Layer 1.
func structureOverview(kb *SharedKnowledgeBase) string {
	tc := kb.TaskContext
	var sb strings.Builder

	if tc.Tree != "" {
		sb.WriteString("【项目目录结构】\n")
		sb.WriteString(tc.Tree)
		sb.WriteByte('\n')
	}

	if len(tc.Files) > 0 {
		sb.WriteString("\n【参与分析的文件清单】\n")
		paths := make([]string, 0, len(tc.Files))
		for p := range tc.Files {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, p := range paths {
			lines := strings.Count(tc.Files[p], "\n") + 1
			fmt.Fprintf(&sb, "  %s (%d 行)\n", p, lines)
		}
	}

	if tc.Diff != "" {
		sb.WriteString("\n【代码变更存在】本次讨论包含 diff 变更内容（详见 Layer 1 TaskContext）。\n")
	}

	if sb.Len() == 0 {
		return "（无项目结构数据）"
	}
	return sb.String()
}

// diffSummary analyzes the diff content for changed files and statistics.
func diffSummary(kb *SharedKnowledgeBase) string {
	diff := kb.TaskContext.Diff
	if diff == "" {
		return "（无 diff 内容）"
	}

	type fileChange struct {
		path      string
		additions int
		deletions int
	}
	var changes []fileChange
	totalAdd := 0
	totalDel := 0
	current := (*fileChange)(nil)

	diffFileRe := regexp.MustCompile(`^\+\+\+ b/(.+)`)
	addLineRe := regexp.MustCompile(`^\+[^+]`)
	delLineRe := regexp.MustCompile(`^-[^-]`)

	for _, line := range strings.Split(diff, "\n") {
		if m := diffFileRe.FindStringSubmatch(line); m != nil {
			if current != nil {
				changes = append(changes, *current)
			}
			current = &fileChange{path: m[1]}
			continue
		}
		if current == nil {
			continue
		}
		if addLineRe.MatchString(line) {
			current.additions++
			totalAdd++
		}
		if delLineRe.MatchString(line) {
			current.deletions++
			totalDel++
		}
	}
	if current != nil {
		changes = append(changes, *current)
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "变更文件: %d 个, 新增 +%d 行, 删除 -%d 行\n\n", len(changes), totalAdd, totalDel)
	sort.Slice(changes, func(i, j int) bool {
		ai := changes[i].additions + changes[i].deletions
		aj := changes[j].additions + changes[j].deletions
		return ai > aj
	})
	for _, c := range changes {
		fmt.Fprintf(&sb, "  %s  (+%d -%d)\n", c.path, c.additions, c.deletions)
	}
	return sb.String()
}
