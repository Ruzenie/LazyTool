import SwiftUI

public struct AgentHomeView: View {
    @Bindable public var appState: AppState
    @State private var draft = ""
    @FocusState private var isInputFocused: Bool

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        VStack(spacing: 0) {
            header
            conversationArea
        }
        .padding(.trailing, 18)
        .padding(.bottom, 18)
        .onAppear {
            isInputFocused = true
            Task { await appState.agentVM.loadConfig() }
        }
    }

    private var header: some View {
        HStack(spacing: 10) {
            Image(systemName: "sparkles")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.primary)
                .frame(width: 32, height: 32)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            VStack(alignment: .leading, spacing: 2) {
                Text("应用驱动 AI")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(providerStatus)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            StatusPill("Agent", color: Theme.primary, icon: "command")
            if appState.agentVM.isSending {
                ProgressView()
                    .controlSize(.small)
            }
        }
        .padding(.horizontal, 4)
        .padding(.top, 2)
        .padding(.bottom, 16)
    }

    private var conversationArea: some View {
        ZStack(alignment: .bottom) {
            messageList
                .padding(.bottom, 112)
            inputBar
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var messageList: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 10) {
                    if appState.agentVM.messages.isEmpty {
                        emptyState
                    }
                    ForEach(appState.agentVM.messages) { message in
                        AgentMessageBubble(message: message)
                            .id(message.id)
                    }
                }
                .frame(maxWidth: 820)
                .padding(.horizontal, 28)
                .padding(.top, 18)
                .padding(.bottom, 18)
                .frame(maxWidth: .infinity)
            }
            .scrollIndicators(.hidden)
            .onChange(of: appState.agentVM.messages.count) { _, _ in
                if let lastID = appState.agentVM.messages.last?.id {
                    withAnimation(.easeOut(duration: 0.18)) {
                        proxy.scrollTo(lastID, anchor: .bottom)
                    }
                }
            }
        }
    }

    private var emptyState: some View {
        VStack(spacing: 14) {
            Image(systemName: "wand.and.stars")
                .font(.system(size: 24, weight: .medium))
                .foregroundStyle(Theme.primary)
                .frame(width: 52, height: 52)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            Text("交给 LazyTool")
                .font(.system(size: 22, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
        }
        .frame(maxWidth: .infinity, minHeight: 360)
    }

    private var inputBar: some View {
        HStack(alignment: .bottom, spacing: 12) {
            TextField("让 LazyTool 做什么", text: $draft, axis: .vertical)
                .textFieldStyle(.plain)
                .font(.system(size: 14))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2...6)
                .padding(.leading, 2)
                .padding(.vertical, 8)
                .focused($isInputFocused)
                .onSubmit(send)

            Button(action: send) {
                Image(systemName: "paperplane.fill")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(width: 36, height: 36)
                    .background(canSend ? Theme.primary : Theme.textTertiary.opacity(0.4))
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }
            .buttonStyle(.plain)
            .disabled(!canSend)
            .help("发送")
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(maxWidth: 820)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(isInputFocused ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
        }
        .shadow(color: Color.black.opacity(0.08), radius: 22, x: 0, y: 12)
        .padding(.horizontal, 28)
        .padding(.bottom, 8)
    }

    private var canSend: Bool {
        !draft.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && !appState.agentVM.isSending
    }

    private var providerStatus: String {
        if let provider = appState.agentVM.lastProvider {
            return "由 \(provider) 驱动"
        }
        if let config = appState.agentVM.config, config.ready {
            return "\(config.provider) / \(config.model)"
        }
        return "应用知识与本地动作"
    }

    private func send() {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !appState.agentVM.isSending else { return }
        draft = ""
        Task {
            if let response = await appState.agentVM.send(text) {
                appState.applyAgentActions(response.actions)
            }
        }
    }
}

private struct AgentMessageBubble: View {
    let message: AppAgentMessage

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            if message.role == .user {
                Spacer(minLength: 80)
            }
            if message.role == .assistant {
                Image(systemName: "sparkles")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 26, height: 26)
                    .background(Theme.primarySoft)
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
            VStack(alignment: .leading, spacing: 8) {
                Text(message.content)
                    .font(.system(size: 13))
                    .foregroundStyle(message.role == .user ? .white : Theme.textPrimary)
                    .fixedSize(horizontal: false, vertical: true)
                if !message.actions.isEmpty {
                    HStack(spacing: 6) {
                        ForEach(message.actions) { action in
                            AgentActionChip(action: action)
                        }
                    }
                }
            }
            .padding(.horizontal, message.role == .user ? 13 : 14)
            .padding(.vertical, 10)
            .background(message.role == .user ? Theme.primary : Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(message.role == .user ? Color.clear : Theme.separator, lineWidth: Theme.hairline)
            }
            .frame(maxWidth: 620, alignment: message.role == .user ? .trailing : .leading)
            if message.role == .assistant {
                Spacer(minLength: 80)
            }
        }
        .frame(maxWidth: .infinity, alignment: message.role == .user ? .trailing : .leading)
    }
}

private struct AgentActionChip: View {
    let action: AppAgentAction

    var body: some View {
        HStack(spacing: 4) {
            Image(systemName: icon)
                .font(.system(size: 9, weight: .semibold))
            Text(label)
                .font(.system(size: 10, weight: .medium))
                .lineLimit(1)
        }
        .foregroundStyle(Theme.primary)
        .padding(.horizontal, 8)
        .frame(height: 24)
        .background(Theme.primarySoft.opacity(0.78))
        .clipShape(Capsule())
    }

    private var icon: String {
        switch action.type {
        case "navigate": return "arrow.right.circle"
        case "open_settings": return "gearshape"
        case "start_rule": return "bolt"
        case "start_discussion": return "plus.bubble"
        case "kill_process": return "xmark.octagon"
        case "run_executor": return "terminal"
        case "refresh": return "arrow.clockwise"
        default: return "sparkles"
        }
    }

    private var label: String {
        switch action.type {
        case "navigate": return "打开 \(action.target ?? "")"
        case "open_settings": return "设置 \(action.target ?? "")"
        case "start_rule": return "创建规则"
        case "start_discussion": return "新建讨论"
        case "kill_process": return "终止 PID \(action.payload["pid"] ?? "")"
        case "run_executor": return "派发 \(action.payload["executor"] ?? "")"
        case "refresh": return "刷新 \(action.target ?? "")"
        default: return action.type
        }
    }
}
