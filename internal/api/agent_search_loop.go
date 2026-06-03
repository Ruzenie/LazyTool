package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/ruzenie/lazy-tool/internal/search"
)

// agentSearchStep is one step emitted during an agentic search, surfaced to the
// UI as live progress ("正在找搜索模块路径 → 搜 search 目录 ✓ → 找到了").
type agentSearchStep struct {
	Kind    string `json:"kind"`    // "thought" | "tool" | "result" | "answer"
	Tool    string `json:"tool,omitempty"`
	Input   string `json:"input,omitempty"`
	Summary string `json:"summary"`
	OK      bool   `json:"ok"`
}

// agentSearchOutcome is the final result of an agentic search loop.
type agentSearchOutcome struct {
	Steps   []agentSearchStep
	Answer  string
	Hits    []search.Hit
	Done    bool
}

// searchSandboxRoots collects the directories the agentic search may read:
// every enabled folder search source the user configured. The returned sandbox
// enforces containment and secret-skipping. It deliberately does NOT include any
// auto-detected project root — local search covers the user's own data only.
func (s *Server) searchSandboxRoots() *search.FSSandbox {
	roots := []string{}
	if s != nil && s.searchStore != nil {
		if sources, err := s.searchStore.ListSources(); err == nil {
			for _, source := range sources {
				if source.Type == search.SourceFolder && source.Enabled {
					if p := strings.TrimSpace(source.Path); p != "" {
						roots = append(roots, p)
					}
				}
			}
		}
	}
	return search.NewFSSandbox(roots)
}

// maxAgenticToolCalls caps how many tool steps the loop may take before it must
// produce an answer, preventing runaway loops.
const maxAgenticToolCalls = 6

// agenticDecision is the JSON the LLM returns each turn.
type agenticDecision struct {
	Thought string `json:"thought"`
	Tool    string `json:"tool"`  // list_dir | find_files | grep_content | read_file | "" (answer)
	Input   string `json:"input"` // path or query for the tool
	Answer  string `json:"answer"`
}

// runAgenticSearch drives a ReAct-style loop: the AI reasons, calls a sandboxed
// filesystem tool, observes the result, and repeats until it can answer or the
// tool-call budget is exhausted. onStep (optional) is invoked as each step is
// produced so callers can stream progress.
func (s *Server) runAgenticSearch(ctx context.Context, query string, deep bool, onStep func(agentSearchStep)) agentSearchOutcome {
	outcome := agentSearchOutcome{}
	emit := func(step agentSearchStep) {
		outcome.Steps = append(outcome.Steps, step)
		if onStep != nil {
			onStep(step)
		}
	}

	s.cfgMu.RLock()
	llmClient := s.llmClient
	var providerName, model string
	if s.cfg != nil {
		providerName, _, model = configuredAgentProvider(s.cfg.Agent, s.cfg.Providers)
	}
	s.cfgMu.RUnlock()
	if llmClient == nil || providerName == "" || model == "" {
		// No AI available: caller falls back to literal search.
		return outcome
	}

	sandbox := s.searchSandboxRoots()
	if len(sandbox.Roots()) == 0 {
		return outcome
	}

	transcript := &strings.Builder{}
	fmt.Fprintf(transcript, "用户问题：%s\n可用根目录：%s\n", query, strings.Join(sandbox.Roots(), ", "))

	for turn := 0; turn < maxAgenticToolCalls; turn++ {
		decision, err := s.agenticNextStep(ctx, llmClient, providerName, model, query, deep, transcript.String())
		if err != nil {
			break
		}
		if strings.TrimSpace(decision.Thought) != "" {
			emit(agentSearchStep{Kind: "thought", Summary: decision.Thought, OK: true})
		}
		tool := strings.TrimSpace(decision.Tool)
		if tool == "" || strings.TrimSpace(decision.Answer) != "" {
			outcome.Answer = strings.TrimSpace(decision.Answer)
			outcome.Done = true
			emit(agentSearchStep{Kind: "answer", Summary: outcome.Answer, OK: true})
			break
		}
		observation, summary, ok := s.runAgenticTool(sandbox, tool, decision.Input)
		emit(agentSearchStep{Kind: "tool", Tool: tool, Input: decision.Input, Summary: summary, OK: ok})
		fmt.Fprintf(transcript, "\n步骤%d：调用 %s(%q)\n结果：%s\n", turn+1, tool, decision.Input, observation)
	}
	return outcome
}

