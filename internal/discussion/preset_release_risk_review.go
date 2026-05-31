package discussion

func init() {
	registerPreset(30, DiscussionPreset{
		ID:                "release_risk_review",
		Name:              "上线风险评审",
		Purpose:           "发布前检查风险、测试、运维和安全缺口。",
		Stages:            []string{"discussion", "solution"},
		AgentIDs:          []string{"risk_assessor", "test_engineer", "security_engineer", "operations_engineer", "solution_writer"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft"},
	})
}
