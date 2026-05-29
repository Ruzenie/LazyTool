import SwiftUI

/// One row in the structured agent conversation. Renders differently per kind:
/// user/assistant text as bubbles, tool calls and results as cards.
struct AgentMessageRow: View {
    let message: AgentMessage

    var body: some View {
        switch message.kind {
        case .text, .result:
            textBubble
        case .thinking:
            thinkingBubble
        case .toolCall:
            toolCallCard
        case .toolResult:
            toolResultCard
        case .permission:
            permissionCard
        case .error:
            errorCard
        case .system:
            EmptyView()
        }
    }

    private var isUser: Bool { message.role == "user" }

    private var textBubble: some View {
        HStack {
            if isUser { Spacer(minLength: 40) }
            VStack(alignment: .leading, spacing: 4) {
                Text(roleLabel)
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                Text(message.text ?? "")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textPrimary)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(12)
            .background(isUser ? Theme.primary.opacity(0.12) : Theme.cardBackground)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
            if !isUser { Spacer(minLength: 40) }
        }
    }

    private var thinkingBubble: some View {
        HStack(alignment: .top, spacing: 6) {
            Image(systemName: "brain")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
            Text(message.text ?? "")
                .font(.system(size: 12, design: .default))
                .italic()
                .foregroundStyle(Theme.textTertiary)
                .textSelection(.enabled)
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var toolCallCard: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: "wrench.and.screwdriver")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                Text(message.toolName ?? "工具调用")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
            }
            if let input = message.toolInput, !input.isEmpty {
                Text(input)
                    .font(.system(size: 11, design: .monospaced))
                    .foregroundStyle(Theme.textSecondary)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .lineLimit(8)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.primary.opacity(0.06))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.primary.opacity(0.2), lineWidth: Theme.hairline)
        }
    }

    private var toolResultCard: some View {
        DisclosureGroup {
            Text(message.text ?? "")
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(Theme.textSecondary)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.top, 6)
        } label: {
            HStack(spacing: 6) {
                Image(systemName: message.isError ? "exclamationmark.triangle" : "arrow.turn.down.right")
                    .font(.system(size: 10))
                    .foregroundStyle(message.isError ? Theme.danger : Theme.textTertiary)
                Text(message.isError ? "工具失败" : "工具结果")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(message.isError ? Theme.danger : Theme.textTertiary)
            }
        }
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private var permissionCard: some View {
        HStack(spacing: 8) {
            Image(systemName: "lock.shield")
                .foregroundStyle(Theme.warning)
            Text(message.text ?? "请求权限")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.warning.opacity(0.1))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private var errorCard: some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: "xmark.octagon")
                .foregroundStyle(Theme.danger)
            Text(message.text ?? "出错了")
                .font(.system(size: 12))
                .foregroundStyle(Theme.danger)
                .textSelection(.enabled)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.danger.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
    }

    private var roleLabel: String {
        switch message.role {
        case "user": return "我"
        default: return "助手"
        }
    }
}
