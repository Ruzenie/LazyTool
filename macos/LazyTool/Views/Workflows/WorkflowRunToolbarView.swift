import SwiftUI

public struct WorkflowRunToolbarView: View {
    public let runs: [WorkflowRun]
    public let selectedRunID: String?
    public let onSelectRun: (String) -> Void
    public let onClearRun: () -> Void
    public let onCancelRun: () -> Void

    public init(
        runs: [WorkflowRun],
        selectedRunID: String?,
        onSelectRun: @escaping (String) -> Void,
        onClearRun: @escaping () -> Void,
        onCancelRun: @escaping () -> Void
    ) {
        self.runs = runs
        self.selectedRunID = selectedRunID
        self.onSelectRun = onSelectRun
        self.onClearRun = onClearRun
        self.onCancelRun = onCancelRun
    }

    public var body: some View {
        HStack(spacing: 6) {
            Menu {
                if runs.isEmpty {
                    Text("暂无运行记录")
                } else {
                    ForEach(runs) { run in
                        Button {
                            onSelectRun(run.id)
                        } label: {
                            Label(Self.menuLabel(for: run), systemImage: run.status.icon)
                        }
                    }
                }
            } label: {
                Label(selectedRun.map { Self.menuLabel(for: $0) } ?? "运行记录", systemImage: "clock.arrow.circlepath")
            }
            .disabled(runs.isEmpty)

            if let selectedRun {
                StatusPill(selectedRun.status.label, color: selectedRun.status.color, icon: selectedRun.status.icon)

                Button {
                    onClearRun()
                } label: {
                    Image(systemName: "eye.slash")
                }
                .help("退出运行查看")

                Button {
                    onCancelRun()
                } label: {
                    Image(systemName: "xmark.circle")
                }
                .disabled(!selectedRun.status.isCancelable)
                .help(selectedRun.status.isCancelable ? "取消当前运行" : "当前运行不可取消")
            }
        }
    }

    static func menuLabel(for run: WorkflowRun, timeZone: TimeZone = .current) -> String {
        let formatter = DateFormatter()
        formatter.locale = Locale(identifier: "zh_CN")
        formatter.timeZone = timeZone
        formatter.dateFormat = "HH:mm"

        let completedCount = run.nodes.filter { $0.status == .succeeded || $0.status == .skipped }.count
        return "\(formatter.string(from: run.createdAt)) · \(run.status.label) · \(completedCount)/\(run.nodes.count)"
    }

    private var selectedRun: WorkflowRun? {
        guard let selectedRunID else { return nil }
        return runs.first { $0.id == selectedRunID }
    }
}

extension WorkflowRunStatus {
    var label: String {
        switch self {
        case .queued: return "等待"
        case .running: return "运行中"
        case .waiting: return "待确认"
        case .succeeded: return "完成"
        case .failed: return "失败"
        case .blocked: return "阻塞"
        case .cancelled: return "取消"
        }
    }

    var icon: String {
        switch self {
        case .queued: return "clock"
        case .running: return "play.fill"
        case .waiting: return "questionmark.circle.fill"
        case .succeeded: return "checkmark.circle.fill"
        case .failed: return "xmark.octagon.fill"
        case .blocked: return "exclamationmark.triangle.fill"
        case .cancelled: return "stop.circle.fill"
        }
    }

    var color: Color {
        switch self {
        case .queued: return Theme.textTertiary
        case .running: return Theme.primary
        case .waiting: return Theme.warning
        case .succeeded: return Theme.success
        case .failed: return Theme.danger
        case .blocked: return Theme.warning
        case .cancelled: return Theme.textTertiary
        }
    }

    var isCancelable: Bool {
        switch self {
        case .queued, .running, .waiting:
            return true
        case .succeeded, .failed, .blocked, .cancelled:
            return false
        }
    }
}

extension WorkflowRunNodeStatus {
    var label: String {
        switch self {
        case .pending: return "等待"
        case .running: return "运行中"
        case .waiting: return "待确认"
        case .succeeded: return "完成"
        case .failed: return "失败"
        case .blocked: return "阻塞"
        case .skipped: return "跳过"
        case .cancelled: return "取消"
        }
    }

    var icon: String {
        switch self {
        case .pending: return "clock"
        case .running: return "play.fill"
        case .waiting: return "questionmark.circle.fill"
        case .succeeded: return "checkmark.circle.fill"
        case .failed: return "xmark.octagon.fill"
        case .blocked: return "exclamationmark.triangle.fill"
        case .skipped: return "forward.fill"
        case .cancelled: return "stop.circle.fill"
        }
    }

    var color: Color {
        switch self {
        case .pending: return Theme.textTertiary
        case .running: return Theme.primary
        case .waiting: return Theme.warning
        case .succeeded: return Theme.success
        case .failed: return Theme.danger
        case .blocked: return Theme.warning
        case .skipped: return Theme.textTertiary
        case .cancelled: return Theme.textTertiary
        }
    }
}
