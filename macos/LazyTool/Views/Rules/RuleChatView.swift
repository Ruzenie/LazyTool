import SwiftUI

public struct RuleChatView: View {
    @Bindable public var viewModel: RuleViewModel

    public init(viewModel: RuleViewModel) { self.viewModel = viewModel }

    public var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(viewModel.chatMessages) { msg in
                        MessageBubble(message: msg) { rule in viewModel.confirmRule(rule) }
                    }
                }.padding(20)
            }
            Divider()
            HStack(spacing: 8) {
                TextField("描述你想自动化的任务...", text: $viewModel.inputText)
                    .textFieldStyle(.plain).font(.system(size: 13))
                    .onSubmit { viewModel.sendMessage() }
                Button { viewModel.sendMessage() } label: {
                    Image(systemName: "arrow.up.circle.fill").font(.system(size: 20)).foregroundStyle(Theme.primary)
                }.buttonStyle(.plain)
            }.padding(12)
        }.background(Color.white)
    }
}

private struct MessageBubble: View {
    let message: ChatMessage
    let onConfirm: (Rule) -> Void

    var body: some View {
        HStack {
            if message.role == .user { Spacer(minLength: 60) }
            VStack(alignment: message.role == .user ? .trailing : .leading, spacing: 8) {
                Text(message.content).font(.system(size: 13)).foregroundStyle(Theme.textPrimary)
                    .padding(12).background(message.role == .user ? Theme.primary.opacity(0.08) : Theme.background).cornerRadius(Theme.cornerRadius)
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
            HStack { Image(systemName: "bolt.fill").foregroundStyle(Theme.primary); Text(rule.name).font(.system(size: 13, weight: .semibold)) }
            Divider()
            Label(rule.triggerSummary, systemImage: "arrow.right.circle").font(.system(size: 12)).foregroundStyle(Theme.textSecondary)
            Label(rule.actionSummary, systemImage: "play.circle").font(.system(size: 12)).foregroundStyle(Theme.textSecondary)
            HStack {
                Button("继续修改") {}.buttonStyle(.plain).font(.system(size: 12)).foregroundStyle(Theme.textSecondary)
                Spacer()
                Button("确认创建") { onConfirm() }.buttonStyle(.borderedProminent).tint(Theme.primary).font(.system(size: 12))
            }
        }.padding(12).background(Color.white).overlay(RoundedRectangle(cornerRadius: 8).stroke(Theme.border)).cornerRadius(8)
    }
}
