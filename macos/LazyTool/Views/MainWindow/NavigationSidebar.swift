import SwiftUI

public struct NavigationSidebar<Content: View>: View {
    public let appState: AppState
    public let width: CGFloat
    public let showsDivider: Bool
    @ViewBuilder public let content: () -> Content

    public init(
        appState: AppState,
        width: CGFloat = Theme.navExpandedWidth,
        showsDivider: Bool = true,
        @ViewBuilder content: @escaping () -> Content
    ) {
        self.appState = appState
        self.width = width
        self.showsDivider = showsDivider
        self.content = content
    }

    public var body: some View {
        VStack(spacing: 0) {
            appIdentity
                .padding(.bottom, 10)
            VStack(spacing: 4) {
                ForEach(NavigationPage.allCases, id: \.self) { page in
                    NavItem(
                        page: page,
                        isSelected: appState.currentPage == page,
                        isCollapsed: false
                    ) {
                        appState.currentPage = page
                    }
                }
            }
            .padding(.bottom, showsDivider ? 10 : 0)
            if showsDivider {
                Divider()
                    .background(Theme.separator)
            }
            content()
                .padding(.top, showsDivider ? 10 : 0)
            Spacer(minLength: 0)
        }
        .padding(.top, Theme.titlebarInsetHeight)
        .padding(.bottom, Theme.windowPadding)
        .padding(.horizontal, Theme.sidebarContentInset)
        .frame(width: width)
        .background(Theme.sidebarBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.columnSurfaceRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.columnSurfaceRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var appIdentity: some View {
        HStack {
            Text("LazyTool")
                .font(.system(size: 21, weight: .bold))
                .foregroundStyle(Theme.textPrimary)
            Spacer(minLength: 0)
        }
        .frame(height: 34)
        .padding(.horizontal, 2)
    }
}

public extension NavigationSidebar where Content == EmptyView {
    init(
        appState: AppState,
        width: CGFloat = Theme.navExpandedWidth,
        showsDivider: Bool = true
    ) {
        self.init(appState: appState, width: width, showsDivider: showsDivider) {
            EmptyView()
        }
    }
}

private struct NavItem: View {
    let page: NavigationPage
    let isSelected: Bool
    let isCollapsed: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 9) {
                pageIcon
                if !isCollapsed {
                    Text(page.rawValue)
                        .font(.system(size: 13, weight: isSelected ? .semibold : .regular))
                        .lineLimit(1)
                    Spacer(minLength: 0)
                }
            }
            .padding(.horizontal, isCollapsed ? 10 : 11)
            .frame(maxWidth: .infinity, alignment: isCollapsed ? .center : .leading)
            .frame(height: 34)
            .background(isSelected ? Theme.selectedBackground : Color.clear)
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .contentShape(Rectangle())
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.18) : Color.clear, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(isCollapsed ? page.rawValue : "")
        .accessibilityLabel(page.rawValue)
        .accessibilityValue(isSelected ? "已选中" : "未选中")
        .accessibilityAddTraits(isSelected ? [.isButton, .isSelected] : .isButton)
    }

    @ViewBuilder
    private var pageIcon: some View {
        if page == .home {
            AppMarkView(size: 24)
                .frame(width: 24, height: 24)
        } else {
            Image(systemName: page.icon)
                .font(.system(size: 14, weight: isSelected ? .semibold : .regular))
                .frame(width: 20)
        }
    }
}
