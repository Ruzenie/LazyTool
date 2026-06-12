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
                .frame(maxWidth: 880, alignment: .topLeading)
                .frame(maxWidth: .infinity)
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
    @State private var isBreathing = false

    var body: some View {
        HStack(spacing: 10) {
            TimelineView(.animation(minimumInterval: 0.1)) { timeline in
                let beat = Int(timeline.date.timeIntervalSinceReferenceDate * 3) % 3
                HStack(spacing: 5) {
                    ForEach(0..<3, id: \.self) { index in
                        let isActive = index == beat
                        Circle()
                            .fill(Theme.textTertiary)
                            .frame(width: 5, height: 5)
                            .scaleEffect(isActive ? 1.2 : 0.92)
                            .offset(y: isActive ? -2 : 0)
                            .opacity(isActive ? 1.0 : 0.42)
                            .animation(.easeOut(duration: 0.28), value: beat)
                    }
                }
                .frame(width: 28, height: 12)
            }

            Text("思考中")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
                .opacity(isBreathing ? 0.4 : 1.0)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .background(Theme.cardBackground)
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Theme.primary.opacity(isBreathing ? 0.22 : 0.06), lineWidth: Theme.hairline)
        }
        .shadow(
            color: Theme.primary.opacity(isBreathing ? 0.06 : 0.0),
            radius: isBreathing ? 12 : 4,
            x: 0,
            y: 4
        )
        .onAppear {
            withAnimation(.easeInOut(duration: 0.85).repeatForever(autoreverses: true)) {
                isBreathing = true
            }
        }
    }
}

