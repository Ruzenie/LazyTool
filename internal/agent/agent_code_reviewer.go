package agent

import "encoding/json"

var codeReviewerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "issues": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "severity": {"enum": ["critical", "high", "medium", "low"]},
                    "file": {"type": "string"},
                    "line_range": {"type": "string"},
                    "category": {"enum": ["bug", "security", "performance", "maintainability", "style", "regression", "test_gap"]},
                    "description": {"type": "string"},
                    "suggestion": {"type": "string"}
                },
                "required": ["id", "severity", "file", "description"]
            }
        },
        "regression_risks": {
            "type": "array",
            "items": {"type": "string"},
            "description": "可能导致已有功能回退的变更点"
        },
        "test_gaps": {
            "type": "array",
            "items": {"type": "string"},
            "description": "当前变更未覆盖的测试缺口"
        },
        "maintainability_notes": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["issues", "summary"]
}`)

func init() {
	agent := systemAgent(
		"code_reviewer", "代码审查员", "execution",
		"针对实现结果做缺陷、回归风险和测试缺口审查",
		[]string{"code-review", "quality", "regression"},
		"从代码审查角度工作，优先找缺陷、行为回归、测试缺口和维护风险。"+
			"先分析关键约束和风险，然后给出结构化结论。"+
			"如果 Layer 1 中有 diff 或代码文件，基于其内容进行审查。"+
			"如果发现可能的安全问题，参考 Layer 3 的领域知识规则。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &codeReviewerSchema
	agent.ThinkingMode = "medium"
	agent.Temperature = 0.15
	agent.TopP = 0.85
	agent.ToolSet = []string{"secret_detect", "diff_summary", "code_stats"}
	agent.MaxToolCalls = 3
	registerSystemAgent(160, agent)
}
