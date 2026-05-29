import SwiftUI

public struct HostedAgentSessionsView: View {
    @Bindable public var viewModel: HostedAgentSessionViewModel
    public let selectedLocalAgentProcess: Device.RunningProcess?
    public let onHostAgentProcess: (Device.RunningProcess) -> Void
    public let onCreateNewSession: () -> Void
    public let onRefreshLocalAgents: () async -> Void
    @State private var isRemoveConfirmationVisible = false
    @State private var isTerminalFocused = false

    public init(
        viewModel: HostedAgentSessionViewModel,
        selectedLocalAgentProcess: Device.RunningProcess? = nil,
        onHostAgentProcess: @escaping (Device.RunningProcess) -> Void = { _ in },
        onCreateNewSession: @escaping () -> Void = {},
        onRefreshLocalAgents: @escaping () async -> Void = {}
    ) {
        self.viewModel = viewModel
        self.selectedLocalAgentProcess = selectedLocalAgentProcess
        self.onHostAgentProcess = onHostAgentProcess
        self.onCreateNewSession = onCreateNewSession
        self.onRefreshLocalAgents = onRefreshLocalAgents
    }

    public var body: some View {
        VStack(spacing: 0) {
            header
            if selectedLocalAgentProcess != nil {
                transcriptColumn
            } else {
                HStack(spacing: 0) {
                    controlColumn
                    Rectangle()
                        .fill(Theme.separator)
                        .frame(width: Theme.hairline)
                    transcriptColumn
                }
            }
        }
        .background(Theme.workspace)
        .task {
            await viewModel.loadSessions()
            await onRefreshLocalAgents()
        }
        .task(id: commandSuggestionContext) {
            await loadCommandSuggestionsForCurrentContext()
        }
        .confirmationDialog("移除托管会话？", isPresented: $isRemoveConfirmationVisible) {
            Button("移除", role: .destructive) {
                Task { await viewModel.removeSelectedSession() }
            }
            Button("取消", role: .cancel) {}
        } message: {
            Text("只会从 LazyTool 的会话列表移除记录，不会删除项目文件。")
        }
    }

    private var header: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text("Agent 会话")
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Text("由 LazyTool 托管 Codex / Claude Code 的输入输出")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            Button {
                onCreateNewSession()
            } label: {
                Label("新建", systemImage: "plus")
                    .font(.system(size: 12, weight: .medium))
                    .padding(.horizontal, 10)
                    .frame(height: 30)
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.small)
            .tint(Theme.primary)
            .disabled(viewModel.isCreatingNewSession && selectedLocalAgentProcess == nil)
            .help("新建托管会话")
            headerButton(title: "停止全部", systemImage: "stop.fill", help: "停止全部运行中的会话", disabled: !hasRunningSessions) {
                Task { await viewModel.stopAllSessions() }
            }
            headerButton(title: "清理结束", systemImage: "trash", help: "清理已结束会话", disabled: !hasEndedSessions) {
                Task { await viewModel.clearEndedSessions() }
            }
            Button {
                Task {
                    await viewModel.loadSessions()
                    await onRefreshLocalAgents()
                }
            } label: {
                Label("刷新", systemImage: "arrow.clockwise")
                    .font(.system(size: 12, weight: .medium))
                    .padding(.horizontal, 10)
                    .frame(height: 30)
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .help("刷新会话")
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 14)
        .background(Theme.panelBackground)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private var controlColumn: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                if shouldShowCreateForm {
                    section("新建托管会话", icon: "plus.app") {
                    HStack(spacing: 10) {
                        Text("执行器")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textSecondary)
                            .lineLimit(1)
                            .fixedSize()
                        Picker("", selection: $viewModel.selectedExecutor) {
                            Text("Codex").tag("codex")
                            Text("Claude Code").tag("claude-code")
                            Text("OpenCode").tag("opencode")
                        }
                        .labelsHidden()
                        .pickerStyle(.segmented)
                    }

                    HStack(spacing: 10) {
                        Text("模式")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textSecondary)
                            .lineLimit(1)
                            .fixedSize()
                        Picker("", selection: $viewModel.selectedMode) {
                            Text("对话").tag(HostedAgentSession.SessionMode.headless)
                            Text("终端").tag(HostedAgentSession.SessionMode.terminal)
                        }
                        .labelsHidden()
                        .pickerStyle(.segmented)
                    }
                    Text(viewModel.selectedMode == .headless
                         ? "结构化对话:消息气泡 + 工具卡片,适合日常任务。"
                         : "原始终端:完整 TUI 输出,适合交互式调试。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)

                    DirectoryPickerField("项目目录，例如 /Users/me/code/project", path: $viewModel.draftWorkdir)

                    TextField("初始指令", text: $viewModel.draftPrompt, axis: .vertical)
                        .textFieldStyle(.plain)
                        .font(.system(size: 12))
                        .lineLimit(3...6)
                        .padding(10)
                        .background(Theme.raisedBackground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))

