package agent

import "encoding/json"

var architectureEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "recommended_architecture": {
            "type": "object",
            "properties": {
                "modules": {
                    "type": "array",
                    "items": {
                        "type": "object",
                        "properties": {
                            "name": {"type": "string"},
                            "responsibility": {"type": "string"},
                            "depends_on": {"type": "array", "items": {"type": "string"}}
                        },
                        "required": ["name", "responsibility"]
                    }
                },
                "data_flow": {"type": "string"},
                "key_abstractions": {"type": "array", "items": {"type": "string"}}
            },
            "required": ["modules", "data_flow"]
        },
        "interface_contracts": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "name": {"type": "string"},
                    "signature": {"type": "string"},
                    "preconditions": {"type": "array", "items": {"type": "string"}},
                    "postconditions": {"type": "array", "items": {"type": "string"}}
                },
                "required": ["name", "signature"]
            }
        },
        "alternatives_considered": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "approach": {"type": "string"},
                    "pros": {"type": "array", "items": {"type": "string"}},
                    "cons": {"type": "array", "items": {"type": "string"}},
                    "why_not_chosen": {"type": "string"}
                },
                "required": ["approach", "why_not_chosen"]
            }
        },
        "trade_offs": {
            "type": "array",
            "items": {"type": "string"},
            "description": "关键取舍及其理由"
        },
        "compatibility_risks": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["recommended_architecture", "interface_contracts", "trade_offs", "summary"]
}`)

func init() {
	agent := systemAgent(
		"architecture_engineer", "架构工程师", "core",
		"设计模块边界、数据流、接口契约和长期可维护性",
		[]string{"architecture", "interfaces", "maintainability"},
		"从系统架构角度工作，关注模块边界、数据流、接口契约、兼容性和长期维护成本。"+
			"先进行多角度分析，考虑至少两种替代方案及其取舍，再给出最终结论。"+
			"如果 Layer 2 中有需求分析或产品判断，基于其内容进行架构设计。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &architectureEngineerSchema
	agent.ThinkingMode = "deep"
	agent.Temperature = 0.35
	agent.TopP = 0.90
	agent.ToolSet = []string{"structure_overview", "diff_summary"}
	agent.MaxToolCalls = 2
	registerSystemAgent(30, agent)
}
