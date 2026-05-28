import SwiftUI

public struct DiscussionListItem: View {
    public let discussion: Discussion
    public let isSelected: Bool
    public let isCollapsed: Bool

    public init(discussion: Discussion, isSelected: Bool, isCollapsed: Bool) {
        self.discussion = discussion; self.isSelected = isSelected; self.isCollapsed = isCollapsed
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
                .help(discussion.topic)
        } else {
            HStack(spacing: 10) {
                Image(systemName: statusIcon)
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(statusColor)
                    .frame(width: 30, height: 30)
                    .background(statusColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                VStack(alignment: .leading, spacing: 4) {
                    Text(discussion.topic)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        StatusPill(statusLabel, color: statusColor)
                        Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
                            .font(Theme.metadataFont())
                            .foregroundStyle(Theme.textTertiary)
                    }
                }
                Spacer()
            }
            .padding(.horizontal, 12)
            .frame(height: 62)
            .background(isSelected ? Theme.selectedBackground : Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }

    private var statusIcon: String {
        switch discussion.status { case .active: return "bubble.left.and.bubble.right"; case .consensus: return "checkmark.circle"; case .executed: return "play.circle" }
    }
    private var statusColor: Color {
        switch discussion.status { case .active: return Theme.primary; case .consensus: return Theme.success; case .executed: return Theme.textTertiary }
    }
    private var statusLabel: String {
        switch discussion.status { case .active: return "进行中"; case .consensus: return "已共识"; case .executed: return "已执行" }
    }
}
