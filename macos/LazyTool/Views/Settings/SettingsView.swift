import SwiftUI

public struct SettingsView: View {
    @AppStorage("launchAtLogin") private var launchAtLogin = false
    @AppStorage("goServerPort") private var goServerPort = "8080"
    @AppStorage("claudeAPIKey") private var claudeAPIKey = ""
    @AppStorage("systemNotifications") private var systemNotifications = true

    public init() {}

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                section("通用") {
                    Toggle("开机自启动", isOn: $launchAtLogin).font(.system(size: 13))
                }
                section("后端") {
                    HStack {
                        Text("服务端口").font(.system(size: 12)).foregroundStyle(Theme.textSecondary).frame(width: 120, alignment: .leading)
                        TextField("8080", text: $goServerPort).textFieldStyle(.roundedBorder).frame(width: 100)
                    }
                }
                section("AI 提供商") {
                    HStack {
                        Text("Claude API Key").font(.system(size: 12)).foregroundStyle(Theme.textSecondary).frame(width: 120, alignment: .leading)
                        SecureField("sk-ant-...", text: $claudeAPIKey).textFieldStyle(.roundedBorder)
                    }
                }
                section("通知") {
                    Toggle("系统通知", isOn: $systemNotifications).font(.system(size: 13))
                }
                section("关于") {
                    HStack {
                        Text("版本").font(.system(size: 13)).foregroundStyle(Theme.textSecondary)
                        Spacer()
                        Text("1.0.0").font(.system(size: 13))
                    }
                }
            }.padding(24)
        }.background(Color.white)
    }

    private func section<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title).font(.system(size: 13, weight: .semibold)).foregroundStyle(Theme.textPrimary)
            VStack(alignment: .leading, spacing: 10) { content() }.padding(16).background(Theme.background).cornerRadius(Theme.cornerRadius)
        }
    }
}
