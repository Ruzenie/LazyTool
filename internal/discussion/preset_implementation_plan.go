package discussion

func init() {
	registerPreset(40, DiscussionPreset{
		ID:                "implementation_plan",
		Name:              "实现计划拆解",
		Purpose:           "把已有方案拆成可执行开发计划。",
		Stages:            []string{"discussion", "plan"},
		AgentIDs:          []string{"architecture_engineer", "implementation_planner", "test_engineer", "plan_decomposer"},
		RecommendedRounds: 2,
		ArtifactTypes:     []string{"questions", "plan_draft"},
	})
}
