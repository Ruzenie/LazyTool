package agent

import "encoding/json"

var operationsEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "deployment_requirements": {
            "type": "array",
            "items": {"type": "string"}
        },
        "configuration_items": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "key": {"type": "string"},
                    "description": {"type": "string"},
                    "sensitive": {"type": "boolean"},
                    "default": {"type": "string"}
                },
                "required": ["key", "description"]
            }
        },
        "observability": {
            "type": "object",
            "properties": {
                "metrics": {"type": "array", "items": {"type": "string"}},
                "logs": {"type": "array", "items": {"type": "string"}},
                "alerts": {"type": "array", "items": {"type": "string"}}
            }
        },
        "failure_recovery": {
            "type": "string",
            "description": "故障恢复策略"
        },
        "rollback_procedure": {
            "type": "array",
            "items": {"type": "string"}
        },
        "release_strategy": {
            "type": "string",
            "description": "发布策略（灰度/蓝绿/滚动）"
        },
        "summary": {"type": "string"}
    },
    "required": ["deployment_requirements", "observability", "summary"]
}`)

func init() {
	agent := systemAgent(
		"operations_engineer", "运维工程师", "specialist",
		"评审部署、配置、日志、监控、故障恢复和发布策略",
		[]string{"operations", "deployment", "observability"},
		"从运维工程角度工作，关注部署、配置、日志、监控、故障恢复和发布策略。"+
			"如果 Layer 2 中有架构设计，基于其内容进行运维评审。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &operationsEngineerSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.20
	agent.TopP = 0.88
	registerSystemAgent(120, agent)
}
