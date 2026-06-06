package agent

import "encoding/json"

var taskDispatcherSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "tasks": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "title": {"type": "string"},
                    "goal": {"type": "string"},
                    "input_context": {"type": "string"},
                    "suggested_executor": {"type": "string"},
                    "verification_command": {"type": "string"},
                    "risk_notes": {"type": "string"},
                    "priority": {"enum": ["p0", "p1", "p2"]}
                },
                "required": ["id", "title", "goal", "verification_command"]
            }
        },
        "execution_order": {
            "type": "array",
            "items": {"type": "string"},
            "description": "建议执行 order（task id 列表）"
        },
        "parallel_groups": {
            "type": "array",
            "items": {
                "type": "array",
                "items": {"type": "string"}
            },
            "description": "可并行执行的任务组"
        },
        "summary": {"type": "string"}
    },
    "required": ["tasks", "execution_order", "summary"]
}`)

func init() {
	agent := systemAgent(
		"task_dispatcher", "任务调度员", "execution",
		"把计划整理成可派发任务单或命令草案，不直接执行",
		[]string{"dispatch", "tasking", "commands"},
		"从任务调度角度工作，把计划整理成可确认任务单或命令草案，但不得直接执行。"+
			"请直接将上游产出整理为指定格式，不要发散讨论。",
		"产出符合 OutputSchema 的 JSON。不要输出其他内容。",
	)
	agent.OutputSchema = &taskDispatcherSchema
	agent.ThinkingMode = "skip"
	agent.Temperature = 0.05
	agent.TopP = 0.80
	registerSystemAgent(150, agent)
}
