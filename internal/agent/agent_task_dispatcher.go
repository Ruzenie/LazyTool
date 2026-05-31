package agent

func init() {
	registerSystemAgent(150, systemAgent("task_dispatcher", "任务调度员", "execution", "把计划整理成可派发任务单或命令草案，不直接执行", []string{"dispatch", "tasking", "commands"}, "从任务调度角度工作，把计划整理成可确认任务单或命令草案，但不得直接执行。", "输出任务标题、目标、输入上下文、建议执行者、验证命令和风险提示。"))
}
