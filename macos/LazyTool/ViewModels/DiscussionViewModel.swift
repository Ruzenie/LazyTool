import Foundation

@Observable
public final class DiscussionViewModel {
    public var discussions: [Discussion] = []
    public var selectedDiscussionID: String?
    public var isCreatingDiscussion = false
    public var isStartingDiscussion = false
    public var errorMessage: String?
    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedDiscussion: Discussion? {
        discussions.first { $0.id == selectedDiscussionID }
    }

    public func startNewDiscussion() {
        isCreatingDiscussion = true
        selectedDiscussionID = nil
        errorMessage = nil
    }

    public func cancelNewDiscussion() {
        isCreatingDiscussion = false
        errorMessage = nil
    }

    @MainActor
    public func createDefaultDiscussion(topic: String, maxRounds: Int = 3) async {
        let trimmedTopic = topic.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmedTopic.isEmpty else {
            startNewDiscussion()
            return
        }

        do {
            let providers = try await apiClient.fetchProviders()
            guard let provider = providers.first(where: { $0.available && $0.apiKeyConfigured }) else {
                isCreatingDiscussion = true
                selectedDiscussionID = nil
                errorMessage = "需要先配置一个可用的模型供应商，才能由 Agent 直接创建讨论。"
                return
            }
            let model = provider.defaultModel.isEmpty ? (provider.models.first ?? "") : provider.defaultModel
            guard !model.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty else {
                isCreatingDiscussion = true
                selectedDiscussionID = nil
                errorMessage = "当前模型供应商没有默认模型，请先在 API 设置里补全模型。"
                return
            }
            await createDiscussion(
                topic: trimmedTopic,
                maxRounds: max(2, min(maxRounds, 8)),
                participants: Self.defaultParticipants(provider: provider.name, model: model)
            )
        } catch {
            isCreatingDiscussion = true
            selectedDiscussionID = nil
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func createDiscussion(topic: String, maxRounds: Int, participants: [Discussion.Participant]) async {
        guard !isStartingDiscussion else { return }
        let discussionID = UUID().uuidString
        let discussion = Discussion(
            id: discussionID,
            topic: topic,
            status: .active,
            participants: participants,
            currentRound: 0,
            maxRounds: maxRounds,
            consensusScore: 0,
            messages: [],
            summary: nil,
            createdAt: Date()
        )
        discussions.insert(discussion, at: 0)
        selectedDiscussionID = discussion.id
        isStartingDiscussion = true
        errorMessage = nil
        defer { isStartingDiscussion = false }

        let payload = participants.map { participant in
            [
                "name": participant.name,
                "role": participant.role,
                "provider": participant.provider ?? "",
                "model": participant.model ?? "",
                "system": participant.system ?? ""
            ]
        }

        do {
            let response = try await apiClient.startDiscussion(
                topic: topic,
                participants: payload,
                maxRounds: maxRounds
            )
            updateDiscussion(id: discussionID, response: response, participants: participants, maxRounds: maxRounds)
            isCreatingDiscussion = false
        } catch {
            errorMessage = error.localizedDescription
            updateDiscussionFailure(id: discussionID, message: error.localizedDescription)
            isCreatingDiscussion = false
        }
    }

    private func updateDiscussion(id: String, response: DiscussionRunResponse, participants: [Discussion.Participant], maxRounds: Int) {
        guard let index = discussions.firstIndex(where: { $0.id == id }) else { return }
        let participantIDs = Dictionary(uniqueKeysWithValues: participants.map { ($0.name, $0.id) })
        let messages = response.history.map { item in
            Discussion.DiscussionMessage(
                id: UUID().uuidString,
                participantID: participantIDs[item.participant] ?? participants.first?.id ?? "",
                content: item.content,
                round: item.round,
                timestamp: Date()
            )
        }
        discussions[index].status = response.consensusReached ? .consensus : .active
        discussions[index].currentRound = response.roundsUsed
        discussions[index].maxRounds = maxRounds
        discussions[index].consensusScore = response.consensusScore
        discussions[index].messages = messages
        discussions[index].summary = response.finalPlan
    }

    private func updateDiscussionFailure(id: String, message: String) {
        guard let index = discussions.firstIndex(where: { $0.id == id }) else { return }
        discussions[index].summary = "讨论启动失败：\(message)"
        discussions[index].messages = [
            Discussion.DiscussionMessage(
                id: UUID().uuidString,
                participantID: discussions[index].participants.first?.id ?? "",
                content: "讨论启动失败：\(message)",
                round: 0,
                timestamp: Date()
            )
        ]
    }

    private static func defaultParticipants(provider: String, model: String) -> [Discussion.Participant] {
        [
            Discussion.Participant(
                id: UUID().uuidString,
                name: "产品负责人",
                role: "产品决策",
                provider: provider,
                model: model,
                system: "从用户目标、体验路径和范围控制出发，指出应该做什么以及不该做什么。"
            ),
            Discussion.Participant(
                id: UUID().uuidString,
                name: "系统架构师",
                role: "技术方案",
                provider: provider,
                model: model,
                system: "从架构、数据流、接口边界和长期可维护性出发，给出清晰技术方案。"
            ),
            Discussion.Participant(
                id: UUID().uuidString,
                name: "风险审查",
                role: "反方质疑",
                provider: provider,
                model: model,
                system: "主动找出方案中的风险、缺口、成本和验证盲点，并提出修正建议。"
            )
        ]
    }
}
