import Foundation

public enum AppAgentMessageRole: String, Codable {
    case user
    case assistant
}

public enum AppAgentMessageKind: String, Codable {
    case text
    case researchProcess = "research_process"
}

public struct AppAgentMessage: Identifiable, Equatable, Codable {
    public let id: UUID
    public let role: AppAgentMessageRole
    public var content: String
    public var images: [String]
    public let createdAt: Date
    public var kind: AppAgentMessageKind
    public let actions: [AppAgentAction]
    public var citationSources: [AppAgentCitationSource]
    public var searchChoices: [SearchChoice]
    public var searchMedia: [SearchMediaResult]
    public var searchPerformed: Bool
    public var searchQuery: String?
    public var researchRunID: String?

    private enum CodingKeys: String, CodingKey {
        case id
        case role
        case content
        case images
        case createdAt
        case kind
        case actions
        case citationSources
        case searchChoices
        case searchMedia
        case searchPerformed
        case searchQuery
        case researchRunID
    }

    public init(
        id: UUID = UUID(),
        role: AppAgentMessageRole,
        content: String,
        images: [String] = [],
        createdAt: Date = Date(),
        kind: AppAgentMessageKind = .text,
        actions: [AppAgentAction] = [],
        citationSources: [AppAgentCitationSource] = [],
        searchChoices: [SearchChoice] = [],
        searchMedia: [SearchMediaResult] = [],
        searchPerformed: Bool = false,
        searchQuery: String? = nil,
        researchRunID: String? = nil
    ) {
        self.id = id
        self.role = role
        self.content = content
        self.images = images
        self.createdAt = createdAt
        self.kind = kind
        self.actions = actions
        self.citationSources = citationSources
        self.searchChoices = searchChoices
        self.searchMedia = searchMedia
        self.searchPerformed = searchPerformed
        self.searchQuery = searchQuery
        self.researchRunID = researchRunID
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(UUID.self, forKey: .id)
        role = try container.decode(AppAgentMessageRole.self, forKey: .role)
        content = try container.decode(String.self, forKey: .content)
        images = try container.decodeIfPresent([String].self, forKey: .images) ?? []
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        kind = try container.decodeIfPresent(AppAgentMessageKind.self, forKey: .kind) ?? .text
        actions = try container.decodeIfPresent([AppAgentAction].self, forKey: .actions) ?? []
        citationSources = try container.decodeIfPresent([AppAgentCitationSource].self, forKey: .citationSources) ?? []
        searchChoices = try container.decodeIfPresent([SearchChoice].self, forKey: .searchChoices) ?? []
        searchMedia = try container.decodeIfPresent([SearchMediaResult].self, forKey: .searchMedia) ?? []
        searchPerformed = try container.decodeIfPresent(Bool.self, forKey: .searchPerformed) ?? false
        searchQuery = try container.decodeIfPresent(String.self, forKey: .searchQuery)
        researchRunID = try container.decodeIfPresent(String.self, forKey: .researchRunID)
    }
}

public struct AppAgentSession: Identifiable, Equatable, Codable {
    public let id: String
    public var title: String
    public var createdAt: Date
    public var updatedAt: Date
    public var messages: [AppAgentMessage]
    public var draftText: String
    public var memory: AppAgentMemory

    private enum CodingKeys: String, CodingKey {
        case id
        case title
        case createdAt
        case updatedAt
        case messages
        case draftText
        case memory
    }

    public init(
        id: String = UUID().uuidString,
        title: String = "新会话",
        createdAt: Date = Date(),
        updatedAt: Date = Date(),
        messages: [AppAgentMessage] = [],
        draftText: String = "",
        memory: AppAgentMemory = AppAgentMemory()
    ) {
        self.id = id
        self.title = title
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.messages = messages
        self.draftText = draftText
        self.memory = memory
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        title = try container.decode(String.self, forKey: .title)
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        updatedAt = try container.decode(Date.self, forKey: .updatedAt)
        messages = try container.decode([AppAgentMessage].self, forKey: .messages)
        draftText = try container.decodeIfPresent(String.self, forKey: .draftText) ?? ""
        memory = try container.decodeIfPresent(AppAgentMemory.self, forKey: .memory) ?? AppAgentMemory()
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(id, forKey: .id)
        try container.encode(title, forKey: .title)
        try container.encode(createdAt, forKey: .createdAt)
        try container.encode(updatedAt, forKey: .updatedAt)
        try container.encode(messages, forKey: .messages)
        try container.encode(draftText, forKey: .draftText)
        try container.encode(memory, forKey: .memory)
    }
}

public struct AppAgentSessionPersistence {
    public let sessionsURL: URL
    public let actionDecisionsURL: URL

    public init(directory: URL? = nil) {
        let base = directory ?? Self.defaultDirectory
        sessionsURL = base.appendingPathComponent("agent_sessions.json")
        actionDecisionsURL = base.appendingPathComponent("agent_action_decisions.json")
    }

    public static var live: AppAgentSessionPersistence {
        AppAgentSessionPersistence()
    }

    private static var defaultDirectory: URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return base.appendingPathComponent("LazyTool", isDirectory: true)
    }
}

public enum AppAgentActionDecision: String, Codable {
    case pending
    case confirmed
    case cancelled
}

public enum AppAgentAutomationStatus: String, Codable {
    case previewing
    case ready
    case executing
    case success
    case failed
    case cancelled
}

public struct AppAgentAutomationState: Codable, Equatable {
    public var status: AppAgentAutomationStatus
    public var preview: AutomationPreview?
    public var receipt: AutomationReceipt?
    public var error: String?
    public var rememberForLowRisk: Bool

    private enum CodingKeys: String, CodingKey {
        case status
        case error
        case rememberForLowRisk
    }

    public init(
        status: AppAgentAutomationStatus,
        preview: AutomationPreview?,
        receipt: AutomationReceipt?,
        error: String?,
        rememberForLowRisk: Bool
    ) {
        self.status = status
        self.preview = preview
        self.receipt = receipt
        self.error = error
        self.rememberForLowRisk = rememberForLowRisk
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        status = try container.decode(AppAgentAutomationStatus.self, forKey: .status)
        preview = nil
        receipt = nil
        error = try container.decodeIfPresent(String.self, forKey: .error)
        rememberForLowRisk = try container.decodeIfPresent(Bool.self, forKey: .rememberForLowRisk) ?? false
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(status, forKey: .status)
        try container.encodeIfPresent(error, forKey: .error)
        try container.encode(rememberForLowRisk, forKey: .rememberForLowRisk)
    }
}

public enum AppAgentResearchStatus: String, Codable, Equatable {
    case running
    case cancelling
    case completed
    case cancelled
    case failed
}

public struct AppAgentResearchBudget: Equatable {
    public var queryCount: Int?
    public var maxQueries: Int?
    public var maxSearchResults: Int?
    public var maxFetches: Int?
    public var maxConcurrency: Int?
    public var maxRunSeconds: Int?
    public var maxTokens: Int?
    public var providerQuota: Int?

