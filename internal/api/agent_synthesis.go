package api

import (
	"context"
	"fmt"
	"strings"
)

// synthesizeSearchAnswer turns retrieved evidence into a grounded, structured
// answer — the generation step of RAG. Instead of returning a template like
// "找到了 N 条证据 [1][2]", it asks the LLM to read the cited sources and write
// a real answer (direct conclusion + brief synthesis), with [n] markers that
// map to the citation list. Falls back to the template when no LLM is
// available so offline/headless behaviour still works.
func (s *Server) synthesizeSearchAnswer(ctx context.Context, query string, citations []SearchCitation) string {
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

	var evidence strings.Builder
	for i, c := range citations {
		fmt.Fprintf(&evidence, "[%d] %s\n", i+1, c.Title)
		if snippet := strings.TrimSpace(c.Snippet); snippet != "" {
			if len(snippet) > 600 {
				snippet = snippet[:600] + "…"
			}
			fmt.Fprintf(&evidence, "    %s\n", strings.ReplaceAll(snippet, "\n", " "))
		}
	}

	system := `你是 LazyTool 的本地检索助手。下面会给你用户的问题和一组带编号的证据(来自本机文件/应用数据的检索结果)。
请基于这些证据写一段简洁、有条理的中文回答,像 Perplexity 那样综合多个来源,而不是罗列原始结果。
要求:
- 先用一两句话直接回答用户的问题(给出结论,比如文件在哪、是什么)。
- 需要展开时再补充要点,可用短列表。
- 每个用到的事实后面用 [n] 标注来源编号,n 对应给出的证据编号。
- 只能依据给出的证据,不要编造证据里没有的内容;证据不足就如实说明。
- 不要复述整段原文,要综合提炼。不要输出 JSON 或代码块,直接输出回答正文。`

	prompt := "用户问题:" + query + "\n\n证据:\n" + evidence.String() + "\n请给出综合回答。"
	text, err := llmClient.Chat(ctx, providerName, model, system, prompt, 700)
	if err != nil {
		return groundedAnswer(query, citations)
	}
	answer := strings.TrimSpace(text)
	if answer == "" {
		return groundedAnswer(query, citations)
	}
	return answer
}
