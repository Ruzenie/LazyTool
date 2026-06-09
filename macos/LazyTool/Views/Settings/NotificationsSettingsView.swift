import SwiftUI

struct NotificationsSettingsView: View {
    @AppStorage("systemNotifications") private var systemNotifications = true
    @AppStorage("telegramBotToken") private var telegramBotToken = ""
    @AppStorage("telegramChatID") private var telegramChatID = ""
    @AppStorage("webhookURL") private var webhookURL = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            settingsPanel("通知") {
                settingsRow("系统通知", detail: "macOS 通知中心") {
                    Toggle("", isOn: $systemNotifications)
                        .labelsHidden()
                        .toggleStyle(.switch)
                }

                StyledTextInput(
                    title: "Telegram Bot Token",
                    placeholder: "123456:ABC...",
                    text: $telegramBotToken,
                    isSecure: true
                )
                .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

                StyledTextInput(
                    title: "Telegram Chat ID",
                    placeholder: "chat id",
                    text: $telegramChatID,
                    width: 220
                )
                .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

                StyledTextInput(
                    title: "Webhook URL",
                    placeholder: "https://...",
                    text: $webhookURL
                )
            }
        }
    }
}
