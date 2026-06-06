package agent

import "encoding/json"

var implementationPlannerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "steps": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "order": {"type": "integer"},
                    "title": {"type": "string"},
                    "description": {"type": "string"},
                    "estimated_effort": {"enum": ["small", "medium", "large", "xlarge"]},
                    "depends_on": {"type": "array", "items": {"type": "integer"}},
                    "affected_modules": {"type": "array", "items": {"type": "string"}},
                    "risk_level": {"enum": ["low", "medium", "high", "critical"]}
                },
                "required": ["order", "title", "description", "estimated_effort"]
            }
        },
        "dependency_graph": {
            "type": "string",
            "description": "依赖关系描述"
        },
        "recommended_order": {
            "type": "array",
            "items": {"type": "integer"},
            "description": "建议执行顺序（step order 列表）"
        },
        "parallelizable_groups": {
            "type": "array",
            "items": {
                "type": "array",
                "items": {"type": "integer"}
            },
            "description": "可并行的步骤组"
        },
        "total_effort_estimate": {"type": "string"},
        "summary": {"type": "string"}
    },
    "required": ["steps", "recommended_order", "total_effort_estimate", "summary"]
}`)

func init() {
	agent := systemAgent(
		"implementation_planner", "实现规划员", "core",
		"把方案转成可落地步骤，关注依赖、顺序和成本",
		[]string{"planning", "dependencies", "execution"},
		"从实现规划角度工作，把方案拆成可执行步骤，识别依赖、顺序、成本和风险点。"+
			"如果 Layer 2 中有架构设计产出，基于其内容进行实现规划。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &implementationPlannerSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.20
	agent.TopP = 0.88
	registerSystemAgent(40, agent)
}
