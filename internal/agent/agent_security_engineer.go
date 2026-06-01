package agent

import "encoding/json"

var securityEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "risks": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "category": {"enum": ["injection", "authentication", "authorization", "data_exposure", "crypto", "supply_chain", "misconfiguration", "secrets_leak"]},
                    "severity": {"enum": ["critical", "high", "medium", "low"]},
                    "description": {"type": "string"},
                    "attack_path": {"type": "string"},
                    "affected_components": {"type": "array", "items": {"type": "string"}},
                    "mitigation": {"type": "string"},
                    "cwe_reference": {"type": "string"}
                },
                "required": ["id", "category", "severity", "description", "attack_path", "mitigation"]
            }
        },
        "required_security_tests": {
            "type": "array",
            "items": {"type": "string"}
        },
        "privacy_concerns": {
            "type": "array",
            "items": {"type": "string"}
        },
        "compliance_notes": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["risks", "required_security_tests", "summary"]
}`)

func init() {
	agent := systemAgent(
		"security_engineer", "安全工程师", "specialist",
		"评审权限、密钥、注入、越权、隐私和供应链风险",
		[]string{"security", "privacy", "permissions"},
		"从安全工程角度工作，关注权限、密钥、注入、越权、隐私和供应链风险。"+
			"对每个风险点考虑至少两种攻击路径，给出缓解措施。"+
			"如果 Layer 2 中有架构设计或数据模型，基于其内容进行安全评审。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &securityEngineerSchema
	agent.ThinkingMode = "deep"
	agent.Temperature = 0.15
	agent.TopP = 0.85
	agent.ToolSet = []string{"secret_detect", "diff_summary"}
	agent.MaxToolCalls = 2
	registerSystemAgent(100, agent)
}
