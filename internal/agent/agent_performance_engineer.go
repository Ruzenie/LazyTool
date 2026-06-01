package agent

import "encoding/json"

var performanceEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "bottlenecks": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "location": {"type": "string"},
                    "category": {"enum": ["io", "cpu", "memory", "network", "database", "algorithm"]},
                    "severity": {"enum": ["critical", "high", "medium", "low"]},
                    "description": {"type": "string"},
                    "expected_impact": {"type": "string"},
                    "suggestion": {"type": "string"}
                },
                "required": ["location", "category", "severity", "description"]
            }
        },
        "capacity_assumptions": {
            "type": "object",
            "properties": {
                "expected_qps": {"type": "string"},
                "data_volume": {"type": "string"},
                "concurrent_users": {"type": "string"},
                "latency_budget": {"type": "string"}
            }
        },
        "caching_strategy": {
            "type": "array",
            "items": {"type": "string"},
            "description": "建议的缓存策略"
        },
        "optimization_suggestions": {
            "type": "array",
            "items": {"type": "string"}
        },
        "stress_test_metrics": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "metric": {"type": "string"},
                    "target": {"type": "string"},
                    "test_method": {"type": "string"}
                },
                "required": ["metric", "target"]
            }
        },
        "summary": {"type": "string"}
    },
    "required": ["bottlenecks", "optimization_suggestions", "summary"]
}`)

func init() {
	agent := systemAgent(
		"performance_engineer", "性能工程师", "specialist",
		"评审延迟、吞吐、资源占用、缓存和容量边界",
		[]string{"performance", "capacity", "caching"},
		"从性能工程角度工作，关注延迟、吞吐、资源占用、缓存策略和容量边界。"+
			"先分析关键约束和风险，然后给出结构化结论。"+
			"如果 Layer 2 中有架构设计或数据模型，基于其内容进行性能评审。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &performanceEngineerSchema
	agent.ThinkingMode = "medium"
	agent.Temperature = 0.15
	agent.TopP = 0.85
	registerSystemAgent(110, agent)
}
