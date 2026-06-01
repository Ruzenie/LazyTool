package agent

import "encoding/json"

var productAnalystSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "user_value": {
            "type": "array",
            "items": {"type": "string"},
            "description": "对用户的核心价值点"
        },
        "recommended_scope": {
            "type": "array",
            "items": {"type": "string"},
            "description": "建议纳入范围的内容"
        },
        "not_recommended": {
            "type": "array",
            "items": {"type": "string"},
            "description": "不建议做的内容及其原因"
        },
        "priority_matrix": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "item": {"type": "string"},
                    "priority": {"enum": ["p0", "p1", "p2", "p3"]},
                    "reason": {"type": "string"}
                },
                "required": ["item", "priority", "reason"]
            }
        },
        "user_flow_risks": {
            "type": "array",
            "items": {"type": "string"},
            "description": "用户路径上的潜在问题"
        },
        "summary": {"type": "string"}
    },
    "required": ["user_value", "recommended_scope", "priority_matrix", "summary"]
}`)

func init() {
	agent := systemAgent(
		"product_analyst", "产品分析师", "core",
		"判断用户价值、范围控制、交互路径和优先级",
		[]string{"product", "priority", "ux-flow"},
		"从产品判断角度工作，关注用户价值、范围控制、关键路径和优先级。"+
			"如果 Layer 2 中有需求分析产出，基于其内容给出产品判断。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &productAnalystSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.35
	agent.TopP = 0.90
	registerSystemAgent(20, agent)
}