    public init(
        queryCount: Int? = nil,
        maxQueries: Int? = nil,
        maxSearchResults: Int? = nil,
        maxFetches: Int? = nil,
        maxConcurrency: Int? = nil,
        maxRunSeconds: Int? = nil,
        maxTokens: Int? = nil,
        providerQuota: Int? = nil
    ) {
        self.queryCount = queryCount
        self.maxQueries = maxQueries
        self.maxSearchResults = maxSearchResults
        self.maxFetches = maxFetches
        self.maxConcurrency = maxConcurrency
        self.maxRunSeconds = maxRunSeconds
        self.maxTokens = maxTokens
        self.providerQuota = providerQuota
    }

    public var hasVisibleValues: Bool {
        [
            queryCount,
            maxQueries,
            maxSearchResults,
            maxFetches,
            maxConcurrency,
            maxRunSeconds,
            maxTokens,
            providerQuota
        ].contains { $0 != nil }
    }
}

public struct AppAgentResearchProcessState: Equatable {
    public var runID: String
    public var query: String
    public var status: AppAgentResearchStatus
    public var isExpanded: Bool
    public var events: [ResearchRunEvent]
    public var summary: String
    public var answer: String?
    public var evidence: [ResearchEvidence]
    public var selectedEvidenceID: String?
    public var isDebugPanelVisible: Bool
    public var stats: ResearchRunStats?
    public var budget: AppAgentResearchBudget?

    public init(
        runID: String,
        query: String,
        status: AppAgentResearchStatus = .running,
        isExpanded: Bool = false,
        events: [ResearchRunEvent] = [],
        summary: String = "正在进行联网搜索",
        answer: String? = nil,
        evidence: [ResearchEvidence] = [],
        selectedEvidenceID: String? = nil,
        isDebugPanelVisible: Bool = false,
        stats: ResearchRunStats? = nil,
        budget: AppAgentResearchBudget? = nil
    ) {
        self.runID = runID
        self.query = query
        self.status = status
        self.isExpanded = isExpanded
        self.events = events
        self.summary = summary
        self.answer = answer
        self.evidence = evidence
        self.selectedEvidenceID = selectedEvidenceID
        self.isDebugPanelVisible = isDebugPanelVisible
        self.stats = stats
        self.budget = budget
    }
}

@Observable
public final class AppAgentViewModel {
    public var sessions: [AppAgentSession] = []
    public var selectedSessionID: String?
    public var actionDecisions: [String: AppAgentActionDecision] = [:]
    public var automationStates: [String: AppAgentAutomationState] = [:]
    public var isSending = false
    public var isLoadingConfig = false
    public var errorMessage: String?
    public var lastProvider: String?
    public var lastKnowledge: [AppAgentKnowledgeItem] = []
    public var citationSources: [AppAgentCitationSource] = []
    public var lastSearchPerformed = false
    public var searchMedia: [SearchMediaResult] = []
    public var searchChoices: [SearchChoice] = []
    public var activeSearchProgress: AppAgentSearchProgress?
    public var config: AppAgentConfig?
    public var searchConfig = SearchConfig(deepSearchEnabled: false, queryExpansionEnabled: true)
    public var isLoadingSearchConfig = false
    public var isSavingSearchConfig = false
    public var lastSearchQuery = ""
    public var searchResultSessionID: String?
    public var researchProcesses: [String: AppAgentResearchProcessState] = [:]
    /// Draft text held when no session is selected; avoids creating an empty
    /// session just because the user started typing in the input bar.
    public var pendingDraftText: String = ""
    /// When true, the next user send will go through the network-research
    /// pipeline instead of the regular local-search / qa flow.
    public var isNetworkSearchEnabled = false

    private let apiClient: APIClient
    private let persistence: AppAgentSessionPersistence
    private var currentResponseTask: Task<Void, Never>?
    private var restoringResearchRunIDs: Set<String> = []
    private var expiredResearchRunIDs: Set<String> = []

    public init(apiClient: APIClient, persistence: AppAgentSessionPersistence = .live) {
        self.apiClient = apiClient
        self.persistence = persistence
        self.sessions = Self.loadPersistedSessions(from: persistence.sessionsURL)
        self.actionDecisions = Self.loadPersistedActionDecisions(from: persistence.actionDecisionsURL)
        self.selectedSessionID = nil
        seedAutomationPreviewStatesFromSessions()
    }

    public var selectedSession: AppAgentSession? {
        guard let selectedSessionID else { return nil }
        return sessions.first { $0.id == selectedSessionID }
    }

    public var messages: [AppAgentMessage] {
        selectedSession?.messages ?? []
    }

    public var selectedDraftText: String {
        selectedSession?.draftText ?? pendingDraftText
    }

    public var canCancelCurrentResponse: Bool {
        currentResponseTask != nil && isSending
    }

    public var activeCancellableResearchRunID: String? {
        guard let selectedSession else { return nil }
        for message in selectedSession.messages.reversed() {
            guard message.kind == .researchProcess,
                  let runID = message.researchRunID?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !runID.isEmpty,
                  researchProcesses[runID]?.status == .running else {
                continue
            }
            return runID
        }
        return nil
    }

    @MainActor
    @discardableResult
    public func runCancellableResponseTask(_ operation: @escaping @MainActor () async -> Void) -> Task<Void, Never>? {
        guard currentResponseTask == nil else { return nil }
        let task = Task { @MainActor [weak self] in
            defer {
                self?.currentResponseTask = nil
            }
            await operation()
        }
        currentResponseTask = task
        return task
    }

    @MainActor
    public func cancelCurrentResponse() {
        currentResponseTask?.cancel()
    }

    public func startNewSession() {
        selectedSessionID = nil
        pendingDraftText = ""
        errorMessage = nil
        resetSearchResultState()
    }

    public func selectSession(_ id: String) {
        guard sessions.contains(where: { $0.id == id }) else { return }
        selectedSessionID = id
        errorMessage = nil
        restoreSearchResultState(for: id)
        Task {
            await restoreResearchProcesses(for: id)
        }
    }

    public func deleteSession(_ id: String) {
        guard let index = sessions.firstIndex(where: { $0.id == id }) else { return }
        let messageIDs = Set(sessions[index].messages.map { $0.id.uuidString })
        sessions.remove(at: index)
        actionDecisions = actionDecisions.filter { key, _ in
            guard let messageID = key.split(separator: "|").first else { return true }
            return !messageIDs.contains(String(messageID))
        }
        automationStates = automationStates.filter { key, _ in
            guard let messageID = key.split(separator: "|").first else { return true }
            return !messageIDs.contains(String(messageID))
        }
        if selectedSessionID == id {
            selectedSessionID = nil
            resetSearchResultState()
        } else if searchResultSessionID == id {
            resetSearchResultState()
        }
        persistSessions()
        persistActionDecisions()
    }

