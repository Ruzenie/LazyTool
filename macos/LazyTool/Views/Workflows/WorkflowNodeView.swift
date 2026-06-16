import SwiftUI

public struct WorkflowNodeView: View {
    public let node: WorkflowNode
    public let isSelected: Bool
    public let previewState: WorkflowNodePreviewState?
    public let runStatus: WorkflowRunNodeStatus?
    public let outputSummary: String
    @State private var pulseOpacity: CGFloat = 0.2

    public init(
        node: WorkflowNode,
        isSelected: Bool,
        previewState: WorkflowNodePreviewState? = nil,
        runStatus: WorkflowRunNodeStatus? = nil,
        outputSummary: String = ""
    ) {
        self.node = node
        self.isSelected = isSelected
        self.previewState = previewState
        self.runStatus = runStatus
        self.outputSummary = outputSummary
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

            if !outputSummary.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                Text(outputSummary)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(1)
            }

            HStack(spacing: 6) {
                StatusPill(statusLabel, color: statusColor, icon: statusIcon)
                if let previewState {
                    StatusPill(previewLabel(previewState), color: previewColor(previewState), icon: previewIcon(previewState))
                        .help(previewHelp(previewState))
                }
                if let runStatus {
                    StatusPill(runStatus.label, color: runStatus.color, icon: runStatus.icon)
                }
            }
        }
        .padding(10)
        .frame(width: 190)
        .frame(minHeight: 96, alignment: .topLeading)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(borderColor, lineWidth: isSelected || previewState != nil ? 1.2 : Theme.hairline)
        }
        .shadow(color: shadowColor, radius: isSelected || previewState != nil ? 10 : 5, x: 0, y: 4)
        .overlay {
            if runStatus == .running {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(Theme.primary.opacity(pulseOpacity), lineWidth: 2)
            }
        }
        .onChange(of: runStatus) { _, new in
            if new == .running {
                withAnimation(.easeInOut(duration: 0.8).repeatForever(autoreverses: true)) {
                    pulseOpacity = 0.9
                }
            } else {
                withAnimation(.easeInOut(duration: 0.2)) {
                    pulseOpacity = 0.2
                }
            }
        }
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
        case .httpRequest: return "globe"
        case .switchMulti: return "arrow.triangle.branch"
        case .dataSet: return "square.stack.3d.down.right"
        case .delay: return "clock"
        case .llmChat: return "wand.and.stars"
        case .workflowCall: return "point.3.connected.trianglepath.dotted"
        case .forEach: return "repeat"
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

    private var borderColor: Color {
        if isSelected {
            return Theme.primary.opacity(0.68)
        }
        if let previewState {
            return previewColor(previewState).opacity(0.58)
        }
        return statusColor.opacity(0.18)
    }

    private var shadowColor: Color {
        if previewState == .queued {
            return Theme.primary.opacity(0.12)
        }
        return Color.black.opacity(isSelected ? 0.06 : 0.025)
    }

    private func previewLabel(_ state: WorkflowNodePreviewState) -> String {
        switch state {
        case .queued: return "预览"
        case .blocked: return "阻塞"
        }
    }

    private func previewIcon(_ state: WorkflowNodePreviewState) -> String {
        switch state {
        case .queued: return "play.fill"
        case .blocked: return "exclamationmark"
        }
    }

    private func previewColor(_ state: WorkflowNodePreviewState) -> Color {
        switch state {
        case .queued: return Theme.primary
        case .blocked: return Theme.warning
        }
    }

    private func previewHelp(_ state: WorkflowNodePreviewState) -> String {
        switch state {
        case .queued:
            return "运行预览会执行这个节点"
        case let .blocked(reason):
            return reason.isEmpty ? "运行预览在这个节点阻塞" : reason
        }
    }
}
