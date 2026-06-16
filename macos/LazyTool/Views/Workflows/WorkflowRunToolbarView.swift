import SwiftUI

public struct WorkflowRunToolbarView: View {
    public let runs: [WorkflowRun]
    public let selectedRunID: String?
    public let onShowHistory: () -> Void

    public init(
        runs: [WorkflowRun],
        selectedRunID: String?,
        onShowHistory: @escaping () -> Void
    ) {
        self.runs = runs
        self.selectedRunID = selectedRunID
        self.onShowHistory = onShowHistory
    }

    public var body: some View {
        ZStack(alignment: .topTrailing) {
            Button {
                onShowHistory()
            } label: {
                Image(systemName: "clock.arrow.circlepath")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                    .frame(width: 32, height: 32)
                    .background(Theme.hoverBackground.opacity(0.4))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
            .buttonStyle(.plain)
            .help("运行记录")
            .frame(width: 32, height: 32)

            if !runs.isEmpty {
                Circle()
                    .fill(selectedRun?.status.color ?? Theme.primary)
                    .frame(width: 8, height: 8)
                    .offset(x: 4, y: -4)
            }
        }
    }

    private var selectedRun: WorkflowRun? {
        guard let selectedRunID else { return nil }
        return runs.first { $0.id == selectedRunID }
    }

    public static func menuLabel(for run: WorkflowRun, timeZone: TimeZone) -> String {
        let formatter = DateFormatter()
        formatter.timeZone = timeZone
        formatter.dateFormat = "HH:mm"
        let time = formatter.string(from: run.createdAt)
        let total = run.nodes.count
        let completed = run.nodes.filter { $0.status == .succeeded }.count
        return "\(time) · \(run.status.label) · \(completed)/\(total)"
    }
}
