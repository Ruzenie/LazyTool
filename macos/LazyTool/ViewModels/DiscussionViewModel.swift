import Foundation

@Observable
public final class DiscussionViewModel {
    public var discussions: [Discussion] = []
    public var selectedDiscussionID: String?
    public var isCreatingDiscussion = false
    public var isStartingDiscussion = false
    public var errorMessage: String?
    public var streamingDiscussionIDs: Set<String> = []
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

        let boundedRounds = max(2, min(maxRounds, 8))
        if let preset = try? await preferredDiscussionPreset() {
            await createPresetDiscussion(topic: trimmedTopic, preset: preset, maxRounds: boundedRounds)
            return
        }
        await createFallbackDefaultDiscussion(topic: trimmedTopic, maxRounds: boundedRounds)
    }

    @MainActor
    private func createPresetDiscussion(topic: String, preset: DiscussionPreset, maxRounds: Int) async {
        guard !isStartingDiscussion else { return }
        let discussionID = UUID().uuidString
        let participants = preset.agentIDs.map {
            Discussion.Participant(
                id: $0,
                name: Self.displayName(forSystemAgentID: $0),
                role: "系统 Agent",
                provider: nil,
                model: nil,
                system: nil
            )
        }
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

        do {
            try await apiClient.streamDiscussion(
                topic: topic,
                presetID: preset.id,
                maxRounds: maxRounds
            ) { [weak self] event in
                await self?.handleStreamEvent(
                    event,
                    discussionID: discussionID,
                    participants: participants,
                    maxRounds: maxRounds
                )
            }
            isCreatingDiscussion = false
        } catch {
            errorMessage = error.localizedDescription
            updateDiscussionFailure(id: discussionID, message: error.localizedDescription)
            isCreatingDiscussion = false
        }
        streamingDiscussionIDs.remove(discussionID)
    }

    private func preferredDiscussionPreset() async throws -> DiscussionPreset? {
        let presets = try await apiClient.fetchDiscussionPresets()
        return presets.first(where: { $0.id == "technical_architecture" }) ?? presets.first
    }

    @MainActor
    private func createFallbackDefaultDiscussion(topic trimmedTopic: String, maxRounds: Int) async {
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
            try await apiClient.streamDiscussion(
                topic: topic,
                participants: payload,
                maxRounds: maxRounds
            ) { [weak self] event in
                await self?.handleStreamEvent(
                    event,
                    discussionID: discussionID,
                    participants: participants,
                    maxRounds: maxRounds
                )
            }
            isCreatingDiscussion = false
        } catch {
            errorMessage = error.localizedDescription
            updateDiscussionFailure(id: discussionID, message: error.localizedDescription)
            isCreatingDiscussion = false
        }
        streamingDiscussionIDs.remove(discussionID)
    }

    public func isStreaming(_ discussionID: String) -> Bool {
        streamingDiscussionIDs.contains(discussionID)
    }

    @MainActor
    public func markExecuted(_ discussionID: String) {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        discussions[index].status = .executed
    }

    public func renameDiscussion(_ discussionID: String, topic: String) {
        let trimmed = topic.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        discussions[index].topic = trimmed
    }

    public func deleteDiscussion(_ discussionID: String) {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        discussions.remove(at: index)
        streamingDiscussionIDs.remove(discussionID)
        if selectedDiscussionID == discussionID {
            selectedDiscussionID = nil
        }
    }

    @MainActor
    private func handleStreamEvent(
        _ event: DiscussionStreamEvent,
        discussionID: String,
        participants: [Discussion.Participant],
        maxRounds: Int
    ) async {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        switch event.type {
        case "started", "heartbeat":
            streamingDiscussionIDs.insert(discussionID)
        case "message":
            guard let participant = event.participant,
                  let content = event.content,
                  let round = event.round else { return }
            streamingDiscussionIDs.insert(discussionID)
            discussions[index].currentRound = max(discussions[index].currentRound, round)
            let participantID = participants.first { $0.name == participant }?.id ?? participants.first?.id ?? ""
            let message = Discussion.DiscussionMessage(
                id: "\(discussionID)-round-\(round)-participant-\(participantID)",
                participantID: participantID,
                content: "",
                round: round,
                timestamp: Date()
            )
            discussions[index].messages.append(message)
            await revealDiscussionMessage(
                discussionID: discussionID,
                messageID: message.id,
                content: content
            )
        case "final":
            discussions[index].status = event.consensusReached == true ? .consensus : .active
            discussions[index].currentRound = event.roundsUsed ?? discussions[index].currentRound
            discussions[index].maxRounds = maxRounds
            discussions[index].consensusScore = event.consensusScore ?? discussions[index].consensusScore
            discussions[index].summary = event.finalPlan
            streamingDiscussionIDs.remove(discussionID)
            isCreatingDiscussion = false
        case "error":
            updateDiscussionFailure(id: discussionID, message: event.message ?? "讨论启动失败")
            streamingDiscussionIDs.remove(discussionID)
            isCreatingDiscussion = false
        default:
            break
        }
    }

    @MainActor
    private func revealDiscussionMessage(discussionID: String, messageID: String, content: String) async {
        var rendered = ""
        for character in content {
            rendered.append(character)
            guard let discussionIndex = discussions.firstIndex(where: { $0.id == discussionID }),
                  let messageIndex = discussions[discussionIndex].messages.firstIndex(where: { $0.id == messageID }) else {
                return
            }
            discussions[discussionIndex].messages[messageIndex].content = rendered
            try? await Task.sleep(nanoseconds: 8_000_000)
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

    private static func displayName(forSystemAgentID id: String) -> String {
        switch id {
        case "requirements_analyst": "需求分析师"
        case "product_analyst": "产品分析师"
        case "architecture_engineer": "架构工程师"
        case "implementation_planner": "实现规划员"
        case "risk_assessor": "风险评估员"
        case "test_engineer": "测试工程师"
        case "frontend_engineer": "前端工程师"
        case "backend_engineer": "后端工程师"
        case "data_modeling_engineer": "数据建模工程师"
        case "security_engineer": "安全工程师"
        case "performance_engineer": "性能工程师"
        case "operations_engineer": "运维工程师"
        case "solution_writer": "方案整理员"
        case "plan_decomposer": "计划拆解员"
        case "task_dispatcher": "任务调度员"
        case "code_reviewer": "代码审查员"
        default: id
        }
    }
}
