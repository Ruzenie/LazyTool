import SwiftUI

public struct WorkflowRunHistorySheet: View {
    public let runs: [WorkflowRun]
    public let selectedRunID: String?
    public let onSelectRun: (String) -> Void
    public let onClearRun: () -> Void
    public let onCancelRun: () -> Void

    @Environment(\.dismiss) private var dismiss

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
        VStack(spacing: 0) {
            HStack {
                Text("运行记录")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                Button("关闭") { dismiss() }
                    .buttonStyle(.borderless)
                    .controlSize(.small)
            }
            .padding(.horizontal, 16)
            .padding(.vertical, 12)

            Divider()

            if runs.isEmpty {
                Spacer()
                Text("暂无运行记录")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textSecondary)
                Spacer()
            } else {
                List {
                    ForEach(runs) { run in
                        runRow(run)
                    }
                }
                .listStyle(.plain)
                .scrollContentBackground(.hidden)
            }
        }
        .frame(width: 360, height: 480)
        .background(Theme.panelBackground)
    }

    private func runRow(_ run: WorkflowRun) -> some View {
        let completedCount = run.nodes.filter { $0.status == .succeeded || $0.status == .skipped }.count
        let isSelected = selectedRunID == run.id

        return HStack(spacing: 10) {
            Image(systemName: run.status.icon)
                .foregroundStyle(run.status.color)
                .font(.system(size: 14, weight: .medium))
                .frame(width: 20)

            VStack(alignment: .leading, spacing: 2) {
                Text("\(run.status.label) · \(completedCount)/\(run.nodes.count)")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Text(run.createdAt, style: .time)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }

            Spacer()

            HStack(spacing: 6) {
                if isSelected {
                    Button {
                        onClearRun()
                        dismiss()
                    } label: {
                        Image(systemName: "eye.slash")
                            .font(.system(size: 11))
                    }
                    .buttonStyle(.borderless)
                    .controlSize(.small)
                    .help("退出查看")
                }

                if run.status.isCancelable {
                    Button {
                        onCancelRun()
                        dismiss()
                    } label: {
                        Image(systemName: "xmark.circle")
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.danger)
                    }
                    .buttonStyle(.borderless)
                    .controlSize(.small)
                    .help("取消运行")
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .contentShape(Rectangle())
        .onTapGesture {
            onSelectRun(run.id)
            dismiss()
        }
        .background(isSelected ? Theme.primarySoft : Color.clear)
    }
}
