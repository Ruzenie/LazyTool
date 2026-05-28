import SwiftUI

public struct DiscussionChatView: View {
    public let discussion: Discussion
    public init(discussion: Discussion) { self.discussion = discussion }

    public var body: some View {
        VStack(spacing: 0) {
            header
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(discussion.messages) { msg in
                        let participant = discussion.participants.first { $0.id == msg.participantID }
                        HStack(alignment: .top, spacing: 10) {
                            Circle()
                                .fill(Theme.primarySoft)
                                .frame(width: 30, height: 30)
                                .overlay(
                                    Text(String((participant?.name ?? "?").prefix(1)))
                                        .font(.system(size: 11, weight: .semibold))
                                        .foregroundStyle(Theme.primary)
                                )
                            VStack(alignment: .leading, spacing: 6) {
                                HStack(spacing: 6) {
                                    Text(participant?.name ?? "未知")
                                        .font(Theme.rowTitleFont())
                                        .foregroundStyle(Theme.textPrimary)
                                    if let role = participant?.role {
                                        StatusPill(role, color: Theme.textTertiary)
                                    }
                                }
                                Text(msg.content)
                                    .font(.system(size: 13))
                                    .foregroundStyle(Theme.textPrimary)
                                    .padding(12)
                                    .background(Theme.cardBackground)
                                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                                    .overlay {
                                        RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                                    }
                            }
                            Spacer()
                        }
                    }
                }
                .padding(20)
            }
            .background(Theme.workspace)
        }
        .background(Theme.panelBackground)
    }

    private var header: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text(discussion.topic)
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text("\(discussion.participants.count) 位参与者 · 第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 4) {
                Text("\(Int(discussion.consensusScore * 100))%")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(consensusColor)
                ProgressView(value: discussion.consensusScore)
                    .tint(consensusColor)
                    .frame(width: 72)
            }
        }
        .padding(.horizontal, 20)
        .padding(.vertical, 14)
        .background(Theme.panelBackground)
        .overlay(alignment: .bottom) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
        }
    }

    private var consensusColor: Color {
        discussion.consensusScore >= 0.8 ? Theme.success : Theme.primary
    }
}
