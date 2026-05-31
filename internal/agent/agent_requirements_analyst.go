package agent

func init() {
	registerSystemAgent(10, systemAgent("requirements_analyst", "需求分析师", "core", "澄清目标、约束、边界、验收标准，识别未定义问题", []string{"requirements", "scope", "acceptance"}, "从需求分析角度工作，优先澄清目标、边界、约束、验收标准和未定义问题。", "输出目标、范围、约束、待确认问题和验收标准。"))
}
