import Foundation

@Observable
public final class HostedAgentSessionViewModel {
    public var sessions: [HostedAgentSession] = []
    public var selectedSessionID: String?
    public var selectedExecutor = "codex"
    public var selectedMode: HostedAgentSession.SessionMode = .headless
    public var draftWorkdir = ""
    public var draftPrompt = ""
    public var inputText = ""
    public var commandSuggestions: [AgentCommandSuggestion] = []
    public var isStarting = false
    public var isLoadingCommandSuggestions = false
    public var isCreatingNewSession = true
    public var errorMessage: String?

    // Cached, incrementally-rendered transcript per session. Updated by feeding
    // output deltas to a stateful renderer so the terminal screen is never
    // re-parsed from scratch on each SwiftUI body evaluation.
    public private(set) var renderedTranscripts: [String: String] = [:]
    private var renderers: [String: TerminalScreenRenderer] = [:]

    // Accumulated structured messages per headless session, built from
    // agent.message deltas and reconciled against authoritative snapshots.
    public private(set) var accumulatedMessages: [String: [AgentMessage]] = [:]

    private let apiClient: APIClient

    public init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    public var selectedSession: HostedAgentSession? {
        sessions.first { $0.id == selectedSessionID }
    }

    /// Rendered transcript for display. Reads the incrementally-maintained cache;
    /// falls back to a one-shot render if no cache exists yet (e.g. just loaded).
    public func renderedTranscript(for session: HostedAgentSession) -> String {
        if let cached = renderedTranscripts[session.id] {
            return cached
        }
        let rendered = resetRenderer(for: session.id, transcript: session.transcript)
        return rendered
    }

    private func renderer(for id: String) -> TerminalScreenRenderer {
        if let existing = renderers[id] { return existing }
        let created = TerminalScreenRenderer()
        renderers[id] = created
        return created
    }

    /// Replace the renderer state with an authoritative full transcript.
    @discardableResult
    private func resetRenderer(for id: String, transcript: String) -> String {
        let r = renderer(for: id)
        r.reset()
        let rendered = transcript.isEmpty ? "" : r.feed(transcript)
        renderedTranscripts[id] = rendered
        return rendered
    }

    private func feedDelta(_ chunk: String, for id: String) {
        guard !chunk.isEmpty else { return }
        renderedTranscripts[id] = renderer(for: id).feed(chunk)
    }

    /// Structured conversation messages for a headless session. Reads the
    /// incrementally-accumulated cache, falling back to the snapshot's messages.
    public func messages(for session: HostedAgentSession) -> [AgentMessage] {
        accumulatedMessages[session.id] ?? session.messages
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
            // REST snapshots are authoritative; rebuild renderer and message state.
            for session in sessions {
                resetRenderer(for: session.id, transcript: session.transcript)
                if session.mode == .headless {
                    accumulatedMessages[session.id] = session.messages
                }
            }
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
                prompt: draftPrompt,
                mode: selectedMode.rawValue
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
        let isHeadless = selectedSession?.mode == .headless
        // Headless turns take plain prompt text; terminal sessions need a CR to
        // submit to the TUI.
        let text = isHeadless
            ? inputText.trimmingCharacters(in: .whitespacesAndNewlines)
            : Self.terminalSubmitText(inputText)
        guard !text.isEmpty else { return }
        // Optimistically show the user's own message immediately. The backend
        // records it too but only surfaces it via full snapshots, so without this
        // the bubble would not appear until the turn ends.
        if isHeadless {
            var list = accumulatedMessages[selectedSessionID] ?? selectedSession?.messages ?? []
            list.append(AgentMessage(kind: .text, role: "user", text: text))
            accumulatedMessages[selectedSessionID] = list
        }
        do {
            let session = try await apiClient.sendAgentSessionInput(id: selectedSessionID, text: text)
            // For headless, preserve the locally-accumulated messages; the POST
            // response snapshot may lag the WS message deltas. The user message
            // itself arrives via the agent.input / agent.message stream.
            upsert(session, preserveTranscript: isHeadless)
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

    /// Sends raw, already-encoded terminal bytes (from keyboard capture) straight
    /// to the PTY without trimming or appending a carriage return — the encoder
    /// produces the exact sequence the terminal expects (arrows, Esc, Ctrl, …).
    @MainActor
    public func sendRawKey(_ bytes: String) async {
        guard let selectedSessionID, !bytes.isEmpty else { return }
        do {
            let session = try await apiClient.sendAgentSessionInput(id: selectedSessionID, text: bytes)
            // Preserve the locally-rendered transcript; the echo arrives via the
            // output stream, so we must not clobber it with the snapshot here.
            upsert(session, preserveTranscript: true)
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
            let endedIDs = sessions.filter { $0.isEnded }.map(\.id)
            sessions.removeAll { $0.isEnded }
            endedIDs.forEach(discardRenderer)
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
            discardRenderer(selectedSessionID)
            self.selectedSessionID = sessions.first?.id
            errorMessage = nil
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func discardRenderer(_ id: String) {
        renderers[id] = nil
        renderedTranscripts[id] = nil
        accumulatedMessages[id] = nil
    }

    @MainActor
    public func applyEvent(_ event: HostedAgentSessionEvent) {
        let id = event.session.id
        switch event.type {
        case "agent.output":
            // Delta append: feed only the new chunk to the stateful renderer.
            if let chunk = event.chunk { feedDelta(chunk, for: id) }
        case "agent.message":
            // Headless delta: append the single structured message.
            if let message = event.message {
                var list = accumulatedMessages[id] ?? event.session.messages
                list.append(message)
                accumulatedMessages[id] = list
            }
        case "agent.started", "agent.completed", "agent.failed", "agent.cancelled":
            // These carry an authoritative full snapshot; reset to it so any
            // dropped deltas self-heal (transcript for terminal, messages for
            // headless).
            resetRenderer(for: id, transcript: event.session.transcript)
            if event.session.mode == .headless, !event.session.messages.isEmpty {
                accumulatedMessages[id] = event.session.messages
            }
        default:
            // agent.input / agent.waiting_input carry no transcript or message body.
            break
        }
        let preserve = event.type == "agent.output" || event.type == "agent.input"
            || event.type == "agent.waiting_input" || event.type == "agent.message"
        upsert(event.session, preserveTranscript: preserve)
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

    private func upsert(_ session: HostedAgentSession, preserveTranscript: Bool = false) {
        var incoming = session
        if preserveTranscript,
           let index = sessions.firstIndex(where: { $0.id == session.id }) {
            // Delta/metadata events omit the transcript body; keep the previously
            // accumulated raw transcript so text search still works.
            incoming = session.withTranscript(sessions[index].transcript)
            // Likewise keep the accumulated structured messages for headless.
            if let messages = accumulatedMessages[session.id], !messages.isEmpty {
                incoming = incoming.withMessages(messages)
            }
        }
        if let index = sessions.firstIndex(where: { $0.id == incoming.id }) {
            sessions[index] = incoming
        } else {
            sessions.insert(incoming, at: 0)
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
