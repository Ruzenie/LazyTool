package discussion

func init() {
	registerPreset(20, DiscussionPreset{
		ID:                "technical_architecture",
		Name:              "技术架构方案",
		Purpose:           "评审新功能架构、模块边界和接口设计。",
		Stages:            []string{"discussion", "solution", "plan"},
		AgentIDs:          []string{"requirements_analyst", "architecture_engineer", "backend_engineer", "risk_assessor", "test_engineer", "solution_writer"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft", "plan_draft"},
	})
}
