import SwiftUI

public struct NavigationSidebar: View {
    @Bindable public var appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        VStack(spacing: 10) {
            appIdentity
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
            }
            Spacer()
            UtilityIconButton(
                icon: appState.isNavCollapsed ? "sidebar.right" : "sidebar.left",
                help: appState.isNavCollapsed ? "展开导航" : "收起导航"
            ) {
                withAnimation(.easeInOut(duration: 0.2)) {
                    appState.isNavCollapsed.toggle()
                }
            }
        }
        .padding(.vertical, 12)
        .padding(.horizontal, appState.isNavCollapsed ? 8 : 10)
        .frame(width: appState.isNavCollapsed ? Theme.navCollapsedWidth : Theme.navExpandedWidth)
        .background(Theme.sidebarBackground)
    }

    private var appIdentity: some View {
        HStack(spacing: 9) {
            Image(systemName: "sparkles")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(.white)
                .frame(width: 32, height: 32)
                .background(Theme.primary)
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            if !appState.isNavCollapsed {
                VStack(alignment: .leading, spacing: 1) {
                    Text("偷懒工具")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text("自动化工作台")
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer(minLength: 0)
            }
        }
        .frame(height: 36)
        .padding(.horizontal, appState.isNavCollapsed ? 0 : 2)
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
                Image(systemName: page.icon)
                    .font(.system(size: 14, weight: isSelected ? .semibold : .regular))
                    .frame(width: 20)
                if !isCollapsed {
                    Text(page.rawValue)
                        .font(.system(size: 13, weight: isSelected ? .semibold : .regular))
                        .lineLimit(1)
                    Spacer(minLength: 0)
                }
            }
            .padding(.horizontal, isCollapsed ? 10 : 12)
            .frame(height: 36)
            .background(isSelected ? Theme.selectedBackground : Color.clear)
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.18) : Color.clear, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(isCollapsed ? page.rawValue : "")
    }
}
