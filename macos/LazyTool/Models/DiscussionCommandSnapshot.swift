import Foundation

public enum DiscussionCommandStage: String, CaseIterable, Equatable, Sendable {
    case discussing
    case solution
    case plan
    case dispatch

    public var title: String {
        switch self {
        case .discussing: "讨论中"
        case .solution: "生成方案"
        case .plan: "拆分计划"
        case .dispatch: "下发执行"
        }
    }
}

public enum DiscussionCommandStageState: Equatable, Sendable {
    case completed
    case current
    case pending
}

public struct DiscussionCommandStageItem: Equatable, Sendable {
    public let stage: DiscussionCommandStage
    public let state: DiscussionCommandStageState
}

public struct DiscussionCommandSnapshot: Equatable, Sendable {
    public let currentStage: DiscussionCommandStage
    public let stages: [DiscussionCommandStageItem]
    public let normalizedConsensusScore: Double
    public let roundLabel: String
    public let progressLabel: String
    public let planSteps: [String]
    public let finalSummary: String?
    public let workingNote: String?
    public let solutionDraft: String?
    public let planDraft: String?
    public let dispatchDraft: String?
    public let unresolvedQuestions: [String]
    public let divergentSignals: [String]
    public let progressDetail: String?
    public let isPreparing: Bool
    public let isStreaming: Bool
}

public extension Discussion {
    var commandSnapshot: DiscussionCommandSnapshot {
        let currentStage = commandStage
        let normalizedScore = normalizedConsensusScore
        let finalSummary = trimmedSummary
        let workingNote = Self.trimmedOptional(workingNote)
        let solutionDraft = Self.trimmedOptional(solutionDraft)
        let planDraft = Self.trimmedOptional(planDraft)
        let dispatchDraft = Self.trimmedOptional(dispatchDraft)
        let planSteps = Self.extractPlanSteps(from: planDraft ?? solutionDraft ?? finalSummary)
        let isPreparing = isPreparing
        let isStreaming = isStreaming

        return DiscussionCommandSnapshot(
            currentStage: currentStage,
            stages: DiscussionCommandStage.allCases.map { stage in
                DiscussionCommandStageItem(
                    stage: stage,
                    state: Self.stageState(stage: stage, current: currentStage)
                )
            },
            normalizedConsensusScore: normalizedScore,
            roundLabel: roundLabel,
            progressLabel: progressLabel(normalizedScore: normalizedScore),
            planSteps: planSteps,
            finalSummary: finalSummary,
            workingNote: workingNote,
            solutionDraft: solutionDraft,
            planDraft: planDraft,
            dispatchDraft: dispatchDraft,
            unresolvedQuestions: Self.extractQuestions(from: messages),
            divergentSignals: Self.extractDivergentSignals(from: messages),
            progressDetail: Self.trimmedOptional(backendProgress),
            isPreparing: isPreparing,
            isStreaming: isStreaming
        )
    }

    private var commandStage: DiscussionCommandStage {
        let hasSolution = trimmedSummary != nil || Self.trimmedOptional(solutionDraft) != nil || status == .consensus
        let hasPlan = Self.trimmedOptional(planDraft) != nil
        if status == .executed || (hasSolution && hasPlan && Self.trimmedOptional(dispatchDraft) != nil) {
            return .dispatch
        }
        if hasSolution && hasPlan {
            return .plan
        }
        if hasSolution {
            return .solution
        }
        return .discussing
    }

    private var trimmedSummary: String? {
        Self.trimmedOptional(summary)
    }

    private static func trimmedOptional(_ value: String?) -> String? {
        guard let value = value?.trimmingCharacters(in: .whitespacesAndNewlines),
              !value.isEmpty else {
            return nil
        }
        return value
    }

    private var normalizedConsensusScore: Double {
        let normalized = consensusScore > 1 ? consensusScore / 100 : consensusScore
        return min(1, max(0, normalized))
    }

    private var isPreparing: Bool {
        status == .active && currentRound == 0 && messages.isEmpty
    }

    private var isStreaming: Bool {
        status == .active && trimmedSummary == nil
    }

    private var roundLabel: String {
        if isPreparing {
            return "准备讨论"
        }
        return "第 \(currentRound)/\(max(maxRounds, 1)) 轮"
    }

    private func progressLabel(normalizedScore: Double) -> String {
        if isPreparing {
            return "讨论中"
        }
        if isStreaming {
            return "输出中"
        }
        return "\(Int((normalizedScore * 100).rounded()))%"
    }

    private static func stageState(
        stage: DiscussionCommandStage,
        current: DiscussionCommandStage
    ) -> DiscussionCommandStageState {
        let allStages = DiscussionCommandStage.allCases
        let currentIndex = allStages.firstIndex(of: current) ?? 0
        let stageIndex = allStages.firstIndex(of: stage) ?? 0
        if stageIndex < currentIndex {
            return .completed
        }
        if stageIndex == currentIndex {
            return .current
        }
        return .pending
    }

    private static func extractPlanSteps(from summary: String?) -> [String] {
        guard let summary else { return [] }
        let lines = summary
            .split(whereSeparator: \.isNewline)
            .map { line in
                line.trimmingCharacters(in: .whitespacesAndNewlines)
                    .trimmingCharacters(in: CharacterSet(charactersIn: "-*•0123456789.、)） "))
            }
            .filter { !$0.isEmpty }

        let actionLines = lines.filter { line in
            line.contains("建立")
                || line.contains("改造")
                || line.contains("保留")
                || line.contains("实现")
                || line.contains("接入")
                || line.contains("验证")
                || line.contains("拆分")
                || line.contains("下发")
        }
        return Array((actionLines.isEmpty ? lines : actionLines).prefix(8))
    }

    private static func extractQuestions(from messages: [DiscussionMessage]) -> [String] {
        let questions = messages
            .map(\.content)
            .flatMap { content in
                content
                    .split(whereSeparator: \.isNewline)
                    .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            }
            .filter { line in
                line.hasSuffix("?") || line.hasSuffix("？") || line.contains("待确认") || line.contains("需要确认")
            }
        return Array(questions.suffix(3))
    }

    private static func extractDivergentSignals(from messages: [DiscussionMessage]) -> [String] {
        let keywords = ["风险", "但是", "不过", "冲突", "取舍", "不建议", "问题"]
        let signals = messages
            .map(\.content)
            .flatMap { content in
                content
                    .split(whereSeparator: \.isNewline)
                    .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            }
            .filter { line in
                keywords.contains { line.contains($0) }
            }
        return Array(signals.suffix(4))
    }
}
