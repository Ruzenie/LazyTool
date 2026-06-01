import Foundation

public enum AppAgentMessageRole: String, Codable {
    case user
    case assistant
}

public struct AppAgentMessage: Identifiable, Equatable, Codable {
    public let id: UUID
    public let role: AppAgentMessageRole
    public var content: String
    public let createdAt: Date
    public let actions: [AppAgentAction]

    public init(
        id: UUID = UUID(),
        role: AppAgentMessageRole,
        content: String,
        createdAt: Date = Date(),
        actions: [AppAgentAction] = []
    ) {
        self.id = id
        self.role = role
        self.content = content
        self.createdAt = createdAt
        self.actions = actions
    }
}

public struct AppAgentSession: Identifiable, Equatable, Codable {
    public let id: String
    public var title: String
    public var createdAt: Date
    public var updatedAt: Date
    public var messages: [AppAgentMessage]

    public init(
        id: String = UUID().uuidString,
        title: String = "新会话",
        createdAt: Date = Date(),
        updatedAt: Date = Date(),
        messages: [AppAgentMessage] = []
    ) {
        self.id = id
        self.title = title
        self.createdAt = createdAt
        self.updatedAt = updatedAt
        self.messages = messages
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
    public var lastSearchQuery = ""

    private let apiClient: APIClient
    private let persistence: AppAgentSessionPersistence

    public init(apiClient: APIClient, persistence: AppAgentSessionPersistence = .live) {
        self.apiClient = apiClient
        self.persistence = persistence
        self.sessions = Self.loadPersistedSessions(from: persistence.sessionsURL)
        self.actionDecisions = Self.loadPersistedActionDecisions(from: persistence.actionDecisionsURL)
        self.selectedSessionID = nil
    }

    public var selectedSession: AppAgentSession? {
        guard let selectedSessionID else { return nil }
        return sessions.first { $0.id == selectedSessionID }
    }

    public var messages: [AppAgentMessage] {
        selectedSession?.messages ?? []
    }

    public func startNewSession() {
        selectedSessionID = nil
        errorMessage = nil
        lastSearchPerformed = false
        citationSources = []
        searchMedia = []
        searchChoices = []
        lastSearchQuery = ""
    }

    public func selectSession(_ id: String) {
        guard sessions.contains(where: { $0.id == id }) else { return }
        selectedSessionID = id
        errorMessage = nil
        lastSearchPerformed = false
        citationSources = []
        searchMedia = []
        searchChoices = []
        lastSearchQuery = ""
    }

    public func deleteSession(_ id: String) {
        guard let index = sessions.firstIndex(where: { $0.id == id }) else { return }
        let messageIDs = Set(sessions[index].messages.map { $0.id.uuidString })
        sessions.remove(at: index)
        actionDecisions = actionDecisions.filter { key, _ in
            guard let messageID = key.split(separator: "|").first else { return true }
            return !messageIDs.contains(String(messageID))
        }
        if selectedSessionID == id {
            selectedSessionID = nil
            lastSearchPerformed = false
            citationSources = []
            searchMedia = []
            searchChoices = []
            lastSearchQuery = ""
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
    public func send(_ text: String) async -> AppAgentResponse? {
        await send(text, appendUserMessage: true)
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
        return await send(previousUser.content, appendUserMessage: false)
    }

    public func deleteMessage(_ messageID: UUID) {
        guard let sessionIndex = selectedSessionIndex(),
              let messageIndex = sessions[sessionIndex].messages.firstIndex(where: { $0.id == messageID }) else {
            return
        }
        sessions[sessionIndex].messages.remove(at: messageIndex)
        sessions[sessionIndex].updatedAt = Date()
        actionDecisions = actionDecisions.filter { key, _ in
            guard let actionMessageID = key.split(separator: "|").first else { return true }
            return String(actionMessageID) != messageID.uuidString
        }
        persistSessions()
        persistActionDecisions()
    }

    @MainActor
    private func send(_ text: String, appendUserMessage: Bool) async -> AppAgentResponse? {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !isSending else { return nil }

        guard let sessionIndex = ensureSelectedSessionIndex() else { return nil }
        let sessionID = sessions[sessionIndex].id

        let history = sessions[sessionIndex].messages.suffix(30).map {
            AppAgentHistoryItem(role: $0.role.rawValue, content: $0.content)
        }
        if appendUserMessage {
            appendMessage(AppAgentMessage(role: .user, content: trimmed), to: sessionIndex)
            updateSessionTitleIfNeeded(at: sessionIndex, prompt: trimmed)
        }
        isSending = true
        activeSearchProgress = nil
        lastSearchPerformed = false
        citationSources = []
        searchMedia = []
        searchChoices = []
        lastSearchQuery = ""
        errorMessage = nil
        defer {
            isSending = false
            activeSearchProgress = nil
        }

        do {
            let response = try await apiClient.sendAgentMessage(trimmed, history: history)
            lastProvider = response.provider
            lastKnowledge = response.knowledge
            lastSearchPerformed = response.searchPerformed
            lastSearchQuery = response.searchPerformed ? trimmed : ""
            searchChoices = response.searchChoices
            citationSources = response.searchPerformed ? AppAgentCitationSource.sources(from: response.knowledge) : []
            if response.searchPerformed {
                searchMedia = response.needsSelection ? [] : ((try? await apiClient.querySearch(trimmed, limit: 10).media) ?? [])
            }
            if response.searchPerformed {
                activeSearchProgress = .started(
                    query: trimmed,
                    sources: citationSources.isEmpty ? [] : citationSources
                )
            }
            config = try? await apiClient.fetchAgentConfig()
            let assistantMessage = AppAgentMessage(
                role: .assistant,
                content: "",
                actions: response.actions
            )
            appendMessage(
                assistantMessage,
                to: sessionIndex
            )
            Task {
                await revealAssistantMessage(
                    sessionID: sessionID,
                    messageID: assistantMessage.id,
                    text: response.message
                )
            }
            return response
        } catch {
            errorMessage = error.localizedDescription
            let text = "我暂时无法连接应用驱动 AI：\(error.localizedDescription)"
            let assistantMessage = AppAgentMessage(role: .assistant, content: "")
            appendMessage(
                assistantMessage,
                to: sessionIndex
            )
            Task {
                await revealAssistantMessage(
                    sessionID: sessionID,
                    messageID: assistantMessage.id,
                    text: text
                )
            }
            return nil
        }
    }

    @MainActor
    public func selectSearchChoice(_ choice: SearchChoice) async {
        guard !isSending else { return }
        let query = lastSearchQuery.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !query.isEmpty,
              let sessionIndex = ensureSelectedSessionIndex() else { return }
        let sessionID = sessions[sessionIndex].id
        isSending = true
        activeSearchProgress = .pending(query: query)
        errorMessage = nil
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
            lastSearchPerformed = true
            searchChoices = []
            citationSources = AppAgentCitationSource.sources(from: result.hits)
            searchMedia = result.media
            let text = selectedChoiceAnswer(query: query, choice: choice, hits: result.hits)
            let assistantMessage = AppAgentMessage(role: .assistant, content: "")
            appendMessage(assistantMessage, to: sessionIndex)
            Task {
                await revealAssistantMessage(sessionID: sessionID, messageID: assistantMessage.id, text: text)
            }
        } catch {
            errorMessage = error.localizedDescription
            let assistantMessage = AppAgentMessage(role: .assistant, content: "")
            appendMessage(assistantMessage, to: sessionIndex)
            Task {
                await revealAssistantMessage(
                    sessionID: sessionID,
                    messageID: assistantMessage.id,
                    text: "限定到 \(choice.relativePath ?? choice.title) 后搜索失败：\(error.localizedDescription)"
                )
            }
        }
    }

    private func selectedSessionIndex() -> Int? {
        guard let selectedSessionID else { return nil }
        return sessions.firstIndex { $0.id == selectedSessionID }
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

    private func updateSessionTitleIfNeeded(at index: Int, prompt: String) {
        guard sessions.indices.contains(index), sessions[index].title == "新会话" else { return }
        sessions[index].title = Self.sessionTitle(from: prompt)
        persistSessions()
    }

    private func selectedChoiceAnswer(query: String, choice: SearchChoice, hits: [SearchHit]) -> String {
        guard !hits.isEmpty else {
            return "已限定到 \(choice.relativePath ?? choice.title)，但没有找到足够证据。"
        }
        var lines = [
            "已限定到 \(choice.relativePath ?? choice.title)。"
        ]
        for (index, hit) in hits.prefix(4).enumerated() {
            let label = hit.relativePath ?? hit.title
            lines.append("[\(index + 1)] \(label)：\(hit.snippet)")
        }
        return lines.joined(separator: "\n")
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
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return (try? decoder.decode([AppAgentSession].self, from: data)) ?? []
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
