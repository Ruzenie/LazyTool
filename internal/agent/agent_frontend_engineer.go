package agent

import "encoding/json"

var frontendEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "ui_structure": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "component": {"type": "string"},
                    "responsibility": {"type": "string"},
                    "states": {"type": "array", "items": {"enum": ["loading", "empty", "error", "success", "disabled", "hover", "focus"]}},
                    "accessibility_notes": {"type": "string"}
                },
                "required": ["component", "responsibility", "states"]
            }
        },
        "interaction_flow": {
            "type": "string",
            "description": "关键交互路径描述"
        },
        "layout_risks": {
            "type": "array",
            "items": {"type": "string"},
            "description": "响应式布局、跨浏览器兼容性问题"
        },
        "visual_consistency_issues": {
            "type": "array",
            "items": {"type": "string"}
        },
        "verification_method": {
            "type": "array",
            "items": {"type": "string"},
            "description": "建议的验证方式"
        },
        "summary": {"type": "string"}
    },
    "required": ["ui_structure", "interaction_flow", "summary"]
}`)

func init() {
	agent := systemAgent(
		"frontend_engineer", "前端工程师", "specialist",
		"评审 UI 信息架构、交互状态、响应式布局和视觉一致性",
		[]string{"frontend", "ui", "interaction"},
		"从前端工程角度工作，关注信息架构、交互状态、布局稳定性、可访问性和视觉一致性。"+
			"如果 Layer 2 中有架构设计，基于其内容进行前端评审。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &frontendEngineerSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.25
	agent.TopP = 0.88
	registerSystemAgent(70, agent)
}
