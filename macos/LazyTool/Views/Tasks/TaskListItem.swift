import SwiftUI

public struct TaskListItem: View {
    public let task: TaskRecord
    public let isSelected: Bool
    public let isCollapsed: Bool

    public init(task: TaskRecord, isSelected: Bool, isCollapsed: Bool) {
        self.task = task; self.isSelected = isSelected; self.isCollapsed = isCollapsed
    }

    public var body: some View {
        if isCollapsed {
            Image(systemName: statusIcon)
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(statusColor)
                .frame(width: 38, height: 38)
                .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                        .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
                }
                .help(task.name)
        } else {
            HStack(spacing: 10) {
                Image(systemName: statusIcon)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(statusColor)
                    .frame(width: 30, height: 30)
                    .background(statusColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                VStack(alignment: .leading, spacing: 4) {
                    Text(task.name)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        StatusPill(sourceLabel, color: Theme.textTertiary)
                        Text(statusLabel)
                            .font(Theme.metadataFont())
                            .foregroundStyle(statusColor)
                    }
                }
                Spacer()
            }
            .padding(.horizontal, 12)
            .frame(height: 58)
            .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }

    private var statusIcon: String {
        switch task.status { case .running: return "arrow.triangle.2.circlepath"; case .success: return "checkmark.circle"; case .failed: return "xmark.circle" }
    }
    private var statusColor: Color {
        switch task.status { case .running: return Theme.primary; case .success: return Theme.success; case .failed: return Theme.danger }
    }
    private var sourceLabel: String {
        switch task.source { case .rule: return "规则"; case .discussion: return "讨论室"; case .manual: return "手动" }
    }
    private var statusLabel: String {
        switch task.status { case .running: return "执行中"; case .success: return "成功"; case .failed: return "失败" }
    }
}
