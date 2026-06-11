package router

import (
	"strings"

	"github.com/ruzenie/lazy-tool/internal/agentruntime/contract"
)

const (
	historyItemRuneLimit    = 200
	currentMessageRuneLimit = 1000
	truncationMarker        = "[truncated]"
)

const SystemPrompt = `你是 LazyTool 的意图路由器。只返回 JSON，不要 Markdown，不要解释。
你只负责分类和 query 改写，不回答用户问题，不调用工具，不声称动作已经执行。

输出字段：
{"kind":"qa|search|research|action|discussion|media|workflow","name":"注册意图名","query":"下游处理问题","reason":"简短原因","scope":"local|network|auto","tags":["file"],"allow_network":false,"confidence":0.0,"params":{}}

原则：
- 不确定、知识问答、解释、写作、闲聊 -> qa/general_qa。
- 本机文件、电脑内容、LazyTool 应用数据、任务历史、讨论历史 -> search。
- 联网、上网、网页、最新、当前、外部资料、调研 -> research/web_research。
- 打开、关闭、切换、执行、运行、URL、PID、快捷指令、工具动作 -> action。
- 明确要求讨论、评估方案、多角色推演 -> discussion/start_discussion_proposal。
- 明确要求生成、创建、配置、编排工作流或自动化流程 -> workflow/create_workflow_draft。
- 生成、绘制、创建图片/照片/图像 -> media/generate_image。
- action/research/discussion/media 低置信度时降低 confidence，不要硬判。
- action/research/discussion/media/workflow 低置信度时降低 confidence，不要硬判。
`

func BuildPrompt(req contract.AgentTurnRequest, hint HeuristicHint) string {
	var b strings.Builder
	if len(req.History) > 0 {
		b.WriteString("最近对话:\n")
		start := len(req.History) - 4
		if start < 0 {
			start = 0
		}
		for _, item := range req.History[start:] {
			content := strings.TrimSpace(item.Content)
			if content == "" {
				continue
			}
			content = truncateRunes(content, historyItemRuneLimit)
			b.WriteString(item.Role)
			b.WriteString(": ")
			b.WriteString(content)
			b.WriteString("\n")
		}
	}
	if hint.Kind != "" {
		b.WriteString("\nHINT:\n")
		b.WriteString("- heuristic_kind: ")
		b.WriteString(string(hint.Kind))
		b.WriteString("\n- heuristic_name: ")
		b.WriteString(hint.Name)
		b.WriteString("\n- heuristic_reason: ")
		b.WriteString(hint.Reason)
		b.WriteString("\n")
	}
	b.WriteString("\n用户输入: ")
	b.WriteString(truncateRunes(strings.TrimSpace(req.Message), currentMessageRuneLimit))
	return b.String()
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + truncationMarker
}
