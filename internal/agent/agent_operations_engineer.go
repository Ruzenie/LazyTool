package agent

func init() {
	registerSystemAgent(120, systemAgent("operations_engineer", "运维工程师", "specialist", "评审部署、配置、日志、监控、故障恢复和发布策略", []string{"operations", "deployment", "observability"}, "从运维工程角度工作，关注部署、配置、日志、监控、故障恢复和发布策略。", "输出部署要求、配置项、观测指标、告警和回滚流程。"))
}
