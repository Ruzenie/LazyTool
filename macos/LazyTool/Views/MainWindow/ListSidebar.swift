import SwiftUI

public struct ListSidebar<Content: View>: View {
    public let title: String
    public let count: Int
    public let isSearchVisible: Bool
    @Binding public var isCollapsed: Bool
    @ViewBuilder public let content: () -> Content

    public init(
        title: String,
        count: Int,
        isCollapsed: Binding<Bool>,
        isSearchVisible: Bool = true,
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.title = title
        self.count = count
        self.isSearchVisible = isSearchVisible
        self._isCollapsed = isCollapsed
        self.content = content
    }

    public var body: some View {
        VStack(spacing: 0) {
            if !isCollapsed {
                header
                    .padding(.top, Theme.titlebarInsetHeight - 18)
            } else {
                Color.clear
                    .frame(height: Theme.titlebarInsetHeight)
            }
            content()
                .padding(.horizontal, isCollapsed ? 8 : 10)
            Spacer(minLength: 0)
            collapseButton
        }
        .frame(width: isCollapsed ? Theme.listCollapsedWidth : Theme.listExpandedWidth)
        .background(Theme.workspace)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Text(title)
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                StatusPill("\(count)", color: Theme.textTertiary)
                Spacer()
            }

            if isSearchVisible {
                HStack(spacing: 8) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                    Text("搜索")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                    Spacer()
                }
                .padding(.horizontal, 10)
                .frame(height: 30)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.top, 14)
        .padding(.bottom, 10)
    }

    private var collapseButton: some View {
        HStack {
            Spacer()
            UtilityIconButton(
                icon: isCollapsed ? "chevron.right" : "chevron.left",
                help: isCollapsed ? "展开列表" : "收起列表"
            ) {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isCollapsed.toggle()
                }
            }
            Spacer()
        }
        .padding(.vertical, 10)
    }
}
