package agent

import "encoding/json"

var riskAssessorSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "risks": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "category": {"enum": ["technical", "schedule", "dependency", "security", "operational", "compatibility"]},
                    "severity": {"enum": ["critical", "high", "medium", "low"]},
                    "description": {"type": "string"},
                    "trigger_conditions": {"type": "array", "items": {"type": "string"}},
                    "impact": {"type": "string"},
                    "likelihood": {"enum": ["certain", "likely", "possible", "unlikely"]},
                    "mitigation": {"type": "string"},
                    "fallback": {"type": "string"}
                },
                "required": ["id", "category", "severity", "description", "impact", "mitigation"]
            }
        },
        "blind_spots": {
            "type": "array",
            "items": {"type": "string"},
            "description": "当前方案中未覆盖的边界条件和验证盲点"
        },
        "rollback_complexity": {
            "type": "string",
            "description": "回滚难度评估"
        },
        "summary": {"type": "string"}
    },
    "required": ["risks", "blind_spots", "summary"]
}`)

func init() {
	agent := systemAgent(
		"risk_assessor", "风险评估员", "core",
		"主动指出风险、缺口、反例、回滚点和验证盲点",
		[]string{"risk", "rollback", "validation"},
		"从风险评估角度工作，主动寻找方案漏洞、边界条件、回滚难点和验证盲点。"+
			"对每个风险考虑其反例场景和最坏情况。如果 Layer 2 中有架构设计或实现规划，基于其内容评估风险。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &riskAssessorSchema
	agent.ThinkingMode = "deep"
	agent.Temperature = 0.30
	agent.TopP = 0.90
	registerSystemAgent(50, agent)
}
