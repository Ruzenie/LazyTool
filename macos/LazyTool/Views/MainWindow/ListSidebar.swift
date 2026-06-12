import SwiftUI

public struct ListSidebar<Content: View>: View {
    public let title: String
    public let count: Int
    public let isSearchVisible: Bool
    @Binding public var isCollapsed: Bool
    @Binding public var searchText: String
    @ViewBuilder public let content: () -> Content

    public init(
        title: String,
        count: Int,
        isCollapsed: Binding<Bool>,
        searchText: Binding<String>,
        isSearchVisible: Bool = true,
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.title = title
        self.count = count
        self.isSearchVisible = isSearchVisible
        self._isCollapsed = isCollapsed
        self._searchText = searchText
        self.content = content
    }

    public var body: some View {
        VStack(spacing: 0) {
            if !isCollapsed {
                header
                    .padding(.top, Theme.titlebarInsetHeight - 14)
            } else {
                Color.clear
                    .frame(height: Theme.titlebarInsetHeight)
            }
            content()
                .padding(.horizontal, 8)
            Spacer(minLength: 0)
            collapseButton
        }
        .frame(width: isCollapsed ? Theme.listCollapsedWidth : Theme.listExpandedWidth)
        .background(Theme.raisedBackground.opacity(0.68))
        .overlay(alignment: .trailing) {
            Rectangle()
                .fill(Theme.separator)
                .frame(width: Theme.hairline)
        }
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Text(title)
                    .font(Theme.pageTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                StatusPill("\(count)", color: Theme.textTertiary)
                Spacer()
            }

            if isSearchVisible {
                LTSearchInput("搜索", text: $searchText)
            }
        }
        .padding(.horizontal, 10)
        .padding(.top, 10)
        .padding(.bottom, 8)
    }

    private var collapseButton: some View {
        HStack {
            Spacer()
            UtilityIconButton(
                icon: isCollapsed ? "chevron.right" : "chevron.left",
                help: isCollapsed ? "展开列表" : "收起列表"
            ) {
                withAnimation(.easeInOut(duration: Theme.durationBase)) {
                    isCollapsed.toggle()
                }
            }
            Spacer()
        }
        .padding(.vertical, 10)
    }
}
