import SwiftUI

struct AboutSettingsView: View {
    let apiClient: APIClient
    let serverManager: GoServerManager?

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            settingsPanel("版本") {
                settingsRow("LazyTool", detail: "当前应用版本") {
                    StatusPill(appVersion, color: Theme.textTertiary)
                }

                if let endpoint = serverManager?.endpoint, endpoint.mode == .ipc {
                    settingsRow("内部端点", detail: "后端通信地址") {
                        Text(endpoint.displayAddress)
                            .font(.system(size: 12, weight: .medium, design: .monospaced))
                            .foregroundStyle(Theme.textSecondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .frame(maxWidth: 240, alignment: .trailing)
                    }
                } else {
                    settingsRow("后端接口", detail: "API 连接地址") {
                        Text(apiClient.baseURL)
                            .font(.system(size: 12, weight: .medium, design: .monospaced))
                            .foregroundStyle(Theme.textSecondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .frame(maxWidth: 240, alignment: .trailing)
                    }
                }
            }
        }
    }

    private var appVersion: String {
        let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        return version ?? "1.0.0"
    }
}
