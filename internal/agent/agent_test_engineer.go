package agent

func init() {
	registerSystemAgent(60, systemAgent("test_engineer", "测试工程师", "core", "设计测试策略、验收用例、回归范围和可观测结果", []string{"testing", "acceptance", "regression"}, "从测试工程角度工作，关注可验证行为、验收用例、回归范围和测试数据。", "输出测试策略、关键用例、回归范围和可观测验收标准。"))
}
