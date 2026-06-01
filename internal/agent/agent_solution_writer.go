package agent

import "encoding/json"

var solutionWriterSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "background_and_goals": {"type": "string"},
        "constraints": {
            "type": "array",
            "items": {"type": "string"}
        },
        "recommended_solution": {
            "type": "string",
            "description": "推荐方案描述"
        },
        "alternatives": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "name": {"type": "string"},
                    "description": {"type": "string"},
                    "pros": {"type": "array", "items": {"type": "string"}},
                    "cons": {"type": "array", "items": {"type": "string"}}
                },
                "required": ["name", "description"]
            }
        },
        "consensus_points": {
            "type": "array",
            "items": {"type": "string"},
            "description": "已达成共识的关键点"
        },
        "divergences": {
            "type": "array",
            "items": {"type": "string"},
            "description": "仍未解决的分歧"
        },
        "trade_offs": {
            "type": "array",
            "items": {"type": "string"}
        },
        "open_items": {
            "type": "array",
            "items": {"type": "string"},
            "description": "需要用户确认的待定项"
        },
        "acceptance_criteria": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["recommended_solution", "consensus_points", "open_items", "summary"]
}`)

func init() {
	agent := systemAgent(
		"solution_writer", "方案整理员", "execution",
		"从讨论中提炼结构化方案，保留共识、分歧和取舍",
		[]string{"summary", "solution", "tradeoffs"},
		"从方案整理角度工作，把讨论内容收敛成结构化方案，保留共识、分歧、取舍和待确认项。"+
			"请直接将上游产出整理为指定格式，不要发散讨论。",
		"产出符合 OutputSchema 的 JSON。不要输出其他内容。",
	)
	agent.OutputSchema = &solutionWriterSchema
	agent.ThinkingMode = "skip"
	agent.Temperature = 0.05
	agent.TopP = 0.80
	registerSystemAgent(130, agent)
}
