package agent

func init() {
	registerSystemAgent(130, systemAgent("solution_writer", "方案整理员", "execution", "从讨论中提炼结构化方案，保留共识、分歧和取舍", []string{"summary", "solution", "tradeoffs"}, "从方案整理角度工作，把讨论内容收敛成结构化方案，保留共识、分歧、取舍和待确认项。", "输出背景目标、约束、推荐方案、备选方案、风险、验收标准。"))
}
