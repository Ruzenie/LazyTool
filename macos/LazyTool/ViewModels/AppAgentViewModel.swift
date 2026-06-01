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
    public var activeSearchProgress: AppAgentSearchProgress?
    public var config: AppAgentConfig?

    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
        self.sessions = Self.loadPersistedSessions()
        self.actionDecisions = Self.loadPersistedActionDecisions()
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
    }

    public func selectSession(_ id: String) {
        guard sessions.contains(where: { $0.id == id }) else { return }
        selectedSessionID = id
        errorMessage = nil
        lastSearchPerformed = false
        citationSources = []
        searchMedia = []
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
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, !isSending else { return nil }

        guard let sessionIndex = ensureSelectedSessionIndex() else { return nil }
        let sessionID = sessions[sessionIndex].id

        let history = sessions[sessionIndex].messages.suffix(30).map {
            AppAgentHistoryItem(role: $0.role.rawValue, content: $0.content)
        }
        let wantsSearch = AppAgentSearchIntent.shouldSearch(trimmed)
        appendMessage(AppAgentMessage(role: .user, content: trimmed), to: sessionIndex)
        updateSessionTitleIfNeeded(at: sessionIndex, prompt: trimmed)
        isSending = true
        activeSearchProgress = wantsSearch ? .pending(query: trimmed) : nil
        lastSearchPerformed = false
        citationSources = []
        searchMedia = []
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
            citationSources = response.searchPerformed ? AppAgentCitationSource.sources(from: response.knowledge) : []
            if response.searchPerformed {
                searchMedia = (try? await apiClient.querySearch(trimmed, limit: 10).media) ?? []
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

    private static func loadPersistedSessions() -> [AppAgentSession] {
        guard let data = try? Data(contentsOf: sessionsURL) else { return [] }
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        return (try? decoder.decode([AppAgentSession].self, from: data)) ?? []
    }

    private func persistSessions() {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(sessions) else { return }
        let directory = Self.sessionsURL.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try? data.write(to: Self.sessionsURL, options: .atomic)
    }

    private static func loadPersistedActionDecisions() -> [String: AppAgentActionDecision] {
        guard let data = try? Data(contentsOf: actionDecisionsURL) else { return [:] }
        return (try? JSONDecoder().decode([String: AppAgentActionDecision].self, from: data)) ?? [:]
    }

    private func persistActionDecisions() {
        guard let data = try? JSONEncoder().encode(actionDecisions) else { return }
        let directory = Self.actionDecisionsURL.deletingLastPathComponent()
        try? FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try? data.write(to: Self.actionDecisionsURL, options: .atomic)
    }

    private static var sessionsURL: URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return base.appendingPathComponent("LazyTool", isDirectory: true)
            .appendingPathComponent("agent_sessions.json")
    }

    private static var actionDecisionsURL: URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return base.appendingPathComponent("LazyTool", isDirectory: true)
            .appendingPathComponent("agent_action_decisions.json")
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
