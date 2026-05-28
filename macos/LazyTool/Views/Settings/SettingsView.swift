import SwiftUI

public struct SettingsView: View {
    @AppStorage("launchAtLogin") private var launchAtLogin = false
    @AppStorage("goServerPort") private var goServerPort = "8080"
    @AppStorage("claudeAPIKey") private var claudeAPIKey = ""
    @AppStorage("systemNotifications") private var systemNotifications = true

    public init() {}

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                header
                section("通用") {
                    Toggle("开机自启动", isOn: $launchAtLogin)
                        .font(.system(size: 13))
                }
                section("后端") {
                    HStack {
                        Text("服务端口")
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.textSecondary)
                            .frame(width: 120, alignment: .leading)
                        TextField("8080", text: $goServerPort)
                            .textFieldStyle(.roundedBorder)
                            .frame(width: 100)
                    }
                }
                section("AI 提供商") {
                    HStack {
                        Text("Claude API Key")
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.textSecondary)
                            .frame(width: 120, alignment: .leading)
                        SecureField("sk-ant-...", text: $claudeAPIKey)
                            .textFieldStyle(.roundedBorder)
                    }
                }
                section("通知") {
                    Toggle("系统通知", isOn: $systemNotifications)
                        .font(.system(size: 13))
                }
                section("关于") {
                    HStack {
                        Text("版本")
                            .font(.system(size: 13))
                            .foregroundStyle(Theme.textSecondary)
                        Spacer()
                        StatusPill("1.0.0", color: Theme.textTertiary)
                    }
                }
            }
            .padding(24)
        }
        .background(Theme.workspace)
    }

    private var header: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("设置")
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text("管理启动、服务、AI 提供商和通知偏好。")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(18)
        .feishuPanel()
    }

    private func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title)
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            VStack(alignment: .leading, spacing: 10) {
                content()
            }
            .padding(16)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        }
        .padding(16)
        .feishuPanel()
    }
}