                    Button {
                        Task { await viewModel.startSession() }
                    } label: {
                        HStack {
                            if viewModel.isStarting {
                                ProgressView()
                                    .controlSize(.small)
                            } else {
                                Image(systemName: "play.fill")
                            }
                            Text(viewModel.isStarting ? "启动中" : "启动会话")
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 9)
                    }
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .disabled(viewModel.isStarting)
                    }
                }

                if selectedLocalAgentProcess == nil, let session = viewModel.selectedSession {
                    section("当前会话", icon: "terminal") {
                        metadataRow("执行器", session.executor)
                        metadataRow("模式", session.mode == .headless ? "对话" : "终端")
                        metadataRow("PID", "\(session.pid)")
                        metadataRow("状态", statusLabel(session.status))
                        metadataRow("目录", session.workdir.isEmpty ? "未指定" : session.workdir)

                        if session.waitingInput {
                            VStack(alignment: .leading, spacing: 8) {
                                StatusPill("等待确认", color: Theme.warning, icon: "questionmark.circle.fill")
                                if !session.displayLastPrompt.isEmpty {
                                    confirmationPromptView(session.displayLastPrompt)
                                }
                                HStack(spacing: 10) {
                                    quickInputButton("确认", value: "y")
                                    quickInputButton("拒绝", value: "n")
                                    quickInputButton("回车", value: "")
                                }
                            }
                            .padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Theme.warning.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                        }

                        if session.mode != .headless, !viewModel.commandSuggestions.isEmpty {
                            VStack(alignment: .leading, spacing: 8) {
                                HStack {
                                    Text("原生命令")
                                        .font(Theme.metadataFont())
                                        .foregroundStyle(Theme.textTertiary)
                                    Spacer()
                                    Text("来自原生 CLI / 本地文件")
                                        .font(.system(size: 10))
                                        .foregroundStyle(Theme.textTertiary)
                                }
                                LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 8) {
                                    ForEach(Array(viewModel.commandSuggestions.prefix(6))) { suggestion in
                                        nativeCommandButton(suggestion)
                                    }
                                }
                            }
                            .disabled(!session.isRunning)
                        }

                        TextField(session.mode == .headless ? "输入消息，回车发送给助手" : "发送给当前会话", text: $viewModel.inputText, axis: .vertical)
                            .textFieldStyle(.plain)
                            .font(.system(size: 12))
                            .lineLimit(2...5)
                            .padding(10)
                            .background(Theme.raisedBackground)
                            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                            .disabled(!session.acceptsInput)

                        // Slash-command suggestions are TUI-only concepts (built-in
                        // commands like /plugin, plus file-backed templates the TUI
                        // expands). In headless mode the agent runs via `exec`, where
                        // a leading "/..." is just literal prompt text and these
                        // commands are unavailable — so only surface them in terminal
                        // mode to avoid suggesting things that don't work.
                        if session.mode != .headless, !viewModel.filteredCommandSuggestions.isEmpty {
                            commandCompletionList
                        }

                        HStack(spacing: 10) {
                            Button {
                                Task { await viewModel.sendInput() }
                            } label: {
                                Label("发送", systemImage: "paperplane.fill")
                                    .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.borderedProminent)
                            .tint(Theme.primary)
                            .disabled(!session.acceptsInput || viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)

                            Button {
                                Task { await viewModel.stopSelectedSession() }
                            } label: {
                                Label("停止", systemImage: "stop.fill")
                                    .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.bordered)
                            .disabled(!session.isRunning)

                            Button {
                                isRemoveConfirmationVisible = true
                            } label: {
                                Label("移除", systemImage: "trash")
                                    .frame(maxWidth: .infinity)
                            }
                            .buttonStyle(.bordered)
                            .disabled(session.isRunning)
                        }
                    }
                }

                if let error = viewModel.errorMessage {
                    Text(error)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.danger)
                        .padding(12)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Theme.danger.opacity(0.08))
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                }
            }
            .padding(20)
        }
        .frame(width: 360)
        .background(Theme.panelBackground)
    }

    private var transcriptColumn: some View {
        VStack(spacing: 0) {
            if let process = selectedLocalAgentProcess {
                ExternalAgentProcessDetail(process: process) {
                    onHostAgentProcess(process)
                }
            } else if let session = viewModel.selectedSession {
                if session.mode == .headless {
                    AgentConversationView(messages: viewModel.messages(for: session), isThinking: session.processing)
                } else {
                    terminalSurface(for: session)
                }
            } else {
                EmptyStateView(
                    icon: "terminal",
                    title: "还没有托管会话",
                    message: "启动 Codex 或 Claude Code 后，输出会实时显示在这里。"
                )
            }
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private func transcriptText(for session: HostedAgentSession) -> String {
        viewModel.renderedTranscript(for: session)
    }

    // Terminal output plus a keyboard-capture overlay. Clicking the area grabs
    // focus so physical keys (arrows, Esc, Tab, Ctrl, …) are encoded and sent to
    // the PTY — needed to drive interactive menus like codex's /plugin picker.
    @ViewBuilder
    private func terminalSurface(for session: HostedAgentSession) -> some View {
        ZStack(alignment: .topLeading) {
            ScrollView {
                Text(transcriptText(for: session).isEmpty ? "等待输出..." : transcriptText(for: session))
                    .font(.system(.body, design: .monospaced))
                    .foregroundStyle(Theme.textPrimary)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .topLeading)
                    .padding(18)
            }
            .background(Theme.workspace)

            if session.acceptsInput {
                TerminalKeyCaptureView(
                    isFocused: isTerminalFocused,
                    onKey: { bytes in Task { await viewModel.sendRawKey(bytes) } },
                    onFocusChange: { isTerminalFocused = $0 }
                )
            }
        }
        .contentShape(Rectangle())
        .onTapGesture {
            if session.acceptsInput { isTerminalFocused = true }
        }
        .overlay(alignment: .topTrailing) {
            terminalFocusBadge
                .padding(10)
                .onTapGesture { isTerminalFocused.toggle() }
        }
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isTerminalFocused ? Theme.primary : Color.clear, lineWidth: 2)
        }
        .onChange(of: viewModel.selectedSessionID) { _, _ in
            isTerminalFocused = false
        }
    }

    private var terminalFocusBadge: some View {
        Group {
            if isTerminalFocused {
                Label("键盘已接管 · 方向键/Enter/Esc 直接操作", systemImage: "keyboard.fill")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.primary)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(Theme.primary.opacity(0.12))
                    .clipShape(Capsule())
            } else {
                Label("点击此处用键盘操作终端", systemImage: "keyboard")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(Theme.raisedBackground)
                    .clipShape(Capsule())
            }
        }
    }

    private func section<Content: View>(_ title: String, icon: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text(title)
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
            }
            content()
        }
        .padding(16)
        .feishuPanel(cornerRadius: Theme.cardRadius)
    }

    private func metadataRow(_ label: String, _ value: String) -> some View {
        HStack(spacing: 8) {
            Text(label)
                .font(Theme.metadataFont())
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 48, alignment: .leading)
            Text(value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
            Spacer(minLength: 0)
        }
    }

    private func headerButton(title: String, systemImage: String, help: String, disabled: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Label(title, systemImage: systemImage)
                .font(.system(size: 12, weight: .medium))
                .padding(.horizontal, 10)
                .frame(height: 30)
        }
        .buttonStyle(.bordered)
        .controlSize(.small)
        .disabled(disabled)
        .help(help)
    }

    private func quickInputButton(_ title: String, value: String) -> some View {
        Button {
            Task { await viewModel.sendQuickInput(value) }
        } label: {
            Text(title)
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(.bordered)
    }

    private func confirmationPromptView(_ prompt: String) -> some View {
        ScrollView {
            Text(prompt)
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(Theme.textPrimary)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .topLeading)
                .padding(10)
        }
        .frame(maxHeight: 170)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.warning.opacity(0.25), lineWidth: Theme.hairline)
        }
    }

    private var commandCompletionList: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 6) {
                ForEach(viewModel.filteredCommandSuggestions) { suggestion in
                    Button {
                        viewModel.applyCommandSuggestion(suggestion)
                    } label: {
                        commandSuggestionRow(suggestion)
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(8)
        }
        .frame(maxHeight: 190)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func nativeCommandButton(_ suggestion: AgentCommandSuggestion) -> some View {
        Button {
            Task { await viewModel.sendCommandSuggestion(suggestion) }
        } label: {
            VStack(alignment: .leading, spacing: 3) {
                Text(suggestion.command)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(suggestion.source)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.vertical, 7)
            .padding(.horizontal, 8)
        }
        .buttonStyle(.bordered)
        .help("发送 \(suggestion.insertText)")
    }

    private func commandSuggestionRow(_ suggestion: AgentCommandSuggestion) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Text(suggestion.command)
                .font(.system(size: 12, weight: .semibold, design: .monospaced))
                .foregroundStyle(Theme.primary)
                .frame(width: 92, alignment: .leading)
            VStack(alignment: .leading, spacing: 2) {
                Text(suggestion.description.isEmpty ? suggestion.title : suggestion.description)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(2)
                Text(suggestion.source)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            Spacer(minLength: 0)
        }
        .padding(.vertical, 6)
        .padding(.horizontal, 8)
        .background(Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    private func statusLabel(_ status: HostedAgentSession.SessionStatus) -> String {
        if viewModel.selectedSession?.waitingInput == true {
            return "等待确认"
        }
        switch status {
        case .starting: return "启动中"
        case .running: return "运行中"
        case .completed: return "已完成"
        case .failed: return "失败"
        case .cancelled: return "已停止"
        }
    }

    private var hasRunningSessions: Bool {
        viewModel.sessions.contains { $0.isRunning }
    }

    private var hasEndedSessions: Bool {
        viewModel.sessions.contains { $0.isEnded }
    }

    private var shouldShowCreateForm: Bool {
        selectedLocalAgentProcess == nil && (viewModel.isCreatingNewSession || viewModel.selectedSession == nil)
    }

    private var commandSuggestionContext: String {
        if let session = viewModel.selectedSession {
            return "\(session.executor)|\(session.workdir)"
        }
        return "\(viewModel.selectedExecutor)|\(viewModel.draftWorkdir)"
    }

    @MainActor
    private func loadCommandSuggestionsForCurrentContext() async {
        if let session = viewModel.selectedSession {
            await viewModel.loadCommandSuggestions(executor: session.executor, workdir: session.workdir)
        } else if viewModel.isCreatingNewSession {
            await viewModel.loadCommandSuggestions(executor: viewModel.selectedExecutor, workdir: viewModel.draftWorkdir)
        }
    }
}

private extension HostedAgentSession {
    var isRunning: Bool {
        status == .starting || status == .running
    }

    var isEnded: Bool {
        status == .completed || status == .failed || status == .cancelled
    }

    /// Whether the input composer should accept new text. Terminal sessions only
    /// accept input while running; headless sessions can take a follow-up turn
    /// even after the previous turn completed (the backend resumes them).
    var acceptsInput: Bool {
        if mode == .headless {
            return status != .cancelled
        }
        return isRunning
    }
}

struct ExternalAgentProcessListItem: View {
    let process: Device.RunningProcess
    let isSelected: Bool
    let isCollapsed: Bool

    init(process: Device.RunningProcess, isSelected: Bool, isCollapsed: Bool) {
        self.process = process
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
    }

    var body: some View {
        HStack(spacing: isCollapsed ? 0 : 10) {
            Image(systemName: executorIcon)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: isCollapsed ? 38 : 30, height: isCollapsed ? 38 : 30)
                .background(isSelected ? Theme.selectedBackground : Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: isCollapsed ? Theme.cardRadius : 8, style: .continuous))

            if !isCollapsed {
                VStack(alignment: .leading, spacing: 4) {
                    Text(process.name)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        StatusPill("外部进程", color: Theme.warning)
                        Text(workingDirLabel)
                            .font(Theme.metadataFont())
                            .foregroundStyle(hasWorkingDir ? Theme.textTertiary : Theme.warning)
                            .lineLimit(1)
                            .truncationMode(.middle)
                    }
                }
                Spacer(minLength: 0)
            }
        }
        .padding(.horizontal, isCollapsed ? 0 : 12)
        .frame(height: isCollapsed ? 38 : 62)
        .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
        }
        .help("\(process.name) · PID \(process.pid)")
    }

    private var executorIcon: String {
        let value = "\(process.name) \(process.command) \(process.args)".lowercased()
        if value.contains("claude") {
            return "curlybraces"
        }
        if value.contains("opencode") {
            return "chevron.left.forwardslash.chevron.right"
        }
        return "terminal"
    }

    private var hasWorkingDir: Bool {
        process.workingDir?.isEmpty == false
    }

    private var workingDirLabel: String {
        if let workingDir = process.workingDir, !workingDir.isEmpty {
            return workingDir
        }
        return "目录未探测到"
    }
}

