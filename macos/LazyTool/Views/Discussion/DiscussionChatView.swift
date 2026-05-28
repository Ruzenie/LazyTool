import SwiftUI

public struct DiscussionChatView: View {
    public let discussion: Discussion
    public init(discussion: Discussion) { self.discussion = discussion }

    public var body: some View {
        VStack(spacing: 0) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text(discussion.topic).font(.system(size: 14, weight: .semibold)).foregroundStyle(Theme.textPrimary)
                    Text("\(discussion.participants.count) 位参与者 · 第 \(discussion.currentRound)/\(discussion.maxRounds) 轮").font(.system(size: 11)).foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                VStack(spacing: 2) {
                    Text("\(Int(discussion.consensusScore * 100))%").font(.system(size: 12, weight: .semibold)).foregroundStyle(discussion.consensusScore >= 0.8 ? Theme.success : Theme.primary)
                    ProgressView(value: discussion.consensusScore).tint(discussion.consensusScore >= 0.8 ? Theme.success : Theme.primary).frame(width: 60)
                }
            }.padding(16)
            Divider()
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(discussion.messages) { msg in
                        let participant = discussion.participants.first { $0.id == msg.participantID }
                        HStack(alignment: .top, spacing: 10) {
                            Circle().fill(Theme.primary.opacity(0.15)).frame(width: 28, height: 28)
                                .overlay(Text(String((participant?.name ?? "?").prefix(1))).font(.system(size: 11, weight: .semibold)).foregroundStyle(Theme.primary))
                            VStack(alignment: .leading, spacing: 4) {
                                HStack(spacing: 6) {
                                    Text(participant?.name ?? "未知").font(.system(size: 12, weight: .medium))
                                    if let role = participant?.role {
                                        Text(role).font(.system(size: 10)).foregroundStyle(Theme.textTertiary).padding(.horizontal, 4).padding(.vertical, 1).background(Theme.background).cornerRadius(3)
                                    }
                                }
                                Text(msg.content).font(.system(size: 13)).foregroundStyle(Theme.textPrimary)
                            }
                            Spacer()
                        }
                    }
                }.padding(20)
            }
        }.background(Color.white)
    }
}
