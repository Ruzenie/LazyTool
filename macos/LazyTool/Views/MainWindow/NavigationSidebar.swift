import SwiftUI

public struct NavigationSidebar: View {
    public let appState: AppState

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
                        isCollapsed: false
                    ) {
                        appState.currentPage = page
                    }
                }
            }
            Spacer()
        }
        .padding(.top, Theme.titlebarInsetHeight)
        .padding(.bottom, 16)
        .padding(.horizontal, 14)
        .frame(width: Theme.navExpandedWidth)
        .background(Theme.sidebarBackground)
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 18, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var appIdentity: some View {
        HStack {
            Text("LazyTool")
                .font(.system(size: 22, weight: .bold))
                .foregroundStyle(Theme.textPrimary)
            Spacer(minLength: 0)
        }
        .frame(height: 36)
        .padding(.horizontal, 2)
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
