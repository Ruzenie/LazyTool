import SwiftUI
import AppKit

public struct ExecutionPanel: View {
    public let discussion: Discussion
    public let appState: AppState
    @State private var selectedExecutor = "codex"
    @State private var executionWorkdir = ""
    @State private var selectedDeviceIDs: Set<String> = []
    @State private var refinedSteps: [String] = []
    @State private var isRefining = false
    @State private var isExecuting = false
    @State private var executionError: String?
    @State private var copyFeedback: String?

    public init(discussion: Discussion, appState: AppState) {
        self.discussion = discussion; self.appState = appState
    }

    public var body: some View {
        HStack(spacing: 0) {
            summaryColumn
            Rectangle()
                .fill(Theme.separator)
                .frame(width: Theme.hairline)
            executionColumn
        }
        .background(Theme.workspace)
        .onAppear {
            if refinedSteps.isEmpty {
                refinedSteps = Self.steps(from: discussion.summary)
            }
        }
    }

    private var summaryColumn: some View {
        VStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 10) {
                StatusPill(completionStatusLabel, color: completionStatusColor, icon: completionStatusIcon)
                Text(discussion.topic)
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(2)
            }
            .padding(18)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.panelBackground)
            .overlay(alignment: .bottom) {
                Rectangle()
                    .fill(Theme.separator)
                    .frame(height: Theme.hairline)
            }

            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    summarySection
                    participantsSection
                    transcriptSection
                }
                .padding(18)
            }
        }
        .frame(width: 340)
        .background(Theme.panelBackground)
    }

    private var summarySection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeader("方案总结", icon: "doc.text")
            if let summary = discussion.summary, !summary.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                MarkdownText(summary, color: Theme.textSecondary)
                    .padding(12)
                    .background(Theme.primarySoft.opacity(0.65))
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                Text("暂无方案总结")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
    }

    private var participantsSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeader("参与角色", icon: "person.2")
            ForEach(discussion.participants) { participant in
                participantRow(participant)
            }
        }
    }

    private var transcriptSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            sectionHeader("讨论记录", icon: "text.bubble")
            if discussion.messages.isEmpty {
                Text("暂无讨论记录")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                ForEach(discussion.messages) { message in
                    let participant = discussion.participants.first { $0.id == message.participantID }
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 6) {
                            Text(participant?.name ?? "未知")
                                .font(.system(size: 11, weight: .semibold))
                                .foregroundStyle(Theme.textPrimary)
                                .lineLimit(1)
                            StatusPill("第 \(message.round) 轮", color: Theme.textTertiary)
                        }
                        MarkdownText(message.content, color: Theme.textSecondary)
                            .lineLimit(5)
                    }
                    .padding(10)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                }
            }
        }
    }

    private var executionColumn: some View {
        VStack(spacing: 0) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("后续处理")
                        .font(Theme.pageTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text("保存方案、整理步骤、选择设备并下发任务")
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
            }
            .padding(.horizontal, 20)
            .padding(.vertical, 14)
            .background(Theme.panelBackground)
            .overlay(alignment: .bottom) {
                Rectangle()
                    .fill(Theme.separator)
                    .frame(height: Theme.hairline)
            }
            ScrollView {
                VStack(spacing: 16) {
                    followUpCard
                    stepCard(number: 1, title: "指派 AI 细化方案") {
                        if refinedSteps.isEmpty {
                            Button("开始细化") { refine() }
                                .buttonStyle(.borderedProminent)
                                .tint(Theme.primary)
                                .font(.system(size: 12))
                                .disabled(isRefining)
                        } else {
                            VStack(alignment: .leading, spacing: 4) {
                                ForEach(Array(refinedSteps.enumerated()), id: \.offset) { idx, step in
                                    editableStepRow(index: idx, step: step)
                                }
                                Button {
                                    refinedSteps.append("新的执行步骤")
                                } label: {
                                    HStack(spacing: 6) {
                                        Image(systemName: "plus")
                                        Text("添加步骤")
                                    }
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(Theme.primary)
                                }
                                .buttonStyle(.plain)
                            }
                            .padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Theme.raisedBackground)
                            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                        }
                    }
                    stepCard(number: 2, title: "选择托管会话") {
                        VStack(alignment: .leading, spacing: 10) {
                            HStack(spacing: 10) {
                                Text("执行器")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(Theme.textSecondary)
                                    .lineLimit(1)
                                    .fixedSize()
                                Picker("", selection: $selectedExecutor) {
                                    Text("Codex").tag("codex")
                                    Text("Claude Code").tag("claude-code")
                                    Text("OpenCode").tag("opencode")
                                }
                                .labelsHidden()
                                .pickerStyle(.segmented)
                            }

                            DirectoryPickerField("项目目录（可选）", path: $executionWorkdir)

                            if !appState.deviceVM.devices.isEmpty {
                                Text("关联目标设备（可选，仅写入指令上下文）")
                                    .font(Theme.metadataFont())
                                    .foregroundStyle(Theme.textTertiary)
                                ForEach(appState.deviceVM.devices) { device in
                                    HStack(spacing: 8) {
                                        Image(systemName: selectedDeviceIDs.contains(device.id) ? "checkmark.square.fill" : "square")
                                            .foregroundStyle(selectedDeviceIDs.contains(device.id) ? Theme.primary : Theme.border)
                                            .onTapGesture { toggleDevice(device.id) }
                                        Text(device.name)
                                            .font(.system(size: 12))
                                            .foregroundStyle(Theme.textPrimary)
                                        Spacer()
                                        StatusPill(device.isOnline ? "在线" : "离线", color: device.isOnline ? Theme.success : Theme.textTertiary)
                                    }
                                    .padding(.vertical, 4)
                                }
                            }
                        }
                    }
                    stepCard(number: 3, title: "确认并执行") {
                        Button { execute() } label: {
                            HStack {
                                if isExecuting {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: "play.fill")
                                }
                                Text(isExecuting ? "启动中" : "启动托管执行")
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(Theme.primary)
                        .disabled(isExecuting || executableSteps.isEmpty)
                        Text("将在 LazyTool Agent 会话中启动 \(selectedExecutorLabel)，并把 \(executableSteps.count) 条步骤作为初始指令。")
                            .font(Theme.metadataFont())
                            .foregroundStyle(Theme.textTertiary)
                        if let executionError {
                            Text(executionError)
                                .font(Theme.metadataFont())
                                .foregroundStyle(Theme.danger)
                        }
                    }
                }
                .padding(20)
            }
            .background(Theme.workspace)
        }
    }

    private var followUpCard: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Image(systemName: "arrow.triangle.branch")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 22, height: 22)
                    .background(Theme.primarySoft)
                    .clipShape(Circle())
                Text("讨论结束后的后续处理")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
            }
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 132), spacing: 8)], spacing: 8) {
                actionButton(title: "复制方案", icon: "doc.on.doc") {
                    copyPlan()
                }
                actionButton(title: "新建后续讨论", icon: "plus.bubble") {
                    appState.discussionVM.startNewDiscussion()
                }
                actionButton(title: "查看任务历史", icon: "clock.arrow.circlepath") {
                    appState.currentPage = .tasks
                }
            }
            if let copyFeedback {
                Text(copyFeedback)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.success)
            }
        }
        .padding(16)
        .feishuPanel(cornerRadius: Theme.cardRadius)
    }

    private func stepCard<Content: View>(number: Int, title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Text("\(number)")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(width: 22, height: 22)
                    .background(Theme.primary)
                    .clipShape(Circle())
                Text(title)
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
            }
            content()
        }
        .padding(16)
        .feishuPanel(cornerRadius: Theme.cardRadius)
    }

    private func sectionHeader(_ title: String, icon: String) -> some View {
        HStack(spacing: 6) {
            Image(systemName: icon)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.primary)
            Text(title)
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
        }
    }

    private func participantRow(_ participant: Discussion.Participant) -> some View {
        HStack(spacing: 8) {
            Circle()
                .fill(Theme.primarySoft)
                .frame(width: 26, height: 26)
                .overlay(
                    Text(String(participant.name.prefix(1)))
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(Theme.primary)
                )
            VStack(alignment: .leading, spacing: 2) {
                Text(participant.name)
                    .font(Theme.rowTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Text(participant.role)
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 12))
                .foregroundStyle(Theme.success)
        }
        .padding(10)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private func editableStepRow(index: Int, step: String) -> some View {
        HStack(spacing: 8) {
            Text("\(index + 1)")
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 18, height: 18)
                .background(Theme.hoverBackground.opacity(0.8))
                .clipShape(Circle())
            TextField("执行步骤", text: Binding(
                get: {
                    guard refinedSteps.indices.contains(index) else { return step }
                    return refinedSteps[index]
                },
                set: { value in
                    guard refinedSteps.indices.contains(index) else { return }
                    refinedSteps[index] = value
                }
            ))
            .textFieldStyle(.plain)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textPrimary)
            Button {
                removeStep(at: index)
            } label: {
                Image(systemName: "trash")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(width: 24, height: 24)
                    .background(Theme.hoverBackground.opacity(0.8))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            }
            .buttonStyle(.plain)
            .help("删除步骤")
        }
        .padding(.vertical, 3)
    }

    private func actionButton(title: String, icon: String, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .semibold))
                Text(title)
                    .lineLimit(1)
            }
            .font(.system(size: 12, weight: .medium))
            .foregroundStyle(Theme.primary)
            .padding(.horizontal, 10)
            .frame(maxWidth: .infinity)
            .frame(height: 30)
            .background(Theme.primarySoft.opacity(0.7))
            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        }
        .buttonStyle(.plain)
    }

    private func toggleDevice(_ id: String) {
        if selectedDeviceIDs.contains(id) { selectedDeviceIDs.remove(id) } else { selectedDeviceIDs.insert(id) }
    }

    private func removeStep(at index: Int) {
        guard refinedSteps.indices.contains(index) else { return }
        refinedSteps.remove(at: index)
    }

    private func refine() {
        isRefining = true
        Task {
            try await Task.sleep(for: .milliseconds(300))
            await MainActor.run {
                refinedSteps = Self.steps(from: discussion.summary)
                isRefining = false
            }
        }
    }

    private func execute() {
        Task {
            await MainActor.run {
                isExecuting = true
                executionError = nil
            }
            do {
                let session = try await appState.apiClient.startAgentSession(
                    executor: selectedExecutor,
                    workdir: executionWorkdir,
                    prompt: executionPrompt
                )
                await MainActor.run {
                    appState.hostedAgentVM.select(session)
                    appState.discussionVM.markExecuted(discussion.id)
                    appState.currentPage = .agents
                    appState.addNotification(
                        title: "讨论结果已启动托管执行",
                        message: "已创建 \(selectedExecutorLabel) 会话，实时输出会在 Agent 会话页展示。",
                        level: .success,
                        page: .agents
                    )
                }
            } catch {
                await MainActor.run {
                    executionError = error.localizedDescription
                    appState.addNotification(
                        title: "讨论结果启动失败",
                        message: error.localizedDescription,
                        level: .error,
                        page: .discussion
                    )
                }
            }
            await MainActor.run { isExecuting = false }
        }
    }

    private func copyPlan() {
        let pasteboard = NSPasteboard.general
        pasteboard.clearContents()
        pasteboard.setString(planText, forType: .string)
        copyFeedback = "方案已复制"
    }

    private var executionPrompt: String {
        """
        根据以下讨论结果执行任务。

        讨论主题：
        \(discussion.topic)

        关联目标设备：
        \(targetDeviceContext)

        最终方案：
        \(discussion.summary ?? "")

        执行步骤：
        \(executableSteps.enumerated().map { "\($0.offset + 1). \($0.element)" }.joined(separator: "\n"))
        """
    }

    private var planText: String {
        """
        \(discussion.topic)

        方案总结：
        \(discussion.summary ?? "暂无方案总结")

        执行步骤：
        \(executableSteps.enumerated().map { "\($0.offset + 1). \($0.element)" }.joined(separator: "\n"))
        """
    }

    private var executableSteps: [String] {
        refinedSteps
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    private var selectedExecutorLabel: String {
        switch selectedExecutor {
        case "claude-code": return "Claude Code"
        case "opencode": return "OpenCode"
        default: return "Codex"
        }
    }

    private var targetDeviceContext: String {
        let devices = appState.deviceVM.devices
            .filter { selectedDeviceIDs.contains($0.id) }
            .map { "\($0.name) (\($0.platform))" }
        if devices.isEmpty {
            return "未指定"
        }
        return devices.joined(separator: "、")
    }

    private var completionStatusLabel: String {
        discussion.status == .executed ? "已启动执行" : "共识已达成"
    }

    private var completionStatusColor: Color {
        discussion.status == .executed ? Theme.textTertiary : Theme.success
    }

    private var completionStatusIcon: String {
        discussion.status == .executed ? "play.circle.fill" : "checkmark.circle.fill"
    }

    private static func steps(from summary: String?) -> [String] {
        let lines = (summary ?? "")
            .split(whereSeparator: \.isNewline)
            .map { line in
                line.trimmingCharacters(in: .whitespacesAndNewlines)
                    .trimmingCharacters(in: CharacterSet(charactersIn: "-*•0123456789.、)） "))
            }
            .filter { !$0.isEmpty }
        if !lines.isEmpty {
            return Array(lines.prefix(8))
        }
        return ["根据讨论共识整理执行任务", "在目标设备上执行方案", "完成后回写任务历史和结果"]
    }
}
