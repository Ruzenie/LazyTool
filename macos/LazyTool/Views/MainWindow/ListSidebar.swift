import SwiftUI

public struct ListSidebar<Content: View>: View {
    @Binding public var isCollapsed: Bool
    @ViewBuilder public let content: () -> Content

    public init(isCollapsed: Binding<Bool>, @ViewBuilder content: @escaping () -> Content) {
        self._isCollapsed = isCollapsed
        self.content = content
    }

    public var body: some View {
        VStack(spacing: 0) {
            content()
            Spacer()
            collapseButton
        }
        .frame(width: isCollapsed ? Theme.listCollapsedWidth : Theme.listExpandedWidth)
        .background(Theme.background)
    }

    private var collapseButton: some View {
        HStack {
            Spacer()
            Button {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isCollapsed.toggle()
                }
            } label: {
                Image(systemName: isCollapsed ? "chevron.right" : "chevron.left")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(width: 24, height: 24)
            }
            .buttonStyle(.plain)
            Spacer()
        }
        .padding(.bottom, 8)
    }
}
