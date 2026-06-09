import SwiftUI

public struct WorkflowListItem: View {
    public let workflow: Workflow
    public let isSelected: Bool
    public let isCollapsed: Bool
    public let onDelete: () -> Void

    public init(
        workflow: Workflow,
        isSelected: Bool,
        isCollapsed: Bool,
        onDelete: @escaping () -> Void = {}
    ) {
        self.workflow = workflow
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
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
            HStack(spacing: 10) {
                Image(systemName: "point.3.connected.trianglepath.dotted")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(statusColor)
                    .frame(width: 30, height: 30)
                    .background(statusColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                VStack(alignment: .leading, spacing: 4) {
                    Text(workflow.name)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)

                    Text(metadata)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }

                Spacer(minLength: 8)

                StatusPill(statusLabel, color: statusColor)

                Button(action: onDelete) {
                    Image(systemName: "trash")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 26, height: 26)
                        .background(Theme.hoverBackground.opacity(0.8))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("删除工作流")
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

    private var metadata: String {
        "\(workflow.nodes.count) 个节点 · \(workflow.needsConfigCount) 个待配置"
    }

    private var statusLabel: String {
        switch workflow.status {
        case .draft: return "草案"
        case .enabled: return "启用"
        case .disabled: return "停用"
        }
    }

    private var statusColor: Color {
        switch workflow.status {
        case .draft: return Theme.warning
        case .enabled: return Theme.success
        case .disabled: return Theme.textTertiary
        }
    }
}
