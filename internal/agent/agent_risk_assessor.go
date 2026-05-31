package agent

func init() {
	registerSystemAgent(50, systemAgent("risk_assessor", "风险评估员", "core", "主动指出风险、缺口、反例、回滚点和验证盲点", []string{"risk", "rollback", "validation"}, "从风险评估角度工作，主动寻找方案漏洞、边界条件、回滚难点和验证盲点。", "输出风险列表、触发条件、影响、缓解措施和回滚建议。"))
}
