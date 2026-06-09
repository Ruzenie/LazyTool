import SwiftUI

public struct WorkflowListItem: View {
    public let workflow: Workflow
    public let isSelected: Bool
    public let isCollapsed: Bool
    public let onEdit: () -> Void
    public let onDelete: () -> Void

    public init(
        workflow: Workflow,
        isSelected: Bool,
        isCollapsed: Bool,
        onEdit: @escaping () -> Void = {},
        onDelete: @escaping () -> Void = {}
    ) {
        self.workflow = workflow
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
        self.onEdit = onEdit
        self.onDelete = onDelete
    }

    public var body: some View {
        if isCollapsed {
            Image(systemName: "point.3.connected.trianglepath.dotted")
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(statusColor)
                .frame(width: 38, height: 38)
                .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                        .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
                }
                .help(workflow.name)
        } else {
            HStack(spacing: 8) {
                Image(systemName: "point.3.connected.trianglepath.dotted")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(statusColor)
                    .frame(width: 28, height: 28)
                    .background(statusColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                VStack(alignment: .leading, spacing: 4) {
                    Text(workflow.name)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)

                    metadataBadges
                }
                .frame(minWidth: 0, maxWidth: .infinity, alignment: .leading)
                .layoutPriority(1)

                Button(action: onEdit) {
                    Image(systemName: "pencil")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 24, height: 24)
                        .background(Theme.hoverBackground.opacity(0.8))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("编辑工作流")

                Button(action: onDelete) {
                    Image(systemName: "trash")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 24, height: 24)
                        .background(Theme.hoverBackground.opacity(0.8))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("删除工作流")
            }
            .padding(.horizontal, 10)
            .frame(height: 60)
            .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }

    private var metadataBadges: some View {
        HStack(spacing: 8) {
            metadataBadge(
                icon: "point.3.connected.trianglepath.dotted",
                value: "\(workflow.nodes.count)",
                color: Theme.textTertiary,
                help: "节点数"
            )
            metadataBadge(
                icon: workflow.needsConfigCount == 0 ? "checkmark.circle" : "exclamationmark.triangle.fill",
                value: "\(workflow.needsConfigCount)",
                color: workflow.needsConfigCount == 0 ? Theme.success : Theme.warning,
                help: "待配置节点"
            )
        }
        .fixedSize(horizontal: true, vertical: false)
    }

    private func metadataBadge(icon: String, value: String, color: Color, help: String) -> some View {
        HStack(spacing: 3) {
            Image(systemName: icon)
                .font(.system(size: 10, weight: .medium))
            Text(value)
                .font(Theme.metadataFont())
                .monospacedDigit()
        }
        .foregroundStyle(color)
        .lineLimit(1)
        .help(help)
    }

    private var statusColor: Color {
        switch workflow.status {
        case .draft: return Theme.warning
        case .enabled: return Theme.success
        case .disabled: return Theme.textTertiary
        }
    }
}
