import SwiftUI

public struct SettingsView: View {
    public let section: SettingsCategory
    public let apiClient: APIClient
    public let serverManager: GoServerManager?
    private let showToast: (String, AppNotificationLevel) -> Void

    public init(
        section: SettingsCategory,
        apiClient: APIClient,
        serverManager: GoServerManager? = nil,
        showToast: @escaping (String, AppNotificationLevel) -> Void = { _, _ in }
    ) {
        self.section = section
        self.apiClient = apiClient
        self.serverManager = serverManager
        self.showToast = showToast
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                header
                selectedSection
            }
            .padding(Theme.contentPadding)
            .frame(maxWidth: contentMaxWidth, alignment: .leading)
            .frame(maxWidth: .infinity, alignment: section == .api ? .center : .leading)
        }
        .background(Theme.workspace)
    }

    private var contentMaxWidth: CGFloat {
        switch section {
        case .api:
            1280
        case .agentLibrary, .backend:
            1120
        default:
            860
        }
    }

    private var header: some View {
        HStack(alignment: .center, spacing: 12) {
            Image(systemName: section.icon)
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(Theme.primary)
                .frame(width: 36, height: 36)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))

            VStack(alignment: .leading, spacing: 4) {
                Text(section.rawValue)
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(section.summary)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
            }

            Spacer()
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.bottom, 4)
    }

    @ViewBuilder
    private var selectedSection: some View {
        switch section {
        case .general:
            GeneralSettingsView(apiClient: apiClient)
        case .api:
            APISettingsView(apiClient: apiClient, showToast: showToast)
        case .agentLibrary:
            AgentLibrarySettingsView(apiClient: apiClient)
        case .backend:
            BackendSettingsView(apiClient: apiClient, serverManager: serverManager)
        case .notifications:
            NotificationsSettingsView()
        case .about:
            AboutSettingsView(apiClient: apiClient, serverManager: serverManager)
        }
    }
}
