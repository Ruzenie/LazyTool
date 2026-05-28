import SwiftUI

public struct NavigationSidebar: View {
    @Bindable public var appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        VStack(spacing: 4) {
            ForEach(NavigationPage.allCases, id: \.self) { page in
                NavItem(
                    page: page,
                    isSelected: appState.currentPage == page,
                    isCollapsed: appState.isNavCollapsed
                ) {
                    appState.currentPage = page
                }
            }
            Spacer()
            collapseButton
        }
        .padding(.vertical, 12)
        .padding(.horizontal, appState.isNavCollapsed ? 4 : 8)
        .frame(width: appState.isNavCollapsed ? Theme.navCollapsedWidth : Theme.navExpandedWidth)
        .background(Color.white)
    }

    private var collapseButton: some View {
        Button {
            withAnimation(.easeInOut(duration: 0.2)) {
                appState.isNavCollapsed.toggle()
            }
        } label: {
            Image(systemName: appState.isNavCollapsed ? "sidebar.right" : "sidebar.left")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 32, height: 32)
        }
        .buttonStyle(.plain)
    }
}

private struct NavItem: View {
    let page: NavigationPage
    let isSelected: Bool
    let isCollapsed: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                Image(systemName: page.icon)
                    .font(.system(size: 14))
                    .frame(width: 20)
                if !isCollapsed {
                    Text(page.rawValue)
                        .font(.system(size: 13))
                        .lineLimit(1)
                    Spacer()
                }
            }
            .padding(.horizontal, isCollapsed ? 10 : 12)
            .padding(.vertical, 8)
            .background(isSelected ? Theme.primary.opacity(0.08) : Color.clear)
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .cornerRadius(6)
        }
        .buttonStyle(.plain)
        .help(isCollapsed ? page.rawValue : "")
    }
}
