import SwiftUI

/// Renders a headless agent session's structured messages as a chat transcript
/// with tool-call cards, instead of raw terminal output.
struct AgentConversationView: View {
    let messages: [AgentMessage]
    var isThinking: Bool = false

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 10) {
                    ForEach(visibleMessages) { message in
                        AgentMessageRow(message: message)
                            .id(message.id)
                    }
                    if isThinking {
                        ThinkingIndicator()
                            .id(Self.thinkingAnchor)
                    }
                    Color.clear.frame(height: 1).id(Self.bottomAnchor)
                }
                .padding(18)
                .frame(maxWidth: .infinity, alignment: .topLeading)
            }
            .background(Theme.workspace)
            .onChange(of: messages.count) { _, _ in
                scrollToBottom(proxy)
            }
            .onChange(of: isThinking) { _, _ in
                scrollToBottom(proxy)
            }
        }
    }

    private func scrollToBottom(_ proxy: ScrollViewProxy) {
        withAnimation(.easeOut(duration: 0.15)) {
            proxy.scrollTo(Self.bottomAnchor, anchor: .bottom)
        }
    }

    private static let bottomAnchor = "conversation-bottom"
    private static let thinkingAnchor = "conversation-thinking"

    // Filtering rules:
    //  - System breadcrumbs (session init, thread ids) add noise; hide them.
    //  - A `result` message that merely repeats the preceding assistant text is a
    //    duplicate (Claude emits the final answer twice); drop it.
    private var visibleMessages: [AgentMessage] {
        var result: [AgentMessage] = []
        for message in messages {
            if message.kind == .system { continue }
            if message.kind == .result,
               let previous = result.last,
               previous.kind == .text,
               (previous.text ?? "") == (message.text ?? "") {
                continue
            }
            result.append(message)
        }
        return result
    }
}

/// Animated "assistant is thinking" indicator shown while a headless turn's
/// process is running but has not yet emitted a reply.
struct ThinkingIndicator: View {
    // Driving each dot off a single @State bool with a per-dot delayed,
    // auto-reversing repeatForever animation is the reliable way to get a wave
    // in SwiftUI: the framework interpolates each Circle's animatable opacity
    // continuously, rather than re-evaluating a shared phase in body.
    @State private var animating = false

    var body: some View {
        HStack(spacing: 6) {
            ForEach(0..<3, id: \.self) { index in
                Circle()
                    .fill(Theme.textTertiary)
                    .frame(width: 6, height: 6)
                    .opacity(animating ? 1.0 : 0.3)
                    .animation(
                        .easeInOut(duration: 0.6)
                            .repeatForever(autoreverses: true)
                            .delay(Double(index) * 0.2),
                        value: animating
                    )
            }
            Text("思考中")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .onAppear { animating = true }
    }
}

