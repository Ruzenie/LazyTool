import SwiftUI

/// Renders a headless agent session's structured messages as a chat transcript
/// with tool-call cards, instead of raw terminal output.
struct AgentConversationView: View {
    let messages: [AgentMessage]

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 10) {
                    ForEach(visibleMessages) { message in
                        AgentMessageRow(message: message)
                            .id(message.id)
                    }
                    Color.clear.frame(height: 1).id(Self.bottomAnchor)
                }
                .padding(18)
                .frame(maxWidth: .infinity, alignment: .topLeading)
            }
            .background(Theme.workspace)
            .onChange(of: messages.count) { _, _ in
                withAnimation(.easeOut(duration: 0.15)) {
                    proxy.scrollTo(Self.bottomAnchor, anchor: .bottom)
                }
            }
        }
    }

    private static let bottomAnchor = "conversation-bottom"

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
