import SwiftUI

public struct RuleListItem: View {
    public let rule: Rule
    public let isSelected: Bool
    public let isCollapsed: Bool
    public let onToggle: () -> Void
    public let onDelete: () -> Void
    public let onRun: (() -> Void)?

    public init(rule: Rule, isSelected: Bool, isCollapsed: Bool, onToggle: @escaping () -> Void = {}, onDelete: @escaping () -> Void = {}, onRun: (() -> Void)? = nil) {
        self.rule = rule; self.isSelected = isSelected; self.isCollapsed = isCollapsed; self.onToggle = onToggle; self.onDelete = onDelete; self.onRun = onRun
    }

    public var body: some View {
        if isCollapsed {
            Image(systemName: rule.isEnabled ? "bolt.fill" : "bolt.slash")
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(rule.isEnabled ? Theme.primary : Theme.textTertiary)
                .frame(width: 38, height: 38)
                .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                        .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
                }
                .help(rule.name)
        } else {
            HStack(spacing: 10) {
                Image(systemName: rule.isEnabled ? "bolt.fill" : "bolt.slash")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(rule.isEnabled ? Theme.primary : Theme.textTertiary)
                    .frame(width: 30, height: 30)
                    .background(rule.isEnabled ? Theme.primarySoft : Theme.hoverBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                VStack(alignment: .leading, spacing: 4) {
                    Text(rule.name)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    Text(rule.triggerSummary)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                Spacer()
                if let onRun, rule.workflowID != nil {
                    Button {
                        onRun()
                    } label: {
                        Image(systemName: "play.fill")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.primary)
                            .frame(width: 26, height: 26)
                            .background(Theme.primarySoft)
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .help("运行工作流")
                }
                Toggle("", isOn: Binding(
                    get: { rule.isEnabled },
                    set: { _ in onToggle() }
                ))
                .toggleStyle(.switch)
                .tint(Theme.success)
                .labelsHidden()
                .controlSize(.small)
            }
            .padding(.horizontal, 12)
            .frame(height: 58)
            .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
            .contextMenu {
                Button(role: .destructive) {
                    onDelete()
                } label: {
                    Label("删除规则", systemImage: "trash")
                }
            }
        }
    }
}