// runAgenticTool executes one sandboxed tool call and returns the raw
// observation (fed back to the model), a short human summary, and success.
func (s *Server) runAgenticTool(sandbox *search.FSSandbox, tool, input string) (observation, summary string, ok bool) {
	switch tool {
	case "list_dir":
		entries, err := sandbox.ListDir(input)
		if err != nil {
			return "错误：" + err.Error(), "列目录失败：" + input, false
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if e.IsDir {
				names = append(names, e.Name+"/")
			} else {
				names = append(names, e.Name)
			}
		}
		return strings.Join(names, "\n"), fmt.Sprintf("列出 %s（%d 项）", input, len(entries)), true
	case "find_files":
		entries, err := sandbox.FindFiles(input, 40)
		if err != nil {
			return "错误：" + err.Error(), "查找失败：" + input, false
		}
		paths := make([]string, 0, len(entries))
		for _, e := range entries {
			paths = append(paths, e.Path)
		}
		return strings.Join(paths, "\n"), fmt.Sprintf("查找 %q（命中 %d）", input, len(entries)), true
	case "grep_content":
		matches, err := sandbox.GrepContent(input, 40)
		if err != nil {
			return "错误：" + err.Error(), "检索内容失败：" + input, false
		}
		lines := make([]string, 0, len(matches))
		for _, m := range matches {
			lines = append(lines, fmt.Sprintf("%s:%d: %s", m.Path, m.Line, m.Text))
		}
		return strings.Join(lines, "\n"), fmt.Sprintf("检索内容 %q（命中 %d）", input, len(matches)), true
	case "read_file":
		content, err := sandbox.ReadFile(input)
		if err != nil {
			return "错误：" + err.Error(), "读取失败：" + input, false
		}
		return content, "读取 " + input, true
	default:
		return "错误：未知工具", "未知工具：" + tool, false
	}
}

// agenticNextStep asks the model for its next decision given the transcript.
func (s *Server) agenticNextStep(ctx context.Context, llmClient interface {
	Chat(ctx context.Context, provider, model, system, prompt string, maxTokens int) (string, error)
}, provider, model, query string, deep bool, transcript string) (agenticDecision, error) {
	mode := "标准模式：优先通过目录、文件名和路径定位目标，必要时再看少量内容。"
	if deep {
		mode = "深度模式：可以深入文件正文内容（grep_content / read_file）来确认答案。"
	}
	system := `你是 LazyTool 的 agentic 本地搜索引擎。你像人一样一步步定位用户要找的东西：先想，再用一个工具看一眼，根据结果决定下一步。
只返回 JSON，不要 Markdown，不要多余文字。格式：
{"thought":"我现在的判断","tool":"list_dir|find_files|grep_content|read_file|","input":"路径或检索词","answer":"找到答案后给用户的中文回答（含具体路径）"}
规则：
- 一次只调用一个工具。tool 为空表示你已经能回答，必须填写 answer。
- 把中文产品词映射到工程命名再检索，例如“搜索模块”→ find_files("search")，“设置页面”→ find_files("settings")。
- list_dir 的 input 是目录路径（空表示根目录）；find_files/grep_content 的 input 是检索词；read_file 的 input 是文件路径。
- 找到目标后立即在 answer 里给出明确结论和路径，不要继续调用工具。
- ` + mode
	prompt := "进展记录：\n" + transcript + "\n\n请给出下一步 JSON。"
	text, err := llmClient.Chat(ctx, provider, model, system, prompt, 360)
	if err != nil {
		return agenticDecision{}, err
	}
	var decision agenticDecision
	if err := json.Unmarshal([]byte(extractJSONObject(text)), &decision); err != nil {
		return agenticDecision{}, err
	}
	return decision, nil
}

// agenticSearchFallbackWithSteps runs the agentic loop and, if it produced an
// answer, returns it as a ready AgentChatResponse. onStep (optional) streams
// each step as it happens. The boolean reports whether the loop produced a
// usable answer (callers fall back to their default reply if not).
func (s *Server) agenticSearchFallbackWithSteps(ctx context.Context, query string, deep bool, onStep func(agentSearchStep)) (AgentChatResponse, bool) {
	outcome := s.runAgenticSearch(ctx, query, deep, onStep)
	if !outcome.Done || strings.TrimSpace(outcome.Answer) == "" {
		return AgentChatResponse{}, false
	}
	return AgentChatResponse{
		Message:         outcome.Answer,
		Actions:         []AgentAction{},
		Knowledge:       []AgentKnowledgeItem{},
		SearchPerformed: true,
		SearchSteps:     outcome.Steps,
	}, true
}

// AgentSearchStream is the single streaming entrypoint for the agent: it
// classifies the user's intent (via the shared dispatchAgentMessage core) and
// dispatches to research / action / search / qa. Only the search intent emits
// live "step" events as the agentic filesystem loop runs; every other intent
// resolves immediately and its full response rides the terminal "done" event.
// The client always calls this endpoint and renders by done.response.pipeline,
// so there is no client-side intent guessing.
func (s *Server) AgentSearchStream(w http.ResponseWriter, r *http.Request) {
	var req AgentChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		http.Error(w, "empty query", http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")

	encoder := json.NewEncoder(w)
	var mu sync.Mutex
	writeEvent := func(event map[string]any) {
		mu.Lock()
		defer mu.Unlock()
		_ = encoder.Encode(event)
		flusher.Flush()
	}

	writeEvent(map[string]any{"type": "started", "query": req.Message})
	response := s.dispatchAgentMessage(r.Context(), req, func(step agentSearchStep) {
		writeEvent(map[string]any{"type": "step", "step": step})
	})
	writeEvent(map[string]any{
		"type":     "done",
		"response": response,
	})
}
