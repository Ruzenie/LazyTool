import SwiftUI

public struct ExecutionPanel: View {
    public let discussion: Discussion
    public let appState: AppState
    @State private var selectedAI: String = ""
    @State private var selectedDeviceIDs: Set<String> = []
    @State private var refinedSteps: [String] = []
    @State private var isRefining = false
    @State private var isExecuting = false
    @State private var executionError: String?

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
            if let first = discussion.participants.first {
                selectedAI = first.id
            }
            if refinedSteps.isEmpty {
                refinedSteps = Self.steps(from: discussion.summary)
            }
        }
    }

    private var summaryColumn: some View {
        VStack(alignment: .leading, spacing: 16) {
            StatusPill("共识已达成", color: Theme.success, icon: "checkmark.circle.fill")
            Text(discussion.topic)
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
            if let summary = discussion.summary {
                MarkdownText(summary, color: Theme.textSecondary)
                    .padding(12)
                    .background(Theme.primarySoft.opacity(0.65))
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
            ForEach(discussion.participants) { p in
                HStack(spacing: 8) {
                    Circle()
                        .fill(Theme.primarySoft)
                        .frame(width: 26, height: 26)
                        .overlay(
                            Text(String(p.name.prefix(1)))
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(Theme.primary)
                        )
                    VStack(alignment: .leading, spacing: 2) {
                        Text(p.name)
                            .font(Theme.rowTitleFont())
                            .foregroundStyle(Theme.textPrimary)
                        Text(p.role)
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
            Spacer()
        }
        .padding(18)
        .frame(width: 320)
        .background(Theme.panelBackground)
    }

    private var executionColumn: some View {
        VStack(spacing: 0) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("执行面板")
                        .font(Theme.pageTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text("细化方案、选择设备并下发执行")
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
                                    Text("\(idx + 1). \(step)")
                                        .font(.system(size: 12))
                                        .foregroundStyle(Theme.textSecondary)
                                }
                            }
                            .padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(Theme.raisedBackground)
                            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                        }
                    }
                    stepCard(number: 2, title: "选择目标设备") {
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
                    stepCard(number: 3, title: "确认并执行") {
                        Button { execute() } label: {
                            HStack {
                                if isExecuting {
                                    ProgressView()
                                        .controlSize(.small)
                                } else {
                                    Image(systemName: "checkmark")
                                }
                                Text(isExecuting ? "下发中" : "一键下发执行")
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 10)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(Theme.primary)
                        .disabled(isExecuting || selectedDeviceIDs.isEmpty || refinedSteps.isEmpty)
                        Text("将向 \(selectedDeviceIDs.count) 台设备下发 \(refinedSteps.count) 条指令")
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

    private func toggleDevice(_ id: String) {
        if selectedDeviceIDs.contains(id) { selectedDeviceIDs.remove(id) } else { selectedDeviceIDs.insert(id) }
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
                for deviceID in selectedDeviceIDs {
                    _ = try await appState.apiClient.createTask(
                        prompt: executionPrompt,
                        deviceID: deviceID,
                        executor: "codex"
                    )
                }
                await MainActor.run {
                    appState.discussionVM.markExecuted(discussion.id)
                    appState.currentPage = .tasks
                    appState.addNotification(
                        title: "讨论结果已下发",
                        message: "已向 \(selectedDeviceIDs.count) 台设备创建执行任务。",
                        level: .success,
                        page: .tasks
                    )
                }
                await appState.taskVM.loadTasks()
            } catch {
                await MainActor.run {
                    executionError = error.localizedDescription
                    appState.addNotification(
                        title: "讨论结果下发失败",
                        message: error.localizedDescription,
                        level: .error,
                        page: .discussion
                    )
                }
            }
            await MainActor.run { isExecuting = false }
        }
    }

    private var executionPrompt: String {
        """
        根据以下讨论结果执行任务。

        讨论主题：
        \(discussion.topic)

        最终方案：
        \(discussion.summary ?? "")

        执行步骤：
        \(refinedSteps.enumerated().map { "\($0.offset + 1). \($0.element)" }.joined(separator: "\n"))
        """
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