    public func renameSession(_ id: String, title: String) {
        let trimmed = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty,
              let index = sessions.firstIndex(where: { $0.id == id }) else { return }
        sessions[index].title = trimmed
        sessions[index].updatedAt = Date()
        persistSessions()
    }

    public func updateSelectedDraft(_ text: String) {
        if let index = selectedSessionIndex() {
            sessions[index].draftText = text
            sessions[index].updatedAt = Date()
            persistSessions()
        } else {
            pendingDraftText = text
        }
    }

    public func actionDecision(messageID: UUID, action: AppAgentAction) -> AppAgentActionDecision {
        actionDecisions[actionDecisionKey(messageID: messageID, action: action)] ?? .pending
    }

    public func setActionDecision(_ decision: AppAgentActionDecision, messageID: UUID, action: AppAgentAction) {
        actionDecisions[actionDecisionKey(messageID: messageID, action: action)] = decision
        persistActionDecisions()
    }

    public func automationState(messageID: UUID, action: AppAgentAction) -> AppAgentAutomationState? {
        automationStates[actionDecisionKey(messageID: messageID, action: action)]
    }

    public func setAutomationState(_ state: AppAgentAutomationState, messageID: UUID, action: AppAgentAction) {
        automationStates[actionDecisionKey(messageID: messageID, action: action)] = state
    }

    @discardableResult
    public func appendAction(_ action: AppAgentAction, toMessageID messageID: UUID) -> Bool {
        guard let sessionIndex = sessions.firstIndex(where: { session in
            session.messages.contains { $0.id == messageID }
        }),
              let messageIndex = sessions[sessionIndex].messages.firstIndex(where: { $0.id == messageID }) else {
            return false
        }
        let message = sessions[sessionIndex].messages[messageIndex]
        guard !message.actions.contains(action) else { return true }
        sessions[sessionIndex].messages[messageIndex] = AppAgentMessage(
            id: message.id,
            role: message.role,
            content: message.content,
            images: message.images,
            createdAt: message.createdAt,
            kind: message.kind,
            actions: message.actions + [action],
            citationSources: message.citationSources,
            searchChoices: message.searchChoices,
            searchMedia: message.searchMedia,
            searchPerformed: message.searchPerformed,
            searchQuery: message.searchQuery,
            researchRunID: message.researchRunID
        )
        sessions[sessionIndex].updatedAt = Date()
        persistSessions()
        return true
    }

