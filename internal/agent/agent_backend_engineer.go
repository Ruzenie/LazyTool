package agent

func init() {
	registerSystemAgent(80, systemAgent("backend_engineer", "后端工程师", "specialist", "评审 API、服务边界、错误处理、并发和兼容性", []string{"backend", "api", "concurrency"}, "从后端工程角度工作，关注 API 契约、服务边界、错误处理、并发控制和兼容性。", "输出 API 设计、服务边界、错误处理策略和兼容性要求。"))
}
