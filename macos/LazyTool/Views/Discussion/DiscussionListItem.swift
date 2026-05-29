import SwiftUI

public struct DiscussionListItem: View {
    public let discussion: Discussion
    public let isSelected: Bool
    public let isCollapsed: Bool
    public let onRename: (String) -> Void
    public let onDelete: () -> Void
    @State private var isRenaming = false
    @State private var draftTopic = ""

    public init(
        discussion: Discussion,
        isSelected: Bool,
        isCollapsed: Bool,
        onRename: @escaping (String) -> Void = { _ in },
        onDelete: @escaping () -> Void = {}
    ) {
        self.discussion = discussion
        self.isSelected = isSelected
        self.isCollapsed = isCollapsed
        self.onRename = onRename
        self.onDelete = onDelete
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
                    if isRenaming {
                        TextField("讨论名称", text: $draftTopic)
                            .textFieldStyle(.plain)
                            .font(Theme.rowTitleFont())
                            .foregroundStyle(Theme.textPrimary)
                            .onSubmit(commitRename)
                    } else {
                        Text(discussion.topic)
                            .font(Theme.rowTitleFont())
                            .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                            .lineLimit(1)
                    }
                    HStack(spacing: 4) {
                        StatusPill(statusLabel, color: statusColor)
                        Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
                            .font(Theme.metadataFont())
                            .foregroundStyle(Theme.textTertiary)
                    }
                }
                Spacer(minLength: 0)
                if !isRenaming {
                    Button {
                        draftTopic = discussion.topic
                        isRenaming = true
                    } label: {
                        Image(systemName: "pencil")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.textTertiary)
                            .frame(width: 26, height: 26)
                            .background(Theme.hoverBackground.opacity(0.8))
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .help("重命名讨论")
                } else {
                    Button(action: commitRename) {
                        Image(systemName: "checkmark")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.primary)
                            .frame(width: 26, height: 26)
                            .background(Theme.primarySoft)
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .help("保存名称")
                }
                Button(action: onDelete) {
                    Image(systemName: "trash")
                        .font(.system(size: 11, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 26, height: 26)
                        .background(Theme.hoverBackground.opacity(0.8))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("删除讨论")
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

    private func commitRename() {
        onRename(draftTopic)
        isRenaming = false
    }
}
