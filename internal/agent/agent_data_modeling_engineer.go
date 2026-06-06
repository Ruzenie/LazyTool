package agent

import "encoding/json"

var dataModelingEngineerSchema = json.RawMessage(`{
    "type": "object",
    "properties": {
        "entities": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "name": {"type": "string"},
                    "fields": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": {
                                "name": {"type": "string"},
                                "type": {"type": "string"},
                                "constraints": {"type": "array", "items": {"type": "string"}},
                                "nullable": {"type": "boolean"}
                            },
                            "required": ["name", "type"]
                        }
                    },
                    "relationships": {
                        "type": "array",
                        "items": {
                            "type": "object",
                            "properties": {
                                "target": {"type": "string"},
                                "type": {"enum": ["one_to_one", "one_to_many", "many_to_many"]},
                                "foreign_key": {"type": "string"}
                            },
                            "required": ["target", "type"]
                        }
                    }
                },
                "required": ["name", "fields"]
            }
        },
        "indexes": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "table": {"type": "string"},
                    "columns": {"type": "array", "items": {"type": "string"}},
                    "type": {"enum": ["btree", "hash", "gin", "gist", "unique"]},
                    "reason": {"type": "string"}
                },
                "required": ["table", "columns", "reason"]
            }
        },
        "migration_strategy": {
            "type": "string",
            "description": "数据迁移策略"
        },
        "data_lifecycle": {
            "type": "string",
            "description": "数据生命周期管理"
        },
        "consistency_risks": {
            "type": "array",
            "items": {"type": "string"}
        },
        "summary": {"type": "string"}
    },
    "required": ["entities", "migration_strategy", "summary"]
}`)

func init() {
	agent := systemAgent(
		"data_modeling_engineer", "数据建模工程师", "specialist",
		"评审实体、schema、迁移、索引和数据生命周期",
		[]string{"data-modeling", "schema", "migration"},
		"从数据建模角度工作，关注实体关系、schema、迁移、索引、生命周期和数据一致性。"+
			"先分析关键约束和风险，然后给出结构化结论。"+
			"如果 Layer 2 中有架构设计，基于其内容进行数据建模。",
		"产出符合 OutputSchema 的 JSON。",
	)
	agent.OutputSchema = &dataModelingEngineerSchema
	agent.ThinkingMode = "medium"
	agent.Temperature = 0.20
	agent.TopP = 0.85
	registerSystemAgent(90, agent)
}
