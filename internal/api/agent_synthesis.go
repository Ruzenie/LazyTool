package api

import (
	"context"
	"fmt"
	"github.com/ruzenie/lazy-tool/internal/agentapi"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/ruzenie/lazy-tool/internal/search"
)

// synthesizeSearchAnswer turns retrieved evidence into a grounded, structured
// answer — the generation step of RAG. Instead of returning a template like
// "找到了 N 条证据 [1][2]", it asks the LLM to read the cited sources and write
// a real answer (direct conclusion + brief synthesis), with [n] markers that
// map to the citation list. Falls back to the template when no LLM is
// available so offline/headless behaviour still works.
//
// When deep is true, it additionally reads the real file bodies behind each
// citation (sandboxed) and feeds focused excerpts to the LLM, so the answer can
// explain what a module/file actually does — not just where it lives.
func (s *Server) synthesizeSearchAnswer(ctx context.Context, query string, citations []search.Citation, deep bool, onStep func(agentapi.SearchStep)) string {
	if len(citations) == 0 {
		return groundedAnswer(query, citations)
	}
	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		return groundedAnswer(query, citations)
	}

	evidence := s.buildSynthesisEvidence(citations, deep, onStep)

	system := `你是 LazyTool 的本地检索助手。下面会给你用户的问题和一组带编号的证据(来自本机文件/应用数据的检索结果)。
请基于这些证据写一段简洁、有条理的中文回答,像 Perplexity 那样综合多个来源,而不是罗列原始结果。
要求:
- 先用一两句话直接回答用户的问题(给出结论,比如文件在哪、是什么、负责什么)。
- 需要展开时再补充要点,可用短列表;如果证据里有文件正文,请据此说明它的职责和关键逻辑。
- 每个用到的事实后面用 [n] 标注来源编号,n 对应给出的证据编号。
- 只能依据给出的证据,不要编造证据里没有的内容;证据不足就如实说明。
- 不要复述整段原文,要综合提炼。不要输出 JSON 或代码块,直接输出回答正文。`

	prompt := "用户问题:" + query + "\n\n证据:\n" + evidence + "\n请给出综合回答。"
	maxTokens := 700
	if deep {
		maxTokens = 1100
	}
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, maxTokens)
	if err != nil {
		return groundedAnswer(query, citations)
	}
	answer := strings.TrimSpace(text)
	if answer == "" {
		return groundedAnswer(query, citations)
	}
	return answer
}

// buildSynthesisEvidence renders the numbered evidence block fed to the LLM.
// In standard mode it uses the index snippet. In deep mode it additionally
// reads the real file body (sandboxed, secret-safe) for file:// citations so
// the model has genuine content to summarize, not just a path-ish snippet.
func (s *Server) buildSynthesisEvidence(citations []search.Citation, deep bool, onStep func(agentapi.SearchStep)) string {
	var sandbox *search.FSSandbox
	if deep {
		sandbox = s.searchSandboxRoots()
	}
	var evidence strings.Builder
	for i, c := range citations {
		fmt.Fprintf(&evidence, "[%d] %s\n", i+1, c.Title)
		if snippet := strings.TrimSpace(c.Snippet); snippet != "" {
			if len(snippet) > 400 {
				snippet = snippet[:400] + "…"
			}
			fmt.Fprintf(&evidence, "    摘要: %s\n", strings.ReplaceAll(snippet, "\n", " "))
		}
		if deep && sandbox != nil {
			if body := readCitationBody(sandbox, c, onStep); body != "" {
				fmt.Fprintf(&evidence, "    文件正文(节选):\n%s\n", indentLines(body, "      "))
			}
		}
	}
	return evidence.String()
}

// readCitationBody returns a sandboxed excerpt of the content behind a
// citation. It handles two URI shapes:
//   - file://<abs>            → reads that file
//   - lazytool://project-structure/<relpath> → resolves the dir/file in the
//     sandbox; for a directory it reads a few representative text files so the
//     model can explain what the module does.
//
// Returns "" when nothing readable resolves.
func readCitationBody(sandbox *search.FSSandbox, c search.Citation, onStep func(agentapi.SearchStep)) string {
	parsed, err := url.Parse(c.URI)
	if err != nil {
		return ""
	}
	switch strings.ToLower(parsed.Scheme) {
	case "file":
		if parsed.Path == "" {
			return ""
		}
		return readSandboxFile(sandbox, parsed.Path, c.Title, onStep)
	case "lazytool":
		if parsed.Host != "project-structure" {
			return ""
		}
		rel := strings.Trim(parsed.Path, "/")
		if rel == "" {
			return ""
		}
		return readSandboxRelative(sandbox, rel, c.Title, onStep)
	default:
		return ""
	}
}

// readSandboxRelative resolves a project-relative path inside the sandbox. For
// a file it reads the file; for a directory it reads up to a few representative
// text files so a "what is this module" answer has real material.
func readSandboxRelative(sandbox *search.FSSandbox, rel, title string, onStep func(agentapi.SearchStep)) string {
	entries, err := sandbox.ListDir(rel)
	if err != nil {
		// Not a directory — try reading it as a file.
		return readSandboxFile(sandbox, rel, title, onStep)
	}
	if onStep != nil {
		onStep(agentapi.SearchStep{Kind: "tool", Tool: "list_dir", Input: rel, Summary: "列出 " + rel, OK: true})
	}
	var b strings.Builder
	read := 0
	for _, entry := range entries {
		if read >= 3 {
			break
		}
		if entry.IsDir || !search.IsTextLikePath(entry.Name) {
			continue
		}
		body := readSandboxFile(sandbox, filepath.Join(rel, entry.Name), entry.Name, onStep)
		if body == "" {
			continue
		}
		if excerpt := firstLines(body, 40); excerpt != "" {
			fmt.Fprintf(&b, "  · %s:\n%s\n", entry.Name, indentLines(excerpt, "    "))
			read++
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func readSandboxFile(sandbox *search.FSSandbox, path, label string, onStep func(agentapi.SearchStep)) string {
	if onStep != nil {
		onStep(agentapi.SearchStep{Kind: "tool", Tool: "read_file", Input: label, Summary: "读取 " + label, OK: true})
	}
	body, err := sandbox.ReadFile(path)
	if err != nil {
		if onStep != nil {
			onStep(agentapi.SearchStep{Kind: "result", Tool: "read_file", Input: label, Summary: "无法读取 " + label, OK: false})
		}
		return ""
	}
	body = strings.TrimSpace(body)
	if len(body) > 2400 {
		body = body[:2400] + "\n…(已截断)"
	}
	return body
}

func firstLines(text string, n int) string {
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[:n]
		lines = append(lines, "…")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func indentLines(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}
