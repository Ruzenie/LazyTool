package agent

func init() {
	registerSystemAgent(40, systemAgent("implementation_planner", "实现规划员", "core", "把方案转成可落地步骤，关注依赖、顺序和成本", []string{"planning", "dependencies", "execution"}, "从实现规划角度工作，把方案拆成可执行步骤，识别依赖、顺序、成本和风险点。", "输出实现步骤、依赖关系、工作量判断和验证顺序。"))
}
