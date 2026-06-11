import SwiftUI

public struct WorkflowPreviewPanel: View {
    public let plan: WorkflowPreviewPlan?

    public init(plan: WorkflowPreviewPlan?) {
        self.plan = plan
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Image(systemName: "doc.text.magnifyingglass")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text("预览")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                if let plan {
                    StatusPill("\(plan.nodes.count) 可执行", color: Theme.success)
                }
            }

            if let plan {
                if plan.nodes.isEmpty && plan.blocked.isEmpty {
                    emptyPreviewText("当前工作流没有可预览节点。")
                } else {
                    ForEach(plan.nodes) { node in
                        previewRow(
                            title: node.title,
                            subtitle: node.action.payload["capability"] ?? node.action.type,
                            icon: "checkmark.circle",
                            color: Theme.success
                        )
                    }
                    ForEach(plan.blocked) { node in
                        previewRow(
                            title: node.title,
                            subtitle: node.reason,
                            icon: "exclamationmark.triangle",
                            color: Theme.warning
                        )
                    }
                }
            } else {
                emptyPreviewText("点击预览后显示可执行动作和待配置节点。")
            }
        }
        .padding(10)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func previewRow(title: String, subtitle: String, icon: String, color: Color) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(color)
                .frame(width: 18, height: 18)

            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text(subtitle)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            Spacer(minLength: 0)
        }
        .padding(.vertical, 2)
    }

    private func emptyPreviewText(_ text: String) -> some View {
        Text(text)
            .font(.system(size: 11))
            .foregroundStyle(Theme.textTertiary)
            .fixedSize(horizontal: false, vertical: true)
    }
}
