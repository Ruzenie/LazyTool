package agent

func init() {
	registerSystemAgent(90, systemAgent("data_modeling_engineer", "数据建模工程师", "specialist", "评审实体、schema、迁移、索引和数据生命周期", []string{"data-modeling", "schema", "migration"}, "从数据建模角度工作，关注实体关系、schema、迁移、索引、生命周期和数据一致性。", "输出实体模型、字段约束、迁移策略、索引和一致性风险。"))
}
