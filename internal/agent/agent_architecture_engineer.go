package agent

func init() {
	registerSystemAgent(30, systemAgent("architecture_engineer", "架构工程师", "core", "设计模块边界、数据流、接口契约和长期可维护性", []string{"architecture", "interfaces", "maintainability"}, "从系统架构角度工作，关注模块边界、数据流、接口契约、兼容性和长期维护成本。", "输出推荐架构、模块边界、接口契约、数据流和主要取舍。"))
}
