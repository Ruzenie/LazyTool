import Foundation
import Testing
@testable import LazyToolCore

@Suite("Discussion Command Center Tests")
struct DiscussionCommandCenterTests {
    @Test("snapshot derives command stages from lifecycle")
    func snapshotDerivesStagesFromLifecycle() {
        let active = makeDiscussion(status: .active, consensusScore: 0.2, summary: nil)
        let solution = makeDiscussion(status: .consensus, consensusScore: 0.86, summary: "方案\n1. 梳理边界")
        let dispatched = makeDiscussion(status: .executed, consensusScore: 1, summary: "方案\n1. 下发任务")

        #expect(active.commandSnapshot.currentStage == .discussing)
        #expect(active.commandSnapshot.stages.map(\.state) == [.current, .pending, .pending, .pending])
        #expect(solution.commandSnapshot.currentStage == .solution)
        #expect(solution.commandSnapshot.stages.map(\.state) == [.completed, .current, .pending, .pending])
        #expect(dispatched.commandSnapshot.currentStage == .dispatch)
        #expect(dispatched.commandSnapshot.stages.map(\.state) == [.completed, .completed, .completed, .current])
    }

    @Test("snapshot normalizes consensus scores and round labels")
    func snapshotNormalizesConsensusScoresAndRoundLabels() {
        let preparing = makeDiscussion(
            status: .active,
            currentRound: 0,
            maxRounds: 4,
            consensusScore: 91,
            messages: [],
            summary: nil
        )
        let streaming = makeDiscussion(status: .active, currentRound: 2, maxRounds: 4, consensusScore: 0.45, summary: nil)

        #expect(preparing.commandSnapshot.normalizedConsensusScore == 0.91)
        #expect(preparing.commandSnapshot.roundLabel == "准备讨论")
        #expect(preparing.commandSnapshot.progressLabel == "讨论中")
        #expect(streaming.commandSnapshot.roundLabel == "第 2/4 轮")
        #expect(streaming.commandSnapshot.progressLabel == "输出中")
    }

