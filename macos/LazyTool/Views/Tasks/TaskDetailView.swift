import SwiftUI

public struct TaskDetailView: View {
    public let task: TaskRecord
    public let onDelete: () async -> Void
    @State private var isDeleteConfirmationVisible = false

    public init(task: TaskRecord, onDelete: @escaping () async -> Void = {}) {
        self.task = task
        self.onDelete = onDelete
    }

    // SwiftUI's Text becomes pathologically slow on very large strings inside a
    // nested ScrollView (megabyte-scale agent logs froze the window). Show only
    // the tail — the most recent output is what matters — and let the user know.
    private static let maxOutputChars = 20_000

    private func displayOutput(_ output: String) -> String {
        guard output.count > Self.maxOutputChars else { return output }
        return String(output.suffix(Self.maxOutputChars))
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                header
                logSection
            }
            .padding(24)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .background(Theme.workspace)
        .ltConfirmationDialog(
            "删除任务记录？",
            isPresented: $isDeleteConfirmationVisible,
            message: "只会从历史记录中删除这条任务，不会影响已经执行的结果。",
            actions: [
                LTDialogAction("删除", role: .destructive) {
                    Task { await onDelete() }
                }
            ]
        )
    }

    private var header: some View {
        HStack(alignment: .center, spacing: 12) {
            Image(systemName: statusIcon)
                .font(.system(size: 22, weight: .medium))
                .foregroundStyle(statusColor)
                .frame(width: 48, height: 48)
                .background(statusColor.opacity(0.1))
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            VStack(alignment: .leading, spacing: 6) {
                Text(task.name)
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(2)
                HStack(spacing: 6) {
                    StatusPill(statusLabel, color: statusColor)
                    StatusPill(sourceLabel, color: Theme.textTertiary)
                }
            }
            Spacer()
            Button(role: .destructive) {
                isDeleteConfirmationVisible = true
            } label: {
                Label("删除", systemImage: "trash")
                    .font(.system(size: 12, weight: .medium))
                    .padding(.horizontal, 10)
                    .frame(height: 30)
            }
            .buttonStyle(.bordered)
            .controlSize(.small)
            .help("从历史记录中删除这条任务")
        }
        .padding(18)
        .feishuPanel()
    }

    private var logSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("执行日志")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            if let output = task.output, !output.isEmpty {
                VStack(alignment: .leading, spacing: 8) {
                    if output.count > Self.maxOutputChars {
                        Text("日志较大（\(output.count) 字符），仅显示末尾 \(Self.maxOutputChars) 字符。")
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.textTertiary)
                    }
                    Text(displayOutput(output))
                        .font(.system(size: 12, design: .monospaced))
                        .textSelection(.enabled)
                        .padding(14)
                        .frame(maxWidth: .infinity, minHeight: 160, alignment: .topLeading)
                        .background(Theme.codeBackground)
                        .foregroundStyle(Theme.codeForeground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                }
            } else {
                Text("暂无执行日志")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, minHeight: 120)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
        .padding(16)
        .feishuPanel()
    }

    private var statusIcon: String {
        switch task.status {
        case .running: return "arrow.triangle.2.circlepath"
        case .success: return "checkmark.circle"
        case .failed: return "xmark.circle"
        }
    }

    private var statusColor: Color {
        switch task.status {
        case .running: return Theme.primary
        case .success: return Theme.success
        case .failed: return Theme.danger
        }
    }

    private var statusLabel: String {
        switch task.status {
        case .running: return "执行中"
        case .success: return "成功"
        case .failed: return "失败"
        }
    }

    private var sourceLabel: String {
        switch task.source {
        case .rule: return "规则"
        case .discussion: return "讨论室"
        case .manual: return "手动"
        }
    }
}
