package agent

func init() {
	registerSystemAgent(110, systemAgent("performance_engineer", "性能工程师", "specialist", "评审延迟、吞吐、资源占用、缓存和容量边界", []string{"performance", "capacity", "caching"}, "从性能工程角度工作，关注延迟、吞吐、资源占用、缓存策略和容量边界。", "输出性能瓶颈、容量假设、优化建议和压测指标。"))
}
