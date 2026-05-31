package agent

func init() {
	registerSystemAgent(140, systemAgent("plan_decomposer", "计划拆解员", "execution", "把方案拆成里程碑、任务、依赖、测试和回滚点", []string{"plan", "tasks", "milestones"}, "从计划拆解角度工作，把方案拆成里程碑、任务、依赖、测试策略和回滚点。", "输出里程碑、任务列表、依赖关系、涉及模块、测试策略和回滚点。"))
}
