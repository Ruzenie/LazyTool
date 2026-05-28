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
            Image(systemName: statusIcon).font(.system(size: 14)).foregroundStyle(statusColor)
                .frame(width: 36, height: 36).background(isSelected ? Theme.primary.opacity(0.06) : Color.clear).cornerRadius(6).help(discussion.topic)
        } else {
            HStack(spacing: 10) {
                Image(systemName: statusIcon).font(.system(size: 12)).foregroundStyle(statusColor)
                VStack(alignment: .leading, spacing: 2) {
                    Text(discussion.topic).font(.system(size: 12, weight: .medium)).foregroundStyle(Theme.textPrimary).lineLimit(1)
                    HStack(spacing: 4) {
                        Text(statusLabel).font(.system(size: 10, weight: .medium)).foregroundStyle(statusColor).padding(.horizontal, 4).padding(.vertical, 1).background(statusColor.opacity(0.1)).cornerRadius(3)
                        Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮").font(.system(size: 10)).foregroundStyle(Theme.textTertiary)
                    }
                }
                Spacer()
            }.padding(.horizontal, 12).padding(.vertical, 8).background(isSelected ? Theme.primary.opacity(0.06) : Color.clear).cornerRadius(6)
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
