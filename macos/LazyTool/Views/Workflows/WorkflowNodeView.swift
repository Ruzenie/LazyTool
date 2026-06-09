import SwiftUI

public struct WorkflowNodeView: View {
    public let node: WorkflowNode
    public let isSelected: Bool

    public init(node: WorkflowNode, isSelected: Bool) {
        self.node = node
        self.isSelected = isSelected
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: icon)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(statusColor)
                    .frame(width: 24, height: 24)
                    .background(statusColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))

                VStack(alignment: .leading, spacing: 2) {
                    Text(node.title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)

                    Text(subtitle)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }

                Spacer(minLength: 0)
            }

            if !node.summary.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Text(node.summary)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            StatusPill(statusLabel, color: statusColor, icon: statusIcon)
        }
        .padding(10)
        .frame(width: 190)
        .frame(minHeight: 96, alignment: .topLeading)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.6) : statusColor.opacity(0.18), lineWidth: isSelected ? 1.2 : Theme.hairline)
        }
        .shadow(color: Color.black.opacity(isSelected ? 0.06 : 0.025), radius: isSelected ? 10 : 5, x: 0, y: 4)
    }

    private var icon: String {
        if let template = WorkflowNodeCatalog.template(for: node) {
            return template.icon
        }
        switch node.type {
        case .triggerManual: return "play.circle"
        case .conditionIf: return "arrow.triangle.branch"
        case .automationAction: return "bolt"
        case .agentStep: return "sparkles"
        case .searchStep: return "magnifyingglass"
        case .humanConfirm: return "checkmark.shield"
        case .outputNotify: return "bell"
        }
    }

    private var statusIcon: String {
        switch node.status {
        case .ready: return "checkmark"
        case .needsConfig: return "exclamationmark"
        case .unsupported: return "pause"
        }
    }

    private var statusLabel: String {
        switch node.status {
        case .ready: return "可运行"
        case .needsConfig: return "待配置"
        case .unsupported: return "暂不执行"
        }
    }

    private var subtitle: String {
        if let template = WorkflowNodeCatalog.template(for: node) {
            return WorkflowNodeCatalog.categoryTitle(for: template.categoryID)
        }
        return node.type.rawValue
    }

    private var statusColor: Color {
        switch node.status {
        case .ready: return Theme.success
        case .needsConfig: return Theme.warning
        case .unsupported: return Theme.textTertiary
        }
    }
}
