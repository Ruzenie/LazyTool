package agent

import "encoding/json"

var planDecomposerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "milestones": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "title": {"type": "string"},
                    "goal": {"type": "string"},
                    "depends_on": {"type": "array", "items": {"type": "string"}},
                    "verification": {"type": "string"}
                },
                "required": ["id", "title", "goal"]
            }
        },
        "tasks": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "milestone_id": {"type": "string"},
                    "title": {"type": "string"},
                    "description": {"type": "string"},
                    "estimated_hours": {"type": "integer"},
                    "depends_on": {"type": "array", "items": {"type": "string"}},
                    "affected_modules": {"type": "array", "items": {"type": "string"}},
                    "assignee_hint": {"type": "string"}
                },
                "required": ["id", "milestone_id", "title", "description"]
            }
        },
        "dependency_graph": {
            "type": "string",
            "description": "任务依赖关系描述"
        },
        "test_strategy": {
            "type": "array",
            "items": {"type": "string"}
        },
        "rollback_points": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["milestones", "tasks", "summary"]
}`)

func init() {
	agent := systemAgent(
		"plan_decomposer", "计划拆解员", "execution",
		"把方案拆成里程碑、任务、依赖、测试和回滚点",
		[]string{"plan", "tasks", "milestones"},
		"从计划拆解角度工作，把方案拆成里程碑、任务、依赖、测试策略和回滚点。"+
			"如果 Layer 2 中有风险报告或架构设计，基于其内容平衡风险与可执行性。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &planDecomposerSchema
	agent.ThinkingMode = "light"
	agent.Temperature = 0.20
	agent.TopP = 0.88
	registerSystemAgent(140, agent)
}
