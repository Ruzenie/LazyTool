import SwiftUI

public struct RuleChatView: View {
    @Bindable public var viewModel: RuleViewModel

    public init(viewModel: RuleViewModel) { self.viewModel = viewModel }

    public var body: some View {
        VStack(spacing: 0) {
            header
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(viewModel.chatMessages) { msg in
                        MessageBubble(message: msg) { rule in viewModel.confirmRule(rule) }
                    }
                }
                .padding(20)
            }
            .background(Theme.workspace)
            inputBar
        }
        .background(Theme.panelBackground)
    }

    private var header: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text("规则助手")
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Text("用自然语言创建和调整自动化规则")
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            StatusPill(viewModel.isCreatingNew ? "创建中" : "编辑中", color: Theme.primary)
            Button {
                viewModel.cancelRuleCreation()
            } label: {
                Image(systemName: "xmark")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.textSecondary)
                    .frame(width: 28, height: 28)
                    .background(Theme.hoverBackground)
                    .clipShape(Circle())
            }
            .buttonStyle(.plain)
            .help("关闭")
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

    private var inputBar: some View {
        HStack(spacing: 10) {
            LTTextInput("描述你想自动化的任务...", text: $viewModel.inputText, onSubmit: { viewModel.sendMessage() })
            Button { viewModel.sendMessage() } label: {
                Image(systemName: "arrow.up.circle.fill")
                    .font(.system(size: 22))
                    .foregroundStyle(Theme.primary)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 14)
        .frame(minHeight: 44)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.border, lineWidth: Theme.hairline)
        }
        .padding(14)
    }
}

private struct MessageBubble: View {
    let message: ChatMessage
    let onConfirm: (Rule) -> Void

    var body: some View {
        HStack {
            if message.role == .user { Spacer(minLength: 60) }
            VStack(alignment: message.role == .user ? .trailing : .leading, spacing: 8) {
                Text(message.content)
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textPrimary)
                    .padding(12)
                    .background(message.role == .user ? Theme.selectedBackground : Theme.cardBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                            .stroke(message.role == .user ? Theme.primary.opacity(0.18) : Theme.separator, lineWidth: Theme.hairline)
                    }
                if let rule = message.ruleCard {
                    RuleCardPreview(rule: rule) { onConfirm(rule) }
                }
            }
            if message.role == .assistant { Spacer(minLength: 60) }
        }
    }
}

private struct RuleCardPreview: View {
    let rule: Rule
    let onConfirm: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Image(systemName: "bolt.fill")
                    .foregroundStyle(Theme.primary)
                Text(rule.name)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                StatusPill(rule.isEnabled ? "启用" : "停用", color: rule.isEnabled ? Theme.success : Theme.textTertiary)
            }
            Divider()
            Label(rule.triggerSummary, systemImage: "arrow.right.circle")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
            Label(rule.actionSummary, systemImage: "play.circle")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
            HStack {
                Button("继续修改") {}
                    .buttonStyle(.plain)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textSecondary)
                Spacer()
                Button("确认创建") { onConfirm() }
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .font(.system(size: 12))
            }
        }
        .padding(12)
        .feishuPanel(cornerRadius: Theme.cardRadius)
    }
}
