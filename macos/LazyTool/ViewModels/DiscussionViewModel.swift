import Foundation

@Observable
public final class DiscussionViewModel {
    public var discussions: [Discussion] = []
    public var selectedDiscussionID: String?
    public var isCreatingDiscussion = false
    public var isStartingDiscussion = false
    public var errorMessage: String?
    public var streamingDiscussionIDs: Set<String> = []
    public var artifactGenerationIDs: Set<String> = []
    public var artifactResultSaveIDs: Set<String> = []
    public var sendingMessageDiscussionIDs: Set<String> = []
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
    public func loadSessions() async {
        do {
            let sessions = try await apiClient.fetchDiscussionSessions()
            discussions = sessions.map(localDiscussion(from:))
            if selectedDiscussionID == nil || !discussions.contains(where: { $0.id == selectedDiscussionID }) {
                selectedDiscussionID = discussions.first?.id
            }
            if !discussions.isEmpty {
                isCreatingDiscussion = false
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func revealDiscussionSession(id: String) async {
        let trimmed = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        do {
            let session = try await apiClient.fetchDiscussionSession(id: trimmed)
            applySession(session, insertAtTop: true)
            isCreatingDiscussion = false
        } catch {
            errorMessage = error.localizedDescription
        }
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
    public func createPresetDiscussion(
        topic: String,
        preset: DiscussionPreset,
        selectedAgentIDs: [String]? = nil,
        agentModels: [String: [String: String]] = [:],
        maxRounds: Int
    ) async {
        guard !isStartingDiscussion else { return }
        let agentIDs = normalizedAgentIDs(selectedAgentIDs) ?? preset.agentIDs
        isStartingDiscussion = true
        errorMessage = nil
        defer { isStartingDiscussion = false }

        do {
            let session = try await apiClient.createDiscussionSession(
                topic: topic,
                presetID: preset.id,
                agentIDs: agentIDs == preset.agentIDs ? [] : agentIDs,
                agentModels: agentModels,
                maxRounds: maxRounds,
                startImmediately: false
            )
            applySession(session, insertAtTop: true)
            let action = try await apiClient.postDiscussionStageAction(
                sessionID: session.id,
                action: "run_round"
            )
            try await streamSessionRun(action, maxRounds: maxRounds)
            isCreatingDiscussion = false
        } catch {
            errorMessage = error.localizedDescription
            isCreatingDiscussion = false
        }
    }

    private func normalizedAgentIDs(_ agentIDs: [String]?) -> [String]? {
        guard let agentIDs else { return nil }
        var seen = Set<String>()
        let normalized = agentIDs
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
            .filter { seen.insert($0).inserted }
        return normalized.isEmpty ? nil : normalized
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
                "system": participant.system ?? "",
                "avatar_symbol": participant.avatarSymbol ?? "",
                "avatar_accent": participant.avatarAccent ?? "",
                "avatar_background": participant.avatarBackground ?? "",
                "avatar_image": participant.avatarImage ?? ""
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
    public func addHumanMessage(_ content: String, to discussionID: String? = nil, mode: String = "auto") {
        let trimmed = content.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let targetID = discussionID ?? selectedDiscussionID
        guard let targetID,
              discussions.contains(where: { $0.id == targetID }) else { return }
        guard !sendingMessageDiscussionIDs.contains(targetID) else { return }
        sendingMessageDiscussionIDs.insert(targetID)
        Task {
            do {
                _ = try await apiClient.postDiscussionMessage(
                    sessionID: targetID,
                    content: trimmed,
                    mode: mode
                )
                let session = try await apiClient.fetchDiscussionSession(id: targetID)
                await MainActor.run {
                    self.applySession(session, insertAtTop: false)
                    self.sendingMessageDiscussionIDs.remove(targetID)
                }
            } catch {
                await MainActor.run {
                    // Re-resolve the index here: discussions may have been mutated
                    // (reload, delete, reorder) during the awaits above, so the
                    // index captured before the Task would be stale.
                    if let index = self.discussions.firstIndex(where: { $0.id == targetID }) {
                        let round = max(self.discussions[index].currentRound, 1)
                        self.discussions[index].messages.append(
                            Discussion.DiscussionMessage(
                                id: "\(targetID)-human-\(UUID().uuidString)",
                                participantID: Discussion.humanParticipantID,
                                content: trimmed,
                                round: round,
                                timestamp: Date()
                            )
                        )
                    }
                    self.errorMessage = error.localizedDescription
                    self.sendingMessageDiscussionIDs.remove(targetID)
                }
            }
        }
    }

    public func isGeneratingArtifact(_ discussionID: String, type: DiscussionArtifactType) -> Bool {
        artifactGenerationIDs.contains(artifactGenerationKey(discussionID, type: type))
    }

    public func isSavingArtifactResult(_ discussionID: String, type: DiscussionArtifactType) -> Bool {
        artifactResultSaveIDs.contains(artifactGenerationKey(discussionID, type: type))
    }

    @MainActor
    public func generateArtifact(_ type: DiscussionArtifactType, for discussionID: String) async {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        let discussion = discussions[index]
        let key = artifactGenerationKey(discussionID, type: type)
        guard !artifactGenerationIDs.contains(key) else { return }

        artifactGenerationIDs.insert(key)
        errorMessage = nil
        defer { artifactGenerationIDs.remove(key) }

        do {
            let action = try await apiClient.postDiscussionStageAction(
                sessionID: discussionID,
                action: stageAction(for: type)
            )
            try await streamSessionRun(action, maxRounds: discussion.maxRounds)
        } catch {
            do {
                let response = try await apiClient.createDiscussionArtifact(
                    topic: discussion.topic,
                    artifactType: type,
                    summary: discussion.summary,
                    solutionDraft: discussion.solutionDraft,
                    planDraft: discussion.planDraft,
                    messages: discussion.messages,
                    participants: discussion.participants
                )
                applyArtifact(response, to: discussionID)
            } catch {
                errorMessage = error.localizedDescription
            }
        }
    }

    @MainActor
    public func saveArtifactResult(_ type: DiscussionArtifactType, for discussionID: String) async {
        guard let discussion = discussions.first(where: { $0.id == discussionID }) else { return }
        let content = artifactContent(type, in: discussion).trimmingCharacters(in: .whitespacesAndNewlines)
        guard !content.isEmpty else { return }
        let key = artifactGenerationKey(discussionID, type: type)
        guard !artifactResultSaveIDs.contains(key) else { return }
        artifactResultSaveIDs.insert(key)
        errorMessage = nil
        defer { artifactResultSaveIDs.remove(key) }

        do {
            _ = try await apiClient.createResultRecord(
                CreateResultRecordRequest(
                    type: .report,
                    title: "\(discussion.topic) - \(artifactTitle(type))",
                    content: content,
                    summary: discussion.summary,
                    sourceType: .discussion,
                    sourceID: discussionID,
                    nodeID: nil,
                    runID: nil,
                    metadata: [
                        "artifact_type": type.rawValue,
                        "topic": discussion.topic
                    ]
                )
            )
        } catch {
            errorMessage = error.localizedDescription
        }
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
        artifactGenerationIDs = artifactGenerationIDs.filter { !$0.hasPrefix("\(discussionID):") }
        artifactResultSaveIDs = artifactResultSaveIDs.filter { !$0.hasPrefix("\(discussionID):") }
        if selectedDiscussionID == discussionID {
            selectedDiscussionID = nil
        }
        Task {
            try? await apiClient.deleteDiscussionSession(id: discussionID)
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
        // Render the full content in one assignment. The previous char-by-char
        // typewriter (8ms/char) was awaited inside the NDJSON read loop, so a long
        // message stalled reading of all subsequent stream lines (heartbeats and
        // later messages backed up behind it) and ran two linear scans per char.
        guard let discussionIndex = discussions.firstIndex(where: { $0.id == discussionID }),
              let messageIndex = discussions[discussionIndex].messages.firstIndex(where: { $0.id == messageID }) else {
            return
        }
        discussions[discussionIndex].messages[messageIndex].content = content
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

    private func applyArtifact(_ response: DiscussionArtifactResponse, to discussionID: String) {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        switch response.artifactType {
        case .solution:
            discussions[index].solutionDraft = response.content
        case .plan:
            discussions[index].planDraft = response.content
        case .dispatch:
            discussions[index].dispatchDraft = response.content
        }
    }

    @MainActor
    private func streamSessionRun(_ action: DiscussionStageActionResponse, maxRounds: Int) async throws {
        streamingDiscussionIDs.insert(action.sessionID)
        // Always clear the streaming flag, even if the stream throws midway,
        // otherwise the discussion is stuck showing a spinner forever.
        defer { streamingDiscussionIDs.remove(action.sessionID) }
        try await apiClient.streamDiscussionSession(
            sessionID: action.sessionID,
            runID: action.runID
        ) { [weak self] event in
            await self?.handleSessionStreamEvent(event, discussionID: action.sessionID, maxRounds: maxRounds)
        }
        if let session = try? await apiClient.fetchDiscussionSession(id: action.sessionID) {
            applySession(session, insertAtTop: false)
        }
    }

    @MainActor
    private func handleSessionStreamEvent(_ event: DiscussionStreamEvent, discussionID: String, maxRounds: Int) async {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        switch event.type {
        case "started", "heartbeat":
            streamingDiscussionIDs.insert(discussionID)
            if let stage = event.stage {
                discussions[index].backendStage = stage
            }
            if let status = event.status {
                discussions[index].backendStatus = status
            }
            if let progress = event.messageText?.trimmingCharacters(in: .whitespacesAndNewlines), !progress.isEmpty {
                discussions[index].backendProgress = progress
            }
        case "message":
            guard let message = event.sessionMessage else { return }
            streamingDiscussionIDs.insert(discussionID)
            discussions[index].currentRound = max(discussions[index].currentRound, message.round)
            let local = localMessage(from: message)
            if let messageIndex = discussions[index].messages.firstIndex(where: { $0.id == local.id }) {
                discussions[index].messages[messageIndex].content = local.content
            } else {
                discussions[index].messages.append(local)
            }
            discussions[index].backendProgress = nil
        case "message_start":
            guard let message = event.sessionMessage else { return }
            streamingDiscussionIDs.insert(discussionID)
            discussions[index].currentRound = max(discussions[index].currentRound, message.round)
            let local = localMessage(from: message)
            if !discussions[index].messages.contains(where: { $0.id == local.id }) {
                discussions[index].messages.append(local)
            }
        case "message_delta":
            guard let message = event.sessionMessage,
                  let delta = event.messageText else { return }
            streamingDiscussionIDs.insert(discussionID)
            if let messageIndex = discussions[index].messages.firstIndex(where: { $0.id == message.id }) {
                discussions[index].messages[messageIndex].content += delta
            } else {
                var local = localMessage(from: message)
                local.content = delta
                discussions[index].messages.append(local)
            }
        case "artifact_updated":
            if let artifact = event.artifact {
                applySessionArtifact(artifact, to: discussionID)
            }
            discussions[index].backendProgress = nil
        case "suggestion":
            discussions[index].suggestedNextAction = event.suggestedAction
        case "stage_changed":
            if let stage = event.stage {
                discussions[index].backendStage = stage
            }
            if let status = event.status {
                discussions[index].backendStatus = status
            }
        case "consensus":
            if let score = event.consensusScore {
                discussions[index].consensusScore = score
            }
        case "final":
            if let stage = event.stage {
                discussions[index].backendStage = stage
            }
            if let status = event.status {
                discussions[index].backendStatus = status
            }
            discussions[index].maxRounds = maxRounds
            discussions[index].backendProgress = nil
            streamingDiscussionIDs.remove(discussionID)
            isCreatingDiscussion = false
        case "error":
            updateDiscussionFailure(id: discussionID, message: event.message ?? event.messageText ?? "讨论运行失败")
            streamingDiscussionIDs.remove(discussionID)
            isCreatingDiscussion = false
        default:
            break
        }
    }

    @MainActor
    private func applySession(_ session: DiscussionSessionResponse, insertAtTop: Bool) {
        let discussion = localDiscussion(from: session)
        if let index = discussions.firstIndex(where: { $0.id == session.id }) {
            discussions[index] = discussion
        } else if insertAtTop {
            discussions.insert(discussion, at: 0)
        } else {
            discussions.append(discussion)
        }
        selectedDiscussionID = session.id
    }

    private func localDiscussion(from session: DiscussionSessionResponse) -> Discussion {
        let participants = session.participants.map { participant in
            Discussion.Participant(
                id: participant.id ?? participant.name,
                name: participant.name,
                role: participant.role,
                provider: participant.provider,
                model: participant.model,
                system: participant.system,
                avatarSymbol: participant.avatarSymbol,
                avatarAccent: participant.avatarAccent,
                avatarBackground: participant.avatarBackground,
                avatarImage: participant.avatarImage
            )
        }
        var summary: String?
        var workingNote: String?
        var solutionDraft: String?
        var planDraft: String?
        var dispatchDraft: String?
        for artifact in session.artifacts {
            switch artifact.type {
            case "consensus":
                summary = artifact.content
            case "working_note":
                workingNote = artifact.content
            case "solution_draft":
                solutionDraft = artifact.content
            case "plan_draft":
                planDraft = artifact.content
            case "dispatch_draft":
                dispatchDraft = artifact.content
            default:
                break
            }
        }
        let messages = session.messages.map(localMessage(from:))
        let currentRound = messages.map(\.round).max() ?? 0
        return Discussion(
            id: session.id,
            topic: session.topic,
            status: localStatus(stage: session.stage, status: session.status),
            participants: participants,
            currentRound: currentRound,
            maxRounds: max(session.maxRounds ?? currentRound, currentRound, 1),
            // The session/stage-action flow now scores consensus after each round
            // (run_round → CheckConsensus), surfaced via this field.
            consensusScore: session.consensusScore ?? 0,
            messages: messages,
            summary: summary,
            workingNote: workingNote,
            solutionDraft: solutionDraft,
            planDraft: planDraft,
            dispatchDraft: dispatchDraft,
            backendStage: session.stage,
            backendStatus: session.status,
            backendProgress: nil,
            suggestedNextAction: session.suggestedNextAction,
            createdAt: session.createdAt
        )
    }

    private func localMessage(from message: DiscussionSessionMessage) -> Discussion.DiscussionMessage {
        Discussion.DiscussionMessage(
            id: message.id,
            participantID: message.senderType == "user" ? Discussion.humanParticipantID : message.senderID,
            content: message.content,
            round: message.round,
            timestamp: message.createdAt
        )
    }

    @MainActor
    private func applySessionArtifact(_ artifact: DiscussionSessionArtifact, to discussionID: String) {
        guard let index = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        switch artifact.type {
        case "working_note":
            discussions[index].workingNote = artifact.content
        case "solution_draft":
            discussions[index].solutionDraft = artifact.content
        case "plan_draft":
            discussions[index].planDraft = artifact.content
        case "dispatch_draft":
            discussions[index].dispatchDraft = artifact.content
        case "consensus":
            discussions[index].summary = artifact.content
        default:
            break
        }
        discussions[index].backendStage = artifact.stage
    }

    private func localStatus(stage: String, status: String) -> Discussion.DiscussionStatus {
        if stage == "dispatch" && status == "completed" {
            return .executed
        }
        if stage == "solution" || stage == "plan" || stage == "dispatch" {
            return .consensus
        }
        return .active
    }

    private func stageAction(for type: DiscussionArtifactType) -> String {
        switch type {
        case .solution:
            return "generate_solution"
        case .plan:
            return "decompose_plan"
        case .dispatch:
            return "draft_dispatch"
        }
    }

    private func artifactGenerationKey(_ discussionID: String, type: DiscussionArtifactType) -> String {
        "\(discussionID):\(type.rawValue)"
    }

    private func artifactContent(_ type: DiscussionArtifactType, in discussion: Discussion) -> String {
        switch type {
        case .solution:
            return discussion.summary ?? discussion.solutionDraft ?? ""
        case .plan:
            return discussion.planDraft ?? ""
        case .dispatch:
            return discussion.dispatchDraft ?? ""
        }
    }

    private func artifactTitle(_ type: DiscussionArtifactType) -> String {
        switch type {
        case .solution:
            return "方案总结"
        case .plan:
            return "计划拆分"
        case .dispatch:
            return "任务单草案"
        }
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
