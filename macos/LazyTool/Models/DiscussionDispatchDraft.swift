import Foundation

public struct DiscussionDispatchDraft: Equatable, Sendable {
    public let prompt: String
    public let trimmedWorkdir: String

    public init(discussion: Discussion, workdir: String = "") {
        self.trimmedWorkdir = workdir.trimmingCharacters(in: .whitespacesAndNewlines)

        let summary = Self.trimmedOptional(discussion.summary)
        let solutionDraft = Self.trimmedOptional(discussion.solutionDraft)
        let planDraft = Self.trimmedOptional(discussion.planDraft)
        let dispatchDraft = Self.trimmedOptional(discussion.dispatchDraft)

        guard summary != nil || solutionDraft != nil || planDraft != nil || dispatchDraft != nil else {
            self.prompt = ""
            return
        }

        var sections: [(String, String)] = [
            ("讨论主题", discussion.topic)
        ]
        if !trimmedWorkdir.isEmpty {
            sections.append(("建议工作目录", trimmedWorkdir))
        }
        if let summary {
            sections.append(("最终共识", summary))
        }
        if let solutionDraft {
            sections.append(("方案草案", solutionDraft))
        }
        if let planDraft {
            sections.append(("拆分计划", planDraft))
        }
        if let dispatchDraft {
            sections.append(("下发任务单", dispatchDraft))
        }

        self.prompt = """
        你将根据讨论室已经确认的方案产物执行任务。请先复述你的执行理解和风险点，再开始修改或运行命令；涉及破坏性操作、提交、推送或外部系统变更时必须先请求用户确认。

        \(sections.map { "\($0.0)：\n\($0.1)" }.joined(separator: "\n\n"))
        """
    }

    public var isReady: Bool {
        !prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private static func trimmedOptional(_ value: String?) -> String? {
        guard let trimmed = value?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else {
            return nil
        }
        return trimmed
    }
}
