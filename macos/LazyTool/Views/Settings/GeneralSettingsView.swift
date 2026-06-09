import SwiftUI

struct GeneralSettingsView: View {
    let apiClient: APIClient

    @AppStorage("launchAtLogin") private var launchAtLogin = false

    @State private var automationPermissions: [AutomationPermissionStatus] = []
    @State private var automationError: String?
    @State private var isLoadingAutomation = false
    @State private var automationLoadToken = 0

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            settingsPanel("应用") {
                settingsRow("开机自启动", detail: "登录 macOS 时自动启动") {
                    Toggle("", isOn: $launchAtLogin)
                        .labelsHidden()
                        .toggleStyle(.switch)
                }
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("权限")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.leading, 4)
                automationPanel
            }
        }
        .task {
            await loadAutomationData()
        }
    }

    private var automationPanel: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("应用控制能力")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    Text("macOS 自动化与辅助功能权限状态")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                SettingsIconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoadingAutomation) {
                    Task { await loadAutomationData() }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

            if let automationError {
                settingsStatusMessage(automationError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
                    .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }
            }

            if isLoadingAutomation && automationPermissions.isEmpty {
                settingsCompactLoadingState("加载自动化状态")
            } else {
                VStack(spacing: 0) {
                    ForEach(Array(automationCapabilities.enumerated()), id: \.element.title) { index, capability in
                        HStack(alignment: .center, spacing: 10) {
                            Image(systemName: capability.isReady ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                                .foregroundStyle(capability.isReady ? Theme.success : Theme.warning)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(capability.title)
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(Theme.textPrimary)
                                Text(capability.detail)
                                    .font(.system(size: 11))
                                    .foregroundStyle(Theme.textTertiary)
                                    .lineLimit(2)
                            }
                            Spacer(minLength: 8)
                            Text(capability.isReady ? "可用" : "受限")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(capability.isReady ? Theme.success : Theme.warning)
                        }
                        .padding(.horizontal, 14)
                        .padding(.vertical, 10)
                        .frame(maxWidth: .infinity, alignment: .leading)
                        .overlay(alignment: .bottom) {
                            if index < automationCapabilities.count - 1 {
                                Divider().padding(.leading, 14)
                            }
                        }
                    }
                }

                if automationPermissions.isEmpty {
                    settingsStatusMessage("暂无权限状态", color: Theme.textTertiary, icon: "checkmark.circle")
                        .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }
                } else {
                    VStack(spacing: 0) {
                        ForEach(Array(automationPermissions.enumerated()), id: \.element.id) { index, permission in
                            HStack(alignment: .center, spacing: 10) {
                                Image(systemName: permission.granted ? "checkmark.circle.fill" : "exclamationmark.triangle.fill")
                                    .foregroundStyle(permission.granted ? Theme.success : Theme.warning)
                                Text(permission.name)
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(Theme.textPrimary)
                                    .lineLimit(1)
                                    .truncationMode(.middle)
                                Spacer(minLength: 12)
                                Text(permission.granted ? "已就绪" : (permission.reason ?? "需要授权"))
                                    .font(.system(size: 11))
                                    .foregroundStyle(Theme.textTertiary)
                                    .lineLimit(2)
                                    .multilineTextAlignment(.trailing)
                                    .frame(maxWidth: 220, alignment: .trailing)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 10)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .overlay(alignment: .bottom) {
                                if index < automationPermissions.count - 1 {
                                    Divider().padding(.leading, 14)
                                }
                            }
                        }
                    }
                }
            }
        }
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var automationCapabilities: [AutomationCapability] {
        let granted = Dictionary(uniqueKeysWithValues: automationPermissions.map { ($0.name, $0.granted) })
        let canOpenApps = granted["automation", default: false] && granted["shell", default: false]
        let canReadAndType = canOpenApps && granted["accessibility", default: false]
        return [
            AutomationCapability(
                title: "打开或切换应用",
                detail: "通过本机服务解析应用并执行 open，可控制豆包、飞书、浏览器等 App。",
                isReady: canOpenApps
            ),
            AutomationCapability(
                title: "读取前台窗口与应用内操作",
                detail: "依赖辅助功能权限，可读取前台应用并执行快捷键、搜索等动作。",
                isReady: canReadAndType
            ),
            AutomationCapability(
                title: "快捷指令与外部命令",
                detail: "可调用 macOS Shortcuts 和受控命令入口，执行前会展示预览确认。",
                isReady: granted["shell", default: false]
            )
        ]
    }

    @MainActor
    private func loadAutomationData() async {
        automationLoadToken += 1
        let currentToken = automationLoadToken
        isLoadingAutomation = true
        automationError = nil

        do {
            let permissions = try await apiClient.fetchAutomationPermissions()
            guard currentToken == automationLoadToken else { return }
            automationPermissions = permissions
            automationError = nil
        } catch {
            guard currentToken == automationLoadToken else { return }
            automationError = error.localizedDescription
        }

        isLoadingAutomation = false
    }
}
