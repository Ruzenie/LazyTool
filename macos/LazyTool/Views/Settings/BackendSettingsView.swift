import AppKit
import SwiftUI

struct BackendSettingsView: View {
    let apiClient: APIClient
    let serverManager: GoServerManager?

    @AppStorage("goServerPort") private var goServerPort = "8080"
    @AppStorage("logLevel") private var logLevel = "info"

    @State private var isPortValid = true
    @State private var isRestarting = false
    @State private var researchConfig = ResearchConfig()
    @State private var isLoadingResearchConfig = false
    @State private var isSavingResearchConfig = false
    @State private var researchConfigError: String?
    @State private var researchConfigNotice: String?

    @State private var logEntries: [ServerLogEntry] = []
    @State private var logFilterLevel = "info"
    @State private var isLoadingLogs = false
    @State private var logsError: String?
    @State private var logsLoadToken = 0

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            settingsPanel("后端服务") {
                serviceOverviewBlock
                    .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

                if let serverManager {
                    settingsRow("运行状态", detail: "Go 后端服务") {
                        serverStatusPill(serverManager.state)
                    }
                }

                if let endpoint = serverManager?.endpoint {
                    if endpoint.mode == .tcp {
                        settingsRow("连接地址", detail: "客户端连接地址") {
                            Text(apiClient.baseURL)
                                .font(.system(size: 12, weight: .medium, design: .monospaced))
                                .foregroundStyle(Theme.textSecondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                                .frame(maxWidth: 240, alignment: .trailing)
                        }
                    } else {
                        settingsRow("内部端点", detail: "IPC 通信地址") {
                            Text(endpoint.displayAddress)
                                .font(.system(size: 12, weight: .medium, design: .monospaced))
                                .foregroundStyle(Theme.textSecondary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                                .frame(maxWidth: 240, alignment: .trailing)
                        }
                    }
                }

                if serverManager?.endpoint.mode == .tcp {
                    settingsRow("服务端口", detail: "Go 后端监听端口") {
                    HStack(spacing: 6) {
                        if !isPortValid {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 10))
                                .foregroundStyle(Theme.danger)
                        }
                        LTTextInput(
                            "8080",
                            text: $goServerPort,
                            width: 80,
                            height: 28,
                            foregroundColor: isPortValid ? Theme.textPrimary : Theme.danger,
                            alignment: .trailing
                        )
                            .onChange(of: goServerPort) { _, newValue in
                                let filtered = newValue.filter(\.isNumber)
                                if filtered != newValue {
                                    goServerPort = filtered
                                }
                                if filtered.count > 5 {
                                    goServerPort = String(filtered.prefix(5))
                                }
                                if let port = Int(filtered), (1...65535).contains(port) {
                                    isPortValid = true
                                } else {
                                    isPortValid = !filtered.isEmpty
                                }
                            }
                    }
                    }
                }

                settingsRow("日志级别", detail: "运行日志输出") {
                    LogLevelPicker(selection: $logLevel)
                }

                HStack(spacing: 8) {
                    Text("操作")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    Spacer()
                    if isRestarting {
                        ProgressView()
                            .controlSize(.small)
                            .frame(width: 28, height: 28)
                    }
                    GhostButton(title: isRestarting ? "重启中" : "重启服务", icon: "arrow.clockwise") {
                        Task { await restartServer() }
                    }
                    .disabled(isRestarting || serverManager == nil)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
            }

            settingsPanel("联网研究预算") {
                researchConfigBlock
            }

            settingsPanel("运行日志") {
                logsBlock
            }
        }
        .task {
            await loadResearchConfig()
            await loadLogs()
        }
    }

    private var serviceOverviewBlock: some View {
        let status = serverManager.map { serverStatusInfo($0.state) } ?? ("未托管", Theme.textTertiary, "server.rack")

        return LazyVGrid(columns: [GridItem(.adaptive(minimum: 168), spacing: 10)], alignment: .leading, spacing: 10) {
            SettingsMetricTile(
                title: "状态",
                value: status.0,
                detail: serverManager == nil ? "当前实例未连接 ServerManager" : "Go 后端服务",
                icon: status.2,
                color: status.1
            )
            if let endpoint = serverManager?.endpoint {
                if endpoint.mode == .tcp {
                    SettingsMetricTile(
                        title: "HTTP API",
                        value: apiClient.baseURL,
                        detail: "客户端连接地址",
                        icon: "link",
                        color: Theme.primary
                    )
                    SettingsMetricTile(
                        title: "服务端口",
                        value: goServerPort.isEmpty ? "未设置" : goServerPort,
                        detail: isPortValid ? "本地监听端口" : "端口范围需要 1-65535",
                        icon: "number",
                        color: isPortValid ? Theme.textSecondary : Theme.danger
                    )
                } else {
                    SettingsMetricTile(
                        title: "内部端点",
                        value: endpoint.displayAddress,
                        detail: "IPC 通信地址",
                        icon: "link",
                        color: Theme.primary
                    )
                }
            }
            SettingsMetricTile(
                title: "日志级别",
                value: logLevel.uppercased(),
                detail: "运行日志过滤下限",
                icon: "text.alignleft",
                color: logLevelColor(logLevel)
            )
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var researchConfigBlock: some View {
        VStack(alignment: .leading, spacing: 16) {
            if let researchConfigError {
                settingsStatusMessage(researchConfigError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
            }
            if let researchConfigNotice {
                settingsStatusMessage(researchConfigNotice, color: Theme.success, icon: "checkmark.circle.fill")
            }

            if isLoadingResearchConfig {
                settingsCompactLoadingState("加载联网研究预算")
            } else {
                researchBudgetEditor(
                    title: "常规联网搜索",
                    subtitle: "未开启深度检索时使用",
                    budget: $researchConfig.budget
                )
                .overlay(alignment: .bottom) { Divider().padding(.horizontal, 14) }

                researchBudgetEditor(
                    title: "深度联网搜索",
                    subtitle: "同时开启「深度搜索」和「联网搜索」时使用",
                    budget: $researchConfig.deepBudget
                )
                .overlay(alignment: .bottom) { Divider().padding(.horizontal, 14) }

                researchConfigActions
            }
        }
    }

    private func researchBudgetEditor(title: String, subtitle: String, budget: Binding<ResearchBudgetConfig>) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text(subtitle)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("搜索与读取")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.leading, 4)
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 2), spacing: 10) {
                    ResearchBudgetStepper(title: "Query", detail: "最多规划和执行的查询组", value: budget.maxQueries, range: 1...32)
                    ResearchBudgetStepper(title: "候选", detail: "跨来源保留的搜索候选", value: budget.maxSearchResults, range: 1...200)
                    ResearchBudgetStepper(title: "读取", detail: "最多读取网页/文档数量", value: budget.maxFetches, range: 1...80)
                    ResearchBudgetStepper(title: "并发", detail: "搜索和读取的最大并行数", value: budget.maxConcurrency, range: 1...24)
                }
            }

            Divider()
                .background(Theme.separator)

            VStack(alignment: .leading, spacing: 8) {
                Text("输出与资源")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.leading, 4)
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 2), spacing: 10) {
                    ResearchBudgetStepper(title: "超时", detail: "单次联网研究最长秒数", value: budget.maxRunSeconds, range: 10...900, step: 10, suffix: "s")
                    ResearchBudgetStepper(title: "Token", detail: "综合输出和证据摘录预算", value: budget.maxTokens, range: 1200...128000, step: 2000)
                    ResearchBudgetStepper(title: "Provider", detail: "最多调用多少个搜索 provider", value: budget.providerQuota, range: 1...32)
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var researchConfigActions: some View {
        HStack(spacing: 8) {
            GhostButton(title: "恢复默认", icon: "arrow.counterclockwise") {
                researchConfig = ResearchConfig()
                researchConfigNotice = nil
                researchConfigError = nil
            }
            .disabled(isSavingResearchConfig)

            Spacer()

            PrimaryActionButton(title: isSavingResearchConfig ? "保存中" : "保存预算", icon: "checkmark") {
                Task { await saveResearchConfig() }
            }
            .disabled(isSavingResearchConfig || isLoadingResearchConfig)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }

    // MARK: - Run Logs

    private var logsBlock: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("最近运行日志")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    Text("来自 Go 后端的内存日志，按级别过滤")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                LogLevelPicker(selection: $logFilterLevel)
                SettingsIconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoadingLogs) {
                    Task { await loadLogs() }
                }
                .disabled(isLoadingLogs)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }
            .onChange(of: logFilterLevel) { _, _ in
                Task { await loadLogs() }
            }

            if let logsError {
                settingsStatusMessage(logsError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
                    .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }
            }

            if isLoadingLogs && logEntries.isEmpty {
                settingsCompactLoadingState("加载运行日志")
            } else if logEntries.isEmpty {
                settingsStatusMessage("暂无日志记录", color: Theme.textTertiary, icon: "doc.text")
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        ForEach(logEntries) { entry in
                            logRow(entry)
                        }
                    }
                }
                .frame(maxHeight: 320)

                HStack {
                    Text("共 \(logEntries.count) 条")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                    Spacer()
                    GhostButton(title: "复制日志", icon: "doc.on.doc") {
                        copyLogs()
                    }
                    .disabled(logEntries.isEmpty)
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .overlay(alignment: .top) { Divider().padding(.leading, 14) }
            }
        }
    }

    private func logRow(_ entry: ServerLogEntry) -> some View {
        HStack(alignment: .top, spacing: 10) {
            Text(Self.logTimeFormatter.string(from: entry.time))
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 64, alignment: .leading)
            Text(entry.level.uppercased())
                .font(.system(size: 10, weight: .semibold, design: .monospaced))
                .foregroundStyle(logLevelColor(entry.level))
                .frame(width: 48, alignment: .leading)
            Text(entry.message)
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(Theme.textSecondary)
                .textSelection(.enabled)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func copyLogs() {
        let text = logEntries
            .map { "\(Self.logTimeFormatter.string(from: $0.time)) [\($0.level.uppercased())] \($0.message)" }
            .joined(separator: "\n")
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
    }

    private static let logTimeFormatter: DateFormatter = {
        let formatter = DateFormatter()
        formatter.dateFormat = "HH:mm:ss"
        return formatter
    }()

    @MainActor
    private func loadLogs() async {
        logsLoadToken += 1
        let currentToken = logsLoadToken
        isLoadingLogs = true
        logsError = nil
        defer { isLoadingLogs = false }

        do {
            let entries = try await apiClient.fetchServerLogs(level: logFilterLevel, limit: 300)
            guard currentToken == logsLoadToken else { return }
            logEntries = entries.reversed()
        } catch {
            guard currentToken == logsLoadToken else { return }
            logsError = error.localizedDescription
        }
    }

    @MainActor
    private func restartServer() async {
        guard let serverManager else { return }
        isRestarting = true
        defer { isRestarting = false }
        serverManager.stop()
        try? await Task.sleep(for: .seconds(1))
        try? await serverManager.start()
    }

    private func serverStatusPill(_ state: ServerState) -> some View {
        let (title, color, icon) = serverStatusInfo(state)
        return StatusPill(title, color: color, icon: icon)
    }

    private func serverStatusInfo(_ state: ServerState) -> (String, Color, String) {
        switch state {
        case .idle:
            return ("未启动", Theme.textTertiary, "power")
        case .starting:
            return ("启动中", Theme.warning, "arrow.clockwise")
        case .running:
            return ("运行中", Theme.success, "checkmark.circle.fill")
        case .error:
            return ("异常", Theme.danger, "exclamationmark.triangle.fill")
        case .stopped:
            return ("已停止", Theme.textSecondary, "stop.circle.fill")
        }
    }

    @MainActor
    private func loadResearchConfig() async {
        guard !isLoadingResearchConfig else { return }
        isLoadingResearchConfig = true
        researchConfigError = nil
        researchConfigNotice = nil
        defer { isLoadingResearchConfig = false }

        do {
            researchConfig = try await apiClient.fetchResearchConfig()
        } catch {
            researchConfigError = error.localizedDescription
        }
    }

    @MainActor
    private func saveResearchConfig() async {
        guard !isSavingResearchConfig else { return }
        isSavingResearchConfig = true
        researchConfigError = nil
        researchConfigNotice = nil
        defer { isSavingResearchConfig = false }

        do {
            researchConfig = try await apiClient.updateResearchConfig(researchConfig)
            researchConfigNotice = "已保存联网研究预算"
        } catch {
            researchConfigError = error.localizedDescription
        }
    }
}
