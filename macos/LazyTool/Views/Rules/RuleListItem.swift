import SwiftUI

public struct RuleListItem: View {
    public let rule: Rule
    public let isSelected: Bool
    public let isCollapsed: Bool

    public init(rule: Rule, isSelected: Bool, isCollapsed: Bool) {
        self.rule = rule; self.isSelected = isSelected; self.isCollapsed = isCollapsed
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
                StatusPill(
                    rule.isEnabled ? "启用" : "停用",
                    color: rule.isEnabled ? Theme.success : Theme.textTertiary
                )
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
}
