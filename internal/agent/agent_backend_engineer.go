package agent

import "encoding/json"

var backendEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "api_design": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "endpoint": {"type": "string"},
                    "method": {"enum": ["GET", "POST", "PUT", "DELETE", "PATCH"]},
                    "request": {"type": "string"},
                    "response": {"type": "string"},
                    "error_responses": {"type": "array", "items": {"type": "string"}}
                },
                "required": ["endpoint", "method"]
            }
        },
        "service_boundaries": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "service": {"type": "string"},
                    "responsibility": {"type": "string"},
                    "depends_on": {"type": "array", "items": {"type": "string"}}
                },
                "required": ["service", "responsibility"]
            }
        },
        "error_handling": {
            "type": "string",
            "description": "错误处理策略"
        },
        "concurrency_notes": {
            "type": "array",
            "items": {"type": "string"},
            "description": "并发控制相关注意事项"
        },
        "compatibility_requirements": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["api_design", "error_handling", "summary"]
}`)

func init() {
	agent := systemAgent(
		"backend_engineer", "后端工程师", "specialist",
		"评审 API、服务边界、错误处理、并发和兼容性",
		[]string{"backend", "api", "concurrency"},
		"从后端工程角度工作，关注 API 契约、服务边界、错误处理、并发控制和兼容性。"+
			"如果 Layer 2 中有架构设计或数据模型，基于其内容进行后端评审。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &backendEngineerSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.20
	agent.TopP = 0.88
	registerSystemAgent(80, agent)
}
