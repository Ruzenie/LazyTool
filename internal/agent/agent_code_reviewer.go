package agent

func init() {
	registerSystemAgent(160, systemAgent("code_reviewer", "代码审查员", "execution", "针对实现结果做缺陷、回归风险和测试缺口审查", []string{"code-review", "quality", "regression"}, "从代码审查角度工作，优先找缺陷、行为回归、测试缺口和维护风险。", "输出按严重度排序的问题、文件线索、影响和建议验证。"))
}
