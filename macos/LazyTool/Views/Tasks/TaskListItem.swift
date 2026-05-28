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
            Image(systemName: statusIcon).font(.system(size: 14)).foregroundStyle(statusColor)
                .frame(width: 36, height: 36).background(isSelected ? Theme.primary.opacity(0.06) : Color.clear).cornerRadius(6).help(task.name)
        } else {
            HStack(spacing: 10) {
                Image(systemName: statusIcon).font(.system(size: 12)).foregroundStyle(statusColor)
                VStack(alignment: .leading, spacing: 2) {
                    Text(task.name).font(.system(size: 12, weight: .medium)).foregroundStyle(Theme.textPrimary).lineLimit(1)
                    HStack(spacing: 4) {
                        Text(sourceLabel).font(.system(size: 10)).foregroundStyle(Theme.textTertiary).padding(.horizontal, 4).padding(.vertical, 1).background(Theme.background).cornerRadius(3)
                    }
                }
                Spacer()
            }.padding(.horizontal, 12).padding(.vertical, 8).background(isSelected ? Theme.primary.opacity(0.06) : Color.clear).cornerRadius(6)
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
}
