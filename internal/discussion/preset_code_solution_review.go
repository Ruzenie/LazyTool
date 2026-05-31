package discussion

func init() {
	registerPreset(50, DiscussionPreset{
		ID:                "code_solution_review",
		Name:              "代码方案 Review",
		Purpose:           "审查实现前后的代码方案风险和测试缺口。",
		Stages:            []string{"discussion", "solution"},
		AgentIDs:          []string{"architecture_engineer", "code_reviewer", "security_engineer", "test_engineer", "risk_assessor"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft"},
	})
}
