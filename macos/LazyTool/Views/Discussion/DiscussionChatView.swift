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
                                MarkdownText(msg.content)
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
                    if let summary = finalSummary {
                        VStack(alignment: .leading, spacing: 8) {
                            HStack(spacing: 6) {
                                Image(systemName: "doc.text")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(Theme.primary)
                                Text("方案总结")
                                    .font(Theme.sectionTitleFont())
                                    .foregroundStyle(Theme.textPrimary)
                            }
                            MarkdownText(summary, color: Theme.textSecondary)
                                .padding(12)
                                .background(Theme.primarySoft.opacity(0.65))
                                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                        }
                        .padding(14)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .background(Theme.cardBackground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                        .overlay {
                            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                                .stroke(Theme.separator, lineWidth: Theme.hairline)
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
                Text("\(discussion.participants.count) 位参与者 · \(roundLabel)")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 4) {
                Text(progressLabel)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(consensusColor)
                if isPreparing {
                    ProgressView()
                        .controlSize(.small)
                        .frame(width: 72, alignment: .trailing)
                } else {
                    ProgressView(value: progressValue)
                        .tint(consensusColor)
                        .frame(width: 72)
                }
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

    private var isPreparing: Bool {
        discussion.status == .active && discussion.currentRound == 0 && discussion.messages.isEmpty
    }

    private var isStreaming: Bool {
        discussion.status == .active && discussion.summary == nil
    }

    private var roundLabel: String {
        if isPreparing {
            return "准备讨论"
        }
        return "第 \(discussion.currentRound)/\(discussion.maxRounds) 轮"
    }

    private var progressLabel: String {
        if isPreparing {
            return "讨论中"
        }
        if isStreaming {
            return "输出中"
        }
        return "\(Int((normalizedConsensusScore * 100).rounded()))%"
    }

    private var progressValue: Double {
        if isStreaming {
            let rounds = max(discussion.maxRounds, 1)
            return min(0.95, max(0.08, Double(discussion.currentRound) / Double(rounds)))
        }
        return normalizedConsensusScore
    }

    private var normalizedConsensusScore: Double {
        let score = discussion.consensusScore > 1 ? discussion.consensusScore / 100 : discussion.consensusScore
        return min(1, max(0, score))
    }

    private var consensusColor: Color {
        if isStreaming {
            return Theme.primary
        }
        return normalizedConsensusScore >= 0.8 ? Theme.success : Theme.primary
    }

    private var finalSummary: String? {
        guard let summary = discussion.summary?.trimmingCharacters(in: .whitespacesAndNewlines),
              !summary.isEmpty else { return nil }
        return summary
    }
}
