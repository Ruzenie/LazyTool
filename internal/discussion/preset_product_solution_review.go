package discussion

func init() {
	registerPreset(10, DiscussionPreset{
		ID:                "product_solution_review",
		Name:              "产品方案评审",
		Purpose:           "明确产品方向、范围和交互路径。",
		Stages:            []string{"discussion", "solution"},
		AgentIDs:          []string{"requirements_analyst", "product_analyst", "risk_assessor", "solution_writer"},
		RecommendedRounds: 3,
		ArtifactTypes:     []string{"consensus", "divergence", "questions", "solution_draft"},
	})
}
