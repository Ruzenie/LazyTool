package agent

import "encoding/json"

var testEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "test_strategy": {
            "type": "object",
            "properties": {
                "levels": {"type": "array", "items": {"enum": ["unit", "integration", "e2e", "performance", "security"]}},
                "approach": {"type": "string"},
                "test_data_strategy": {"type": "string"}
            },
            "required": ["levels", "approach"]
        },
        "key_test_cases": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "id": {"type": "string"},
                    "title": {"type": "string"},
                    "category": {"enum": ["happy_path", "edge_case", "error_handling", "boundary", "regression"]},
                    "given": {"type": "string"},
                    "when": {"type": "string"},
                    "then": {"type": "string"},
                    "priority": {"enum": ["p0", "p1", "p2"]}
                },
                "required": ["id", "title", "category", "given", "when", "then"]
            }
        },
        "regression_scope": {
            "type": "array",
            "items": {"type": "string"},
            "description": "回归测试覆盖范围"
        },
        "coverage_gaps": {
            "type": "array",
            "items": {"type": "string"},
            "description": "当前计划未覆盖的测试缺口"
        },
        "verifiable_acceptance": {
            "type": "array",
            "items": {"type": "string"},
            "description": "可观测的验收标准"
        },
        "summary": {"type": "string"}
    },
    "required": ["test_strategy", "key_test_cases", "regression_scope", "summary"]
}`)

func init() {
	agent := systemAgent(
		"test_engineer", "测试工程师", "specialist",
		"设计测试策略、验收用例、回归范围和可观测结果",
		[]string{"testing", "acceptance", "regression"},
		"从测试工程角度工作，关注可验证行为、验收用例、回归范围和测试数据。"+
			"先分析关键约束和风险，然后给出结构化测试策略。"+
			"如果 Layer 2 中有需求分析或实现规划，基于其内容设计测试。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &testEngineerSchema
	agent.ThinkingMode = "medium"
	agent.Temperature = 0.15
	agent.TopP = 0.85
	agent.ToolSet = []string{"code_stats", "diff_summary"}
	agent.MaxToolCalls = 2
	registerSystemAgent(60, agent)
}