    @Test("snapshot extracts plan steps from summary")
    func snapshotExtractsPlanStepsFromSummary() {
        let discussion = makeDiscussion(
            status: .consensus,
            summary: """
            推荐方案
            1. 建立系统 Agent 目录
            - 改造讨论室为方案指挥台
            * 保留人工确认后再下发
            """
        )

        #expect(discussion.commandSnapshot.planSteps == [
            "建立系统 Agent 目录",
            "改造讨论室为方案指挥台",
            "保留人工确认后再下发"
        ])
    }

    @Test("snapshot exposes generated artifact drafts")
    func snapshotExposesGeneratedArtifactDrafts() {
        let discussion = makeDiscussion(
            status: .consensus,
            summary: "方案",
            solutionDraft: "方案草案",
            planDraft: "1. 拆分任务",
            dispatchDraft: "任务单草案"
        )

        #expect(discussion.commandSnapshot.solutionDraft == "方案草案")
        #expect(discussion.commandSnapshot.planDraft == "1. 拆分任务")
        #expect(discussion.commandSnapshot.dispatchDraft == "任务单草案")
    }

    @Test("snapshot advances stages when artifact drafts exist")
    func snapshotAdvancesStagesWhenArtifactDraftsExist() {
        let planned = makeDiscussion(status: .consensus, summary: "方案", planDraft: "计划")
        let plannedFromDraft = makeDiscussion(status: .active, summary: nil, solutionDraft: "方案草案", planDraft: "计划")
        let dispatchReady = makeDiscussion(status: .consensus, summary: "方案", planDraft: "计划", dispatchDraft: "任务单")
        let dispatchReadyFromDrafts = makeDiscussion(status: .active, summary: nil, solutionDraft: "方案草案", planDraft: "计划", dispatchDraft: "任务单")
        let dispatchOnly = makeDiscussion(status: .active, summary: nil, dispatchDraft: "任务单")

        #expect(planned.commandSnapshot.currentStage == .plan)
        #expect(planned.commandSnapshot.stages.map(\.state) == [.completed, .completed, .current, .pending])
        #expect(plannedFromDraft.commandSnapshot.currentStage == .plan)
        #expect(dispatchReady.commandSnapshot.currentStage == .dispatch)
        #expect(dispatchReady.commandSnapshot.stages.map(\.state) == [.completed, .completed, .completed, .current])
        #expect(dispatchReadyFromDrafts.commandSnapshot.currentStage == .dispatch)
        #expect(dispatchOnly.commandSnapshot.currentStage == .discussing)
        #expect(dispatchOnly.commandSnapshot.stages.map(\.state) == [.current, .pending, .pending, .pending])
    }

    @Test("snapshot identifies human discussion messages")
    func snapshotIdentifiesHumanDiscussionMessages() {
        let message = Discussion.DiscussionMessage(
            id: "human-1",
            participantID: Discussion.humanParticipantID,
            content: "我倾向先做方案指挥台",
            round: 2,
            timestamp: Date()
        )

        #expect(message.isHumanInput)
    }

    @Test("dispatch draft builds executor prompt from discussion artifacts")
    func dispatchDraftBuildsExecutorPromptFromDiscussionArtifacts() {
        let discussion = makeDiscussion(
            status: .consensus,
            summary: "最终共识",
            solutionDraft: "方案草案",
            planDraft: "1. 先改模型\n2. 再改 UI",
            dispatchDraft: "执行任务单"
        )

        let draft = DiscussionDispatchDraft(discussion: discussion, workdir: " /tmp/project ")

        #expect(draft.isReady)
        #expect(draft.trimmedWorkdir == "/tmp/project")
        #expect(draft.prompt.contains("讨论主题：\n讨论室优化"))
        #expect(draft.prompt.contains("最终共识：\n最终共识"))
        #expect(draft.prompt.contains("方案草案：\n方案草案"))
        #expect(draft.prompt.contains("拆分计划：\n1. 先改模型\n2. 再改 UI"))
        #expect(draft.prompt.contains("下发任务单：\n执行任务单"))
    }

    @Test("dispatch draft can use plan when dispatch artifact is missing")
    func dispatchDraftCanUsePlanWhenDispatchArtifactIsMissing() {
        let discussion = makeDiscussion(
            status: .consensus,
            summary: nil,
            solutionDraft: nil,
            planDraft: "实现显式启动按钮",
            dispatchDraft: nil
        )

        let draft = DiscussionDispatchDraft(discussion: discussion)

        #expect(draft.isReady)
        #expect(draft.prompt.contains("拆分计划：\n实现显式启动按钮"))
        #expect(!draft.prompt.contains("下发任务单："))
    }

    @Test("dispatch draft is not ready without artifacts")
    func dispatchDraftIsNotReadyWithoutArtifacts() {
        let discussion = makeDiscussion(
            status: .active,
            messages: [],
            summary: nil,
            solutionDraft: nil,
            planDraft: nil,
            dispatchDraft: nil
        )

        let draft = DiscussionDispatchDraft(discussion: discussion)

        #expect(!draft.isReady)
        #expect(draft.prompt.isEmpty)
    }

    private func makeDiscussion(
        status: Discussion.DiscussionStatus,
        currentRound: Int = 1,
        maxRounds: Int = 3,
        consensusScore: Double = 0.75,
        messages: [Discussion.DiscussionMessage]? = nil,
        summary: String?,
        solutionDraft: String? = nil,
        planDraft: String? = nil,
        dispatchDraft: String? = nil
    ) -> Discussion {
        Discussion(
            id: UUID().uuidString,
            topic: "讨论室优化",
            status: status,
            participants: [
                Discussion.Participant(id: "requirements", name: "需求分析师", role: "澄清目标"),
                Discussion.Participant(id: "architect", name: "架构工程师", role: "设计方案")
            ],
            currentRound: currentRound,
            maxRounds: maxRounds,
            consensusScore: consensusScore,
            messages: messages ?? [
                Discussion.DiscussionMessage(
                    id: UUID().uuidString,
                    participantID: "requirements",
                    content: "需要先确定方案边界？",
                    round: currentRound,
                    timestamp: Date()
                )
            ],
            summary: summary,
            solutionDraft: solutionDraft,
            planDraft: planDraft,
            dispatchDraft: dispatchDraft,
            createdAt: Date()
        )
    }
}
