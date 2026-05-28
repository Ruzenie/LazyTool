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
                .font(.system(size: 14))
                .foregroundStyle(rule.isEnabled ? Theme.primary : Theme.textTertiary)
                .frame(width: 36, height: 36)
                .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
                .cornerRadius(6)
                .help(rule.name)
        } else {
            HStack(spacing: 10) {
                Circle().fill(rule.isEnabled ? Theme.success : Theme.border).frame(width: 8, height: 8)
                VStack(alignment: .leading, spacing: 2) {
                    Text(rule.name).font(.system(size: 12, weight: .medium)).foregroundStyle(Theme.textPrimary).lineLimit(1)
                    Text(rule.triggerSummary).font(.system(size: 11)).foregroundStyle(Theme.textTertiary).lineLimit(1)
                }
                Spacer()
            }
            .padding(.horizontal, 12).padding(.vertical, 8)
            .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear).cornerRadius(6)
        }
    }
}