    @MainActor
    public func confirmDiscussionStart(messageID: UUID, action: AppAgentAction) async -> AppAgentResponse? {
        guard action.type == "start_discussion",
              !isSending,
              let sessionID = sessionID(containingMessageID: messageID) else { return nil }
        let topic = action.payload["topic"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let previousRoute = AgentTurnRoute(
            kind: action.payload["route_kind"] ?? "discussion",
            name: action.payload["route_name"] ?? "start_discussion_proposal",
            query: action.payload["route_query"] ?? topic
        )
        var params = action.payload
        if params["proposal_id"]?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true {
            params["proposal_id"] = "\(messageID.uuidString)-discussion-proposal"
        }
        if params["topic"]?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ?? true {
            params["topic"] = topic
        }

        isSending = true
        errorMessage = nil
        defer { isSending = false }

        do {
            let result = try await streamAgentTurnResult(
                "",
                sessionID: sessionID,
                history: historyItems(forSessionID: sessionID),
                controlAction: "start_discussion",
                previousRoute: previousRoute,
                contextParams: params
            )
            if let error = result.error {
                throw APIClientError.decoding(error.message)
            }
            let response = result.appAgentResponse
            setActionDecision(.confirmed, messageID: messageID, action: action)
            return await applyAgentResponse(
                response,
                trimmed: topic,
                sessionID: sessionID
            )
        } catch {
            errorMessage = error.localizedDescription
            return nil
        }
    }

    @MainActor
    public func loadConfig() async {
        guard !isLoadingConfig else { return }
        isLoadingConfig = true
        defer { isLoadingConfig = false }

        do {
            config = try await apiClient.fetchAgentConfig()
        } catch {
            config = nil
        }
    }

    @MainActor
    public func loadSearchConfig() async {
        guard !isLoadingSearchConfig else { return }
        isLoadingSearchConfig = true
        defer { isLoadingSearchConfig = false }
        do {
            searchConfig = try await apiClient.fetchSearchConfig()
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func setDeepSearchEnabled(_ enabled: Bool) async {
        guard !isSavingSearchConfig else { return }
        let next = SearchConfig(
            deepSearchEnabled: enabled,
            embeddingProvider: searchConfig.embeddingProvider,
            embeddingModel: searchConfig.embeddingModel,
            rerankEnabled: enabled ? searchConfig.rerankEnabled : false,
            queryExpansionEnabled: searchConfig.queryExpansionEnabled
        )
        isSavingSearchConfig = true
        defer { isSavingSearchConfig = false }
        do {
            searchConfig = try await apiClient.updateSearchConfig(next)
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func send(_ text: String, images: [String] = []) async -> AppAgentResponse? {
        await send(text, images: images, appendUserMessage: true)
    }

    @MainActor
    public func sendResearch(_ text: String, images: [String] = []) async -> AppAgentResponse? {
        await send(text, images: images, appendUserMessage: true, forceNetwork: true)
    }

    @MainActor
    public func rethinkAssistantMessage(_ messageID: UUID) async -> AppAgentResponse? {
        guard !isSending,
              let sessionIndex = selectedSessionIndex(),
              let messageIndex = sessions[sessionIndex].messages.firstIndex(where: { $0.id == messageID }),
              sessions[sessionIndex].messages[messageIndex].role == .assistant,
              let previousUser = sessions[sessionIndex].messages[..<messageIndex].last(where: { $0.role == .user }) else {
            return nil
        }
        sessions[sessionIndex].messages.remove(at: messageIndex)
        sessions[sessionIndex].updatedAt = Date()
        persistSessions()
        return await send(previousUser.content, images: previousUser.images, appendUserMessage: false)
    }

    @MainActor
    public func supplementAssistantMessageWithResearch(_ messageID: UUID) async -> AppAgentResponse? {
        guard !isSending,
              let sessionIndex = sessionIndex(containingMessageID: messageID),
              let messageIndex = sessions[sessionIndex].messages.firstIndex(where: { $0.id == messageID }),
              sessions[sessionIndex].messages[messageIndex].role == .assistant,
              sessions[sessionIndex].messages[messageIndex].kind != .researchProcess,
              let previousUser = sessions[sessionIndex].messages[..<messageIndex].last(where: { $0.role == .user }) else {
            return nil
        }
        let assistantMessage = sessions[sessionIndex].messages[messageIndex]
        let sessionID = sessions[sessionIndex].id
        let query = researchSupplementQuery(for: assistantMessage, fallback: previousUser.content)
        guard !query.isEmpty else { return nil }

        isSending = true
        activeSearchProgress = nil
        resetSearchResultState()
        errorMessage = nil
        defer {
            isSending = false
            activeSearchProgress = nil
        }

        do {
            let result = try await streamAgentTurnResult(
                query,
                sessionID: sessionID,
                history: historyItems(forSessionID: sessionID),
                controlAction: "supplement_with_research",
                previousRoute: inferredPreviousRoute(for: assistantMessage, query: query),
                contextParams: [:],
                allowNetwork: true
            )
            if let error = result.error {
                throw APIClientError.decoding(error.message)
            }
            return await applyAgentResponse(
                result.appAgentResponse,
                trimmed: query,
                sessionID: sessionID
            )
        } catch {
            errorMessage = error.localizedDescription
            return nil
        }
    }

    public func deleteMessage(_ messageID: UUID) {
        guard let sessionIndex = selectedSessionIndex(),
              let messageIndex = sessions[sessionIndex].messages.firstIndex(where: { $0.id == messageID }) else {
            return
        }
        let removedMessage = sessions[sessionIndex].messages[messageIndex]
        let runIDToRemove = removedMessage.researchRunID
        sessions[sessionIndex].messages.remove(at: messageIndex)
        // If the removed message is the final text reply of a research run,
        // also remove the paired research-process placeholder so they stay
        // bound together.
        if removedMessage.kind == .text,
           removedMessage.role == .assistant,
           let runID = runIDToRemove?.trimmingCharacters(in: .whitespacesAndNewlines),
           !runID.isEmpty {
            sessions[sessionIndex].messages.removeAll {
                $0.kind == .researchProcess && $0.researchRunID == runID
            }
        }
        sessions[sessionIndex].updatedAt = Date()
        actionDecisions = actionDecisions.filter { key, _ in
            guard let actionMessageID = key.split(separator: "|").first else { return true }
            return String(actionMessageID) != messageID.uuidString
        }
        automationStates = automationStates.filter { key, _ in
            guard let actionMessageID = key.split(separator: "|").first else { return true }
            return String(actionMessageID) != messageID.uuidString
        }
        persistSessions()
        persistActionDecisions()
    }

    @MainActor
    private func send(_ text: String, images: [String], appendUserMessage: Bool, forceNetwork: Bool = false) async -> AppAgentResponse? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard (!trimmed.isEmpty || !images.isEmpty), !isSending else { return nil }

        guard let sessionIndex = ensureSelectedSessionIndex() else { return nil }
        pendingDraftText = ""
        let sessionID = sessions[sessionIndex].id
        let requestMemory = requestMemory(for: trimmed, stored: sessions[sessionIndex].memory)

        let history = sessions[sessionIndex].messages.suffix(30).map {
            AppAgentHistoryItem(role: $0.role.rawValue, content: $0.content, images: $0.images)
        }
        if appendUserMessage {
            appendMessage(AppAgentMessage(role: .user, content: trimmed, images: images), to: sessionIndex)
            updateSessionTitleIfNeeded(at: sessionIndex, prompt: trimmed)
            sessions[sessionIndex].draftText = ""
        }
        isSending = true
        activeSearchProgress = nil
        resetSearchResultState()
        errorMessage = nil
        defer {
            isSending = false
            activeSearchProgress = nil
        }

        do {
            let response: AppAgentResponse
            if forceNetwork {
                let result = try await streamAgentTurnResult(
                    trimmed,
                    images: images,
                    sessionID: sessionID,
                    history: history,
                    memory: requestMemory,
                    controlAction: "supplement_with_research",
                    previousRoute: nil,
                    contextParams: [:],
                    allowNetwork: true
                )
                if let error = result.error {
                    throw APIClientError.decoding(error.message)
                }
                response = result.appAgentResponse
            } else {
                // Stream through the unified endpoint: the backend classifies
                // intent and dispatches (research / action / search / qa). Search
                // emits live step events; other intents resolve in the terminal
                // event. No client-side intent guessing.
                response = try await streamSearch(
                    trimmed,
                    images: images,
                    sessionID: sessionID,
                    history: history,
                    memory: requestMemory
                )
            }
            return await applyAgentResponse(
                response,
                trimmed: trimmed,
                sessionID: sessionID
            )
        } catch {
            guard !isCancellation(error) else {
                return nil
            }
            errorMessage = error.localizedDescription
            let reply = forceNetwork
                ? "我暂时无法启动联网搜索：\(error.localizedDescription)"
                : "我暂时无法连接应用驱动 AI：\(error.localizedDescription)"
            let assistantMessage = AppAgentMessage(role: .assistant, content: "")
            if appendMessage(assistantMessage, toSessionID: sessionID) {
                Task {
                    await revealAssistantMessage(
                        sessionID: sessionID,
                        messageID: assistantMessage.id,
                        text: reply
                    )
                }
            }
            return nil
        }
    }

    private func isCancellation(_ error: Error) -> Bool {
        if error is CancellationError {
            return true
        }
        if let urlError = error as? URLError, urlError.code == .cancelled {
            return true
        }
        return Task.isCancelled
    }

    /// Streams a unified agent turn into activeSearchProgress as search events
    /// arrive, then returns the authoritative response from the terminal event.
    @MainActor
    private func streamSearch(
        _ query: String,
        images: [String],
        sessionID: String,
        history: [AppAgentHistoryItem],
        memory: AppAgentMemory
    ) async throws -> AppAgentResponse {
        var steps: [AppAgentBackendSearchStep] = []
        var finalResult: AgentTurnResult?
        try await apiClient.streamAgentTurn(
            query,
            images: images,
            sessionID: sessionID,
            history: history,
            memory: memory
        ) { [weak self] event in
            guard let self else { return }
            switch event.type {
            case "route.started":
                break
            case "search.step":
                if let payload = event.payload,
                   let step = AppAgentBackendSearchStep(turnSearchPayload: payload.raw) {
                    steps.append(step)
                    if self.selectedSessionID == sessionID,
                       let progress = AppAgentSearchProgress.fromBackendSteps(steps, sources: []) {
                        self.activeSearchProgress = progress
                    }
                }
            case "turn.completed":
                finalResult = event.payload?.result
            default:
                break
            }
        }
        guard let finalResult else {
            throw APIClientError.invalidResponse
        }
        return finalResult.appAgentResponse.withSearchSteps(steps)
    }

    private func requestMemory(for message: String, stored: AppAgentMemory) -> AppAgentMemory {
        guard shouldPreserveSearchMemory(for: message) else {
            var memory = stored
            memory.lastSearchQuery = nil
            memory.lastResolvedTargets = []
            memory.lastSearchChoices = []
            memory.lastSelectedTarget = nil
            memory.activeTask = nil
            return memory
        }
        return stored
    }

    private func shouldPreserveSearchMemory(for message: String) -> Bool {
        let compact = compactSearchFollowUpText(message)
        guard !compact.isEmpty, compact.count <= 12 else { return false }
        return [
            "在哪里", "在哪", "哪里", "位置", "路径", "哪个文件",
            "哪一个", "哪个", "展开", "继续", "详细点", "说清楚"
        ].contains { compact.contains($0) }
    }

    private func compactSearchFollowUpText(_ message: String) -> String {
        let separators = CharacterSet.whitespacesAndNewlines.union(.punctuationCharacters)
        return message
            .lowercased()
            .components(separatedBy: separators)
            .joined()
    }

    @MainActor
    private func streamAgentTurnResult(
        _ message: String,
        images: [String] = [],
        sessionID: String,
        history: [AppAgentHistoryItem],
        memory: AppAgentMemory = AppAgentMemory(),
        controlAction: String,
        previousRoute: AgentTurnRoute?,
        contextParams: [String: String],
        allowNetwork: Bool? = nil
    ) async throws -> AgentTurnResult {
        var finalResult: AgentTurnResult?
        try await apiClient.streamAgentTurn(
            message,
            images: images,
            sessionID: sessionID,
            history: history,
            memory: memory,
            allowNetwork: allowNetwork,
            controlAction: controlAction,
            previousRoute: previousRoute,
            contextParams: contextParams
        ) { event in
            if event.type == "turn.completed" {
                finalResult = event.payload?.result
            }
        }
        guard let finalResult else {
            throw APIClientError.invalidResponse
        }
        return finalResult
    }

    @MainActor
    private func applyAgentResponse(
        _ response: AppAgentResponse,
        trimmed: String,
        sessionID: String
    ) async -> AppAgentResponse {
        lastProvider = response.provider
        lastKnowledge = response.knowledge
        if response.pipeline == "research", let runID = response.researchRunID, !runID.isEmpty {
            if let currentIndex = sessions.firstIndex(where: { $0.id == sessionID }) {
                sessions[currentIndex].memory = response.memory
                sessions[currentIndex].updatedAt = Date()
                persistSessions()
            }
            appendResearchProcess(runID: runID, query: trimmed, sessionID: sessionID)
            return response
        }
        let responseSearchQuery = response.memory.lastSearchQuery?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let effectiveSearchQuery = response.searchPerformed && !responseSearchQuery.isEmpty ? responseSearchQuery : trimmed
        let responseCitationSources = response.searchPerformed ? AppAgentCitationSource.sources(from: response.knowledge) : []
        var responseSearchMedia = response.media
        if response.searchPerformed, !response.needsSelection {
            responseSearchMedia = response.media.isEmpty
                ? ((try? await apiClient.querySearch(effectiveSearchQuery, limit: 10).media) ?? [])
                : response.media
        }

        if selectedSessionID == sessionID {
            lastSearchPerformed = response.searchPerformed
            lastSearchQuery = response.searchPerformed ? effectiveSearchQuery : ""
            searchChoices = response.searchChoices
            citationSources = responseCitationSources
            searchResultSessionID = (response.searchPerformed || !responseSearchMedia.isEmpty) ? sessionID : nil
            searchMedia = responseSearchMedia
            if response.searchPerformed {
                if let agentic = AppAgentSearchProgress.fromBackendSteps(
                    response.searchSteps,
                    sources: responseCitationSources
                ) {
                    activeSearchProgress = agentic
                } else {
                    activeSearchProgress = .started(
                        query: effectiveSearchQuery,
                        sources: responseCitationSources.isEmpty ? [] : responseCitationSources
                    )
                }
            }
        }
        if let currentIndex = sessions.firstIndex(where: { $0.id == sessionID }) {
            sessions[currentIndex].memory = response.memory
            sessions[currentIndex].updatedAt = Date()
            persistSessions()
        }
        config = try? await apiClient.fetchAgentConfig()
        let assistantMessage = AppAgentMessage(
            role: .assistant,
            content: "",
            actions: response.actions,
            citationSources: responseCitationSources,
            searchChoices: response.searchChoices,
            searchMedia: responseSearchMedia,
            searchPerformed: response.searchPerformed,
            searchQuery: response.searchPerformed ? effectiveSearchQuery : nil
        )
        if appendMessage(assistantMessage, toSessionID: sessionID) {
            seedAutomationPreviewStates(messageID: assistantMessage.id, actions: assistantMessage.actions)
            Task {
                await revealAssistantMessage(
                    sessionID: sessionID,
                    messageID: assistantMessage.id,
                    text: response.message
                )
            }
        }
        return response
    }

    @MainActor
    public func selectSearchChoice(_ choice: SearchChoice) async {
        guard !isSending else { return }
        let query = lastSearchQuery.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !query.isEmpty,
              let sessionIndex = selectedSessionIndex() else { return }
        let sessionID = sessions[sessionIndex].id
        guard searchResultSessionID == sessionID,
              searchChoices.contains(choice) else { return }
        isSending = true
        activeSearchProgress = .pending(query: query)
        errorMessage = nil
        clearSearchChoices(inSessionID: sessionID)
        defer {
            isSending = false
            activeSearchProgress = nil
        }

        do {
            let result = try await apiClient.querySearch(
                query,
                limit: 8,
                sourceID: choice.sourceID,
                pathPrefix: choice.pathPrefix,
                documentID: choice.documentID
            )
            if selectedSessionID == sessionID {
                lastSearchPerformed = true
                searchChoices = []
                citationSources = AppAgentCitationSource.sources(from: result.hits)
                searchMedia = result.media
                searchResultSessionID = sessionID
            }
            if let currentIndex = sessions.firstIndex(where: { $0.id == sessionID }) {
                let target = AppAgentMemoryTarget(
                    type: choice.kind,
                    title: choice.relativePath ?? choice.title,
                    uri: nil,
                    path: choice.relativePath ?? choice.pathPrefix,
                    sourceTitle: choice.sourceTitle,
                    summary: choice.snippet
                )
                sessions[currentIndex].memory.lastPipeline = "search"
                sessions[currentIndex].memory.lastIntent = "search"
                sessions[currentIndex].memory.lastSelectedTarget = target
                sessions[currentIndex].memory.lastResolvedTargets = [target]
                sessions[currentIndex].memory.lastSearchChoices = []
                sessions[currentIndex].memory.updatedAt = ISO8601DateFormatter().string(from: Date())
                sessions[currentIndex].updatedAt = Date()
                persistSessions()
            }
            let text = selectedChoiceAnswer(choice: choice, hits: result.hits)
            let assistantMessage = AppAgentMessage(
                role: .assistant,
                content: "",
                citationSources: AppAgentCitationSource.sources(from: result.hits),
                searchChoices: [],
                searchMedia: result.media,
                searchPerformed: true,
                searchQuery: query
            )
            if appendMessage(assistantMessage, toSessionID: sessionID) {
                Task {
                    await revealAssistantMessage(sessionID: sessionID, messageID: assistantMessage.id, text: text)
                }
            }
        } catch {
            errorMessage = error.localizedDescription
            let assistantMessage = AppAgentMessage(role: .assistant, content: "")
            if appendMessage(assistantMessage, toSessionID: sessionID) {
                Task {
                    await revealAssistantMessage(
                        sessionID: sessionID,
                        messageID: assistantMessage.id,
                        text: "限定到 \(choice.relativePath ?? choice.title) 后搜索失败：\(error.localizedDescription)"
                    )
                }
            }
        }
    }

    private func resetSearchResultState() {
        lastSearchPerformed = false
        citationSources = []
        searchMedia = []
        searchChoices = []
        lastSearchQuery = ""
        searchResultSessionID = nil
    }

    private func restoreSearchResultState(for sessionID: String) {
        guard let session = sessions.first(where: { $0.id == sessionID }),
              let message = session.messages.last(where: {
                  $0.role == .assistant && ($0.searchPerformed || !$0.searchMedia.isEmpty)
              }) else {
            resetSearchResultState()
            return
        }
        lastSearchPerformed = message.searchPerformed
        citationSources = message.citationSources
        searchChoices = message.searchChoices
        searchMedia = message.searchMedia
        lastSearchQuery = message.searchQuery ?? ""
        searchResultSessionID = (message.searchPerformed || !message.searchMedia.isEmpty) ? sessionID : nil
    }

    private func selectedSessionIndex() -> Int? {
        guard let selectedSessionID else { return nil }
        return sessions.firstIndex { $0.id == selectedSessionID }
    }

    private func sessionIndex(containingMessageID messageID: UUID) -> Int? {
        sessions.firstIndex { session in
            session.messages.contains { $0.id == messageID }
        }
    }

    private func sessionID(containingMessageID messageID: UUID) -> String? {
        sessions.first { session in
            session.messages.contains { $0.id == messageID }
        }?.id
    }

    private func historyItems(forSessionID sessionID: String) -> [AppAgentHistoryItem] {
        guard let session = sessions.first(where: { $0.id == sessionID }) else { return [] }
        return session.messages.suffix(30).map {
            AppAgentHistoryItem(role: $0.role.rawValue, content: $0.content, images: $0.images)
        }
    }

    private func ensureSelectedSessionIndex() -> Int? {
        if let selectedSessionID,
           let index = sessions.firstIndex(where: { $0.id == selectedSessionID }) {
            return index
        }
        let session = AppAgentSession()
        sessions.insert(session, at: 0)
        selectedSessionID = session.id
        return 0
    }

    private func appendMessage(_ message: AppAgentMessage, to index: Int) {
        guard sessions.indices.contains(index) else { return }
        sessions[index].messages.append(message)
        sessions[index].updatedAt = Date()
        persistSessions()
    }

    @discardableResult
    private func appendMessage(_ message: AppAgentMessage, toSessionID sessionID: String) -> Bool {
        guard let index = sessions.firstIndex(where: { $0.id == sessionID }) else { return false }
        appendMessage(message, to: index)
        return true
    }

    private func updateSessionTitleIfNeeded(at index: Int, prompt: String) {
        guard sessions.indices.contains(index), sessions[index].title == "新会话" else { return }
        sessions[index].title = Self.sessionTitle(from: prompt)
        persistSessions()
    }

    private func selectedChoiceAnswer(choice: SearchChoice, hits: [SearchHit]) -> String {
        let target = choice.relativePath ?? choice.title
        guard !hits.isEmpty else {
            return "已限定到 \(target)，但没有找到足够证据。"
        }
        let sourceCount = Set(hits.map(\.citationID)).count
        let targetKind = choice.kind == "folder" ? "目录" : "文件"
        if sourceCount == 1 {
            return "已限定到\(targetKind) \(target)，找到 1 条来源。"
        }
        return "已限定到\(targetKind) \(target)，找到 \(sourceCount) 条来源。"
    }

    private func researchSupplementQuery(for message: AppAgentMessage, fallback: String) -> String {
        let searchQuery = message.searchQuery?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if message.searchPerformed && !searchQuery.isEmpty {
            return searchQuery
        }
        return fallback.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private func inferredPreviousRoute(for message: AppAgentMessage, query: String) -> AgentTurnRoute {
        if message.searchPerformed {
            return AgentTurnRoute(
                kind: "search",
                name: "local_machine_search",
                query: query,
                scope: "local"
            )
        }
        return AgentTurnRoute(
            kind: "qa",
            name: "general_qa",
            query: query
        )
    }

    @MainActor
    private func appendResearchProcess(runID: String, query: String, sessionID: String) {
        researchProcesses[runID] = AppAgentResearchProcessState(runID: runID, query: query)
        let processMessage = AppAgentMessage(
            role: .assistant,
            content: "",
            kind: .researchProcess,
            researchRunID: runID
        )
        guard appendMessage(processMessage, toSessionID: sessionID) else { return }
        Task {
            await streamResearchProcess(runID: runID, query: query, sessionID: sessionID)
        }
    }

    @MainActor
    private func restoreResearchProcesses(for sessionID: String) async {
        guard let session = sessions.first(where: { $0.id == sessionID }) else { return }
        let runIDs = uniqueResearchRunIDs(in: session)
        for runID in runIDs {
            if expiredResearchRunIDs.contains(runID) {
                continue
            }
            if let state = researchProcesses[runID], !state.events.isEmpty {
                continue
            }
            if restoringResearchRunIDs.contains(runID) {
                continue
            }
            restoringResearchRunIDs.insert(runID)
            defer { restoringResearchRunIDs.remove(runID) }
            let query = researchQuery(for: runID, in: session)
            if researchProcesses[runID] == nil {
                researchProcesses[runID] = AppAgentResearchProcessState(
                    runID: runID,
                    query: query,
                    status: .running,
                    isExpanded: true,
                    summary: "正在恢复联网搜索记录"
                )
            }
            do {
                try await apiClient.streamResearchRunEvents(runID: runID) { [weak self] event in
                    guard let self else { return }
                    self.applyResearchEvent(event, query: query, sessionID: sessionID)
                }
            } catch {
                if isMissingResearchRunError(error) {
                    expiredResearchRunIDs.insert(runID)
                    var state = researchProcesses[runID] ?? AppAgentResearchProcessState(runID: runID, query: query)
                    state.status = .failed
                    state.isExpanded = true
                    state.summary = "无法恢复联网搜索记录：后端没有找到这次搜索的过程事件。"
                    researchProcesses[runID] = state
                    continue
                }
                var state = researchProcesses[runID] ?? AppAgentResearchProcessState(runID: runID, query: query)
                state.status = .failed
                state.isExpanded = true
                state.summary = "无法恢复联网搜索记录：\(error.localizedDescription)"
                researchProcesses[runID] = state
            }
        }
    }

    private func isMissingResearchRunError(_ error: Error) -> Bool {
        guard let clientError = error as? APIClientError else { return false }
        if case .httpStatus(404, _) = clientError {
            return true
        }
        return false
    }

    private func uniqueResearchRunIDs(in session: AppAgentSession) -> [String] {
        var seen: Set<String> = []
        var ids: [String] = []
        for message in session.messages {
            guard let runID = message.researchRunID?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !runID.isEmpty,
                  !seen.contains(runID) else { continue }
            seen.insert(runID)
            ids.append(runID)
        }
        return ids
    }

    private func researchQuery(for runID: String, in session: AppAgentSession) -> String {
        if let query = session.messages
            .compactMap({ message -> String? in
                guard message.researchRunID == runID else { return nil }
                let query = message.searchQuery?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                return query.isEmpty ? nil : query
            })
            .first {
            return query
        }
        if let index = session.messages.firstIndex(where: { $0.researchRunID == runID && $0.kind == .researchProcess }) {
            let previous = session.messages[..<index].last { $0.role == .user }?.content.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !previous.isEmpty {
                return previous
            }
        }
        return "联网搜索"
    }

    @MainActor
    private func streamResearchProcess(runID: String, query: String, sessionID: String) async {
        do {
            try await apiClient.streamResearchRunEvents(runID: runID) { [weak self] event in
                guard let self else { return }
                self.applyResearchEvent(event, query: query, sessionID: sessionID)
            }
        } catch {
            var state = researchProcesses[runID] ?? AppAgentResearchProcessState(runID: runID, query: query)
            state.status = .failed
            state.summary = "联网搜索失败：\(error.localizedDescription)"
            state.isExpanded = true
            researchProcesses[runID] = state
            if appendMessage(AppAgentMessage(role: .assistant, content: ""), toSessionID: sessionID) {
                guard let messageID = sessions.first(where: { $0.id == sessionID })?.messages.last?.id else { return }
                Task {
                    await revealAssistantMessage(sessionID: sessionID, messageID: messageID, text: state.summary)
                }
            }
        }
    }

    @MainActor
    private func applyResearchEvent(_ event: ResearchRunEvent, query: String, sessionID: String) {
        var state = researchProcesses[event.runID] ?? AppAgentResearchProcessState(runID: event.runID, query: query)
        if !state.events.contains(where: { $0.id == event.id }) {
            state.events.append(event)
            state.events.sort { $0.sequence < $1.sequence }
        }
        if let summary = event.payload?.summary, !summary.isEmpty {
            state.summary = summary
        }
        if let stats = event.payload?.stats {
            state.stats = stats
        }
        if event.type == "research.plan.created",
           let budget = researchBudget(from: event.payload) {
            state.budget = budget
        }
        if let evidence = event.payload?.evidence {
            state.evidence = evidence
        } else if let evidenceItem = event.payload?.evidenceItem {
            if let index = state.evidence.firstIndex(where: { $0.id == evidenceItem.id }) {
                state.evidence[index] = evidenceItem
            } else {
                state.evidence.append(evidenceItem)
            }
        }
        if let selectedEvidenceID = state.selectedEvidenceID,
           !state.evidence.contains(where: { $0.id == selectedEvidenceID }) {
            state.selectedEvidenceID = nil
        }
        switch event.type {
        case "research.done":
            state.status = .completed
            state.isExpanded = false
            state.answer = event.payload?.answer
            if state.summary.isEmpty {
                state.summary = researchSummary(from: state)
            }
            researchProcesses[event.runID] = state
            appendOrUpdateResearchAnswer(
                state: state,
                sessionID: sessionID,
                replaceExisting: event.payload?.retry == true
            )
        case "research.cancelled":
            state.status = .cancelled
            state.isExpanded = false
            if state.summary.isEmpty {
                state.summary = "已取消联网搜索。"
            }
            researchProcesses[event.runID] = state
        case "research.error":
            state.status = .failed
            state.isExpanded = true
            state.summary = event.payload?.summary ?? event.payload?.error.map { "联网搜索失败：\($0)" } ?? state.summary
            researchProcesses[event.runID] = state
        default:
            if state.status != .cancelling {
                state.status = .running
            }
            researchProcesses[event.runID] = state
        }
    }

    @MainActor
    private func appendOrUpdateResearchAnswer(
        state: AppAgentResearchProcessState,
        sessionID: String,
        replaceExisting: Bool
    ) {
        let answer = (state.answer ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !answer.isEmpty,
              let sessionIndex = sessions.firstIndex(where: { $0.id == sessionID }) else {
            return
        }
        let sources = state.evidence.map {
            let providers = $0.searchProviders ?? []
            let detailParts = [
                $0.domain,
                $0.sourceType,
                providers.isEmpty ? "" : "via " + providers.joined(separator: ", ")
            ].filter { !$0.isEmpty }
            return AppAgentCitationSource(
                id: "\($0.citationID ?? 0)",
                title: $0.title,
                detail: detailParts.joined(separator: " / "),
                snippet: $0.snippet ?? "",
                uri: $0.canonicalURL ?? $0.url
            )
        }
        if selectedSessionID == sessionID {
            lastSearchPerformed = true
            lastSearchQuery = state.query
            citationSources = sources
            searchChoices = []
            searchMedia = []
            searchResultSessionID = sessionID
        }
        if let messageIndex = sessions[sessionIndex].messages.firstIndex(where: {
            $0.researchRunID == state.runID && $0.kind == .text && $0.role == .assistant
        }) {
            guard replaceExisting else { return }
            sessions[sessionIndex].messages[messageIndex].content = answer
            sessions[sessionIndex].messages[messageIndex].citationSources = sources
            sessions[sessionIndex].messages[messageIndex].searchPerformed = true
            sessions[sessionIndex].messages[messageIndex].searchQuery = state.query
            sessions[sessionIndex].updatedAt = Date()
            persistSessions()
            return
        }
        let assistantMessage = AppAgentMessage(
            role: .assistant,
            content: "",
            citationSources: sources,
            searchPerformed: true,
            searchQuery: state.query,
            researchRunID: state.runID
        )
        if appendMessage(assistantMessage, toSessionID: sessionID) {
            Task {
                await revealAssistantMessage(sessionID: sessionID, messageID: assistantMessage.id, text: answer)
            }
        }
    }

    @MainActor
    public func toggleResearchProcess(_ runID: String) {
        guard var state = researchProcesses[runID] else { return }
        state.isExpanded.toggle()
        researchProcesses[runID] = state
    }

    @MainActor
    public func toggleResearchDebugPanel(_ runID: String) {
        guard var state = researchProcesses[runID] else { return }
        state.isDebugPanelVisible.toggle()
        state.isExpanded = true
        researchProcesses[runID] = state
    }

    @MainActor
    public func selectResearchEvidence(_ evidenceID: String?, runID: String) {
        guard var state = researchProcesses[runID] else { return }
        guard let evidenceID else {
            state.selectedEvidenceID = nil
            researchProcesses[runID] = state
            return
        }
        guard state.evidence.contains(where: { $0.id == evidenceID }) else { return }
        state.selectedEvidenceID = evidenceID
        state.isExpanded = true
        researchProcesses[runID] = state
    }

    @MainActor
    public func cancelResearchProcess(_ runID: String) async {
        if var state = researchProcesses[runID] {
            state.status = .cancelling
            state.summary = researchSummary(from: state, prefix: "正在取消联网搜索")
            researchProcesses[runID] = state
        }
        do {
            try await apiClient.cancelResearchRun(runID)
        } catch {
            if var state = researchProcesses[runID] {
                state.status = .running
                researchProcesses[runID] = state
            }
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func retryResearchProcess(_ runID: String) async {
        guard let state = researchProcesses[runID] else { return }
        let query = state.query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !query.isEmpty,
              let sessionID = sessionID(containingResearchRunID: runID) else { return }
        let shouldRetrySynthesis = !state.evidence.isEmpty
        do {
            errorMessage = nil
            if shouldRetrySynthesis {
                var retryState = state
                retryState.status = .running
                retryState.isExpanded = true
                retryState.summary = "正在基于已采纳证据重新综合答案。"
                researchProcesses[runID] = retryState

                let response = try await apiClient.retryResearchSynthesis(runID)
                for event in response.events {
                    applyResearchEvent(event, query: query, sessionID: sessionID)
                }
                return
            }
            let response = try await apiClient.createResearchRun(query: query, sessionID: sessionID)
            appendResearchProcess(runID: response.runID, query: query, sessionID: sessionID)
        } catch {
            if shouldRetrySynthesis, var failedState = researchProcesses[runID] {
                failedState.status = .failed
                failedState.isExpanded = true
                failedState.summary = "重新综合失败：\(error.localizedDescription)"
                researchProcesses[runID] = failedState
            }
            errorMessage = error.localizedDescription
        }
    }

    private func researchSummary(from state: AppAgentResearchProcessState) -> String {
        researchSummary(from: state, prefix: "已完成联网搜索")
    }

    private func sessionID(containingResearchRunID runID: String) -> String? {
        if let selectedSessionID,
           let selected = sessions.first(where: { $0.id == selectedSessionID }),
           selected.messages.contains(where: { $0.researchRunID == runID }) {
            return selectedSessionID
        }
        return sessions.first { session in
            session.messages.contains { $0.researchRunID == runID }
        }?.id
    }

    private func researchBudget(from payload: ResearchEventPayload?) -> AppAgentResearchBudget? {
        guard let payload else { return nil }
        let budget = AppAgentResearchBudget(
            queryCount: payload.queryCount,
            maxQueries: payload.maxQueries,
            maxSearchResults: payload.maxSearchResults,
            maxFetches: payload.maxFetches,
            maxConcurrency: payload.maxConcurrency,
            maxRunSeconds: payload.maxRunSeconds,
            maxTokens: payload.maxTokens,
            providerQuota: payload.providerQuota
        )
        return budget.hasVisibleValues ? budget : nil
    }

    private func researchSummary(from state: AppAgentResearchProcessState, prefix: String) -> String {
        if let stats = state.stats {
            return "\(prefix)：搜索 \(stats.queryCount) 组 query，发现 \(stats.searchResultCount) 条候选，读取 \(stats.fetchCount) 个网页，采纳 \(stats.acceptedEvidenceCount) 个来源，拒绝 \(stats.rejectedEvidenceCount) 个。"
        }
        let fallback = state.summary.trimmingCharacters(in: .whitespacesAndNewlines)
        if fallback.isEmpty || fallback == "正在进行联网搜索" {
            return "\(prefix)。"
        }
        return fallback
    }

    private func clearSearchChoices(inSessionID sessionID: String) {
        guard let sessionIndex = sessions.firstIndex(where: { $0.id == sessionID }) else { return }
        var changed = false
        for messageIndex in sessions[sessionIndex].messages.indices {
            if !sessions[sessionIndex].messages[messageIndex].searchChoices.isEmpty {
                sessions[sessionIndex].messages[messageIndex].searchChoices = []
                changed = true
            }
        }
        guard changed else { return }
        sessions[sessionIndex].updatedAt = Date()
        persistSessions()
    }

    @MainActor
    private func revealAssistantMessage(sessionID: String, messageID: UUID, text: String) async {
        guard !text.isEmpty else { return }
        var rendered = ""
        for character in text {
            rendered.append(character)
            if let sessionIndex = sessions.firstIndex(where: { $0.id == sessionID }),
               let messageIndex = sessions[sessionIndex].messages.firstIndex(where: { $0.id == messageID }) {
                sessions[sessionIndex].messages[messageIndex].content = rendered
                sessions[sessionIndex].updatedAt = Date()
            }
            try? await Task.sleep(nanoseconds: 14_000_000)
        }
        persistSessions()
    }

    private static func loadPersistedSessions(from url: URL) -> [AppAgentSession] {
        guard let data = try? Data(contentsOf: url) else { return [] }
        return (try? JSONDecoder.lazyTool.decode([AppAgentSession].self, from: data)) ?? []
    }

    private func persistSessions() {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(sessions) else { return }
        let directory = persistence.sessionsURL.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try? data.write(to: persistence.sessionsURL, options: .atomic)
    }

    private static func loadPersistedActionDecisions(from url: URL) -> [String: AppAgentActionDecision] {
        guard let data = try? Data(contentsOf: url) else { return [:] }
        return (try? JSONDecoder().decode([String: AppAgentActionDecision].self, from: data)) ?? [:]
    }

    private func persistActionDecisions() {
        guard let data = try? JSONEncoder().encode(actionDecisions) else { return }
        let directory = persistence.actionDecisionsURL.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try? data.write(to: persistence.actionDecisionsURL, options: .atomic)
    }

    private func actionDecisionKey(messageID: UUID, action: AppAgentAction) -> String {
        "\(messageID.uuidString)|\(action.id)"
    }

    private func seedAutomationPreviewStatesFromSessions() {
        for session in sessions {
            for message in session.messages {
                seedAutomationPreviewStates(messageID: message.id, actions: message.actions)
            }
        }
    }

    private func seedAutomationPreviewStates(messageID: UUID, actions: [AppAgentAction]) {
        for action in actions where action.type == "automation_request" {
            guard let preview = action.automationPreview else { continue }
            let key = actionDecisionKey(messageID: messageID, action: action)
            guard automationStates[key] == nil else { continue }
            automationStates[key] = AppAgentAutomationState(
                status: .ready,
                preview: preview,
                receipt: nil,
                error: nil,
                rememberForLowRisk: false
            )
        }
    }

    private static func sessionTitle(from prompt: String) -> String {
        let compact = prompt
            .replacingOccurrences(of: "\n", with: " ")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        guard !compact.isEmpty else { return "新会话" }
        if compact.count > 18 {
            return String(compact.prefix(18)) + "..."
        }
        return compact
    }
}