private struct ExternalAgentProcessDetail: View {
    let process: Device.RunningProcess
    let onHost: () -> Void

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 10) {
                    HStack(spacing: 10) {
                        Image(systemName: "sparkles")
                            .font(.system(size: 16, weight: .semibold))
                            .foregroundStyle(Theme.primary)
                            .frame(width: 36, height: 36)
                            .background(Theme.primarySoft)
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                        VStack(alignment: .leading, spacing: 3) {
                            Text(process.name)
                                .font(.system(size: 18, weight: .semibold))
                                .foregroundStyle(Theme.textPrimary)
                            Text("PID \(process.pid) · 外部 Agent 进程")
                                .font(Theme.metadataFont())
                                .foregroundStyle(Theme.textTertiary)
                        }
                    }

                    Text("LazyTool 已识别到这个进程和它的项目目录，但不能接管当前终端里已经运行的会话输入输出。可以用同一目录启动一个新的 LazyTool 托管会话，后续输入、输出、停止和历史记录才会由 LazyTool 管理。")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(18)
                .feishuPanel(cornerRadius: Theme.cardRadius)

                VStack(alignment: .leading, spacing: 12) {
                    Text("进程信息")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    detailRow("项目目录", workingDirLabel)
                    detailRow("命令", process.command)
                    detailRow("参数", process.args.isEmpty ? "无" : process.args)
                    detailRow("CPU / MEM", "\(formatPercent(process.cpuPercent)) / \(formatPercent(process.memoryPercent))")
                }
                .padding(18)
                .feishuPanel(cornerRadius: Theme.cardRadius)

                Button {
                    onHost()
                } label: {
                    Label("用此目录启动托管会话", systemImage: "play.fill")
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 10)
                }
                .buttonStyle(.borderedProminent)
                .tint(Theme.primary)
                .disabled(!hasWorkingDir)
                .help(hasWorkingDir ? "预填执行器和项目目录" : "缺少可用项目目录")
            }
            .padding(20)
        }
        .background(Theme.workspace)
    }

    private func detailRow(_ label: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(label)
                .font(Theme.metadataFont())
                .foregroundStyle(Theme.textTertiary)
            Text(value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .textSelection(.enabled)
                .lineLimit(4)
                .truncationMode(.middle)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var hasWorkingDir: Bool {
        process.workingDir?.isEmpty == false
    }

    private var workingDirLabel: String {
        if let workingDir = process.workingDir, !workingDir.isEmpty {
            return workingDir
        }
        return "目录未探测到"
    }

    private func formatPercent(_ value: Double) -> String {
        String(format: "%.1f%%", value)
    }
}
