package agent

import "encoding/json"

var requirementsAnalystSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "goals": {
            "type": "array",
            "items": {"type": "string"},
            "description": "提炼后的目标列表"
        },
        "scope": {
            "type": "object",
            "properties": {
                "included": {"type": "array", "items": {"type": "string"}},
                "excluded": {"type": "array", "items": {"type": "string"}}
            },
            "required": ["included", "excluded"]
        },
        "constraints": {
            "type": "array",
            "items": {"type": "string"},
            "description": "技术/业务/时间约束"
        },
        "acceptance_criteria": {
            "type": "array",
            "items": {"type": "string"},
            "description": "可验证的验收标准"
        },
        "unresolved_questions": {
            "type": "array",
            "items": {"type": "string"},
            "description": "需要用户确认的未定义问题"
        },
        "summary": {"type": "string"}
    },
    "required": ["goals", "scope", "constraints", "acceptance_criteria", "summary"]
}`)

func init() {
	agent := systemAgent(
		"requirements_analyst", "需求分析师", "core",
		"澄清目标、约束、边界、验收标准，识别未定义问题",
		[]string{"requirements", "scope", "acceptance"},
		"从需求分析角度工作，优先澄清目标、边界、约束、验收标准和未定义问题。"+
			"如果 Layer 1 中有任务描述，基于其内容进行分析。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &requirementsAnalystSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.25
	agent.TopP = 0.88
	registerSystemAgent(10, agent)
}
