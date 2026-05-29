import Foundation

@Observable
public final class HostedAgentSessionViewModel {
    public var sessions: [HostedAgentSession] = []
    public var selectedSessionID: String?
    public var selectedExecutor = "codex"
    public var draftWorkdir = ""
    public var draftPrompt = ""
    public var inputText = ""
    public var commandSuggestions: [AgentCommandSuggestion] = []
    public var isStarting = false
    public var isLoadingCommandSuggestions = false
    public var isCreatingNewSession = true
    public var errorMessage: String?

    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedSession: HostedAgentSession? {
        sessions.first { $0.id == selectedSessionID }
    }

    public static func terminalSubmitText(_ text: String, allowEmpty: Bool = false) -> String {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty || allowEmpty else { return "" }
        return trimmed + "\r"
    }

    @MainActor
    public func loadSessions() async {
        do {
            sessions = try await apiClient.fetchAgentSessions()
            if !hasSelectedSession && !isCreatingNewSession {
                selectedSessionID = sessions.first?.id
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    @discardableResult
    public func startSession() async -> HostedAgentSession? {
        guard !isStarting else { return nil }
        isStarting = true
        defer { isStarting = false }
        do {
            let session = try await apiClient.startAgentSession(
                executor: selectedExecutor,
                workdir: draftWorkdir,
                prompt: draftPrompt
            )
            upsert(session)
            selectedSessionID = session.id
            isCreatingNewSession = false
            draftPrompt = ""
            errorMessage = nil
            return session
        } catch {
            errorMessage = error.localizedDescription
            return nil
        }
    }

    @MainActor
    @discardableResult
    public func startSession(executor: String, workdir: String, prompt: String = "") async -> HostedAgentSession? {
        selectedExecutor = executor
        draftWorkdir = workdir
        draftPrompt = prompt
        return await startSession()
    }

    @MainActor
    public func loadCommandSuggestions(executor: String, workdir: String) async {
        isLoadingCommandSuggestions = true
        defer { isLoadingCommandSuggestions = false }
        do {
            commandSuggestions = try await apiClient.fetchAgentCommandSuggestions(executor: executor, workdir: workdir)
        } catch {
            commandSuggestions = []
        }
    }

    public var filteredCommandSuggestions: [AgentCommandSuggestion] {
        let query = inputText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        guard query.hasPrefix("/") else { return [] }
        return commandSuggestions
            .filter { suggestion in
                suggestion.command.lowercased().contains(query)
                    || suggestion.title.lowercased().contains(query)
                    || suggestion.source.lowercased().contains(query)
            }
    }

    @MainActor
    public func sendInput() async {
        guard let selectedSessionID else { return }
        let text = Self.terminalSubmitText(inputText)
        guard !text.isEmpty else { return }
        do {
            let session = try await apiClient.sendAgentSessionInput(id: selectedSessionID, text: text)
            upsert(session)
            inputText = ""
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func sendQuickInput(_ text: String) async {
        guard let selectedSessionID else { return }
        do {
            let submittedText = Self.terminalSubmitText(text, allowEmpty: true)
            let session = try await apiClient.sendAgentSessionInput(id: selectedSessionID, text: submittedText)
            upsert(session)
            inputText = ""
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func sendCommandSuggestion(_ suggestion: AgentCommandSuggestion) async {
        await sendQuickInput(suggestion.insertText)
    }

    @MainActor
    public func applyCommandSuggestion(_ suggestion: AgentCommandSuggestion) {
        inputText = suggestion.insertText
    }

    @MainActor
    public func stopSelectedSession() async {
        guard let selectedSessionID else { return }
        do {
            let session = try await apiClient.stopAgentSession(id: selectedSessionID)
            upsert(session)
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func stopAllSessions() async {
        do {
            _ = try await apiClient.stopAllAgentSessions()
            await loadSessions()
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func clearEndedSessions() async {
        do {
            _ = try await apiClient.clearEndedAgentSessions()
            sessions.removeAll { $0.isEnded }
            if !hasSelectedSession {
                selectedSessionID = sessions.first?.id
            }
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func removeSelectedSession() async {
        guard let selectedSessionID else { return }
        do {
            _ = try await apiClient.removeAgentSession(id: selectedSessionID)
            sessions.removeAll { $0.id == selectedSessionID }
            self.selectedSessionID = sessions.first?.id
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    public func applyEvent(_ event: HostedAgentSessionEvent) {
        upsert(event.session)
        if selectedSessionID == nil && !isCreatingNewSession {
            selectedSessionID = event.session.id
        }
    }

    @MainActor
    public func select(_ session: HostedAgentSession) {
        upsert(session)
        selectedSessionID = session.id
        isCreatingNewSession = false
    }

    @MainActor
    public func selectSession(id: String) {
        selectedSessionID = id
        isCreatingNewSession = false
    }

    @MainActor
    public func beginNewSession() {
        selectedSessionID = nil
        inputText = ""
        isCreatingNewSession = true
    }

    private func upsert(_ session: HostedAgentSession) {
        if let index = sessions.firstIndex(where: { $0.id == session.id }) {
            sessions[index] = session
        } else {
            sessions.insert(session, at: 0)
        }
    }

    private var hasSelectedSession: Bool {
        guard let selectedSessionID else { return false }
        return sessions.contains { $0.id == selectedSessionID }
    }
}

private extension HostedAgentSession {
    var isEnded: Bool {
        status == .completed || status == .failed || status == .cancelled
    }
}
