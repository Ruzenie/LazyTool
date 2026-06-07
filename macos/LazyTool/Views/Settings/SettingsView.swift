import SwiftUI

public struct SettingsView: View {
    public let section: SettingsCategory
    public let apiClient: APIClient
    public let serverManager: GoServerManager?

    @AppStorage("launchAtLogin") private var launchAtLogin = false
    @AppStorage("goServerPort") private var goServerPort = "8080"
    @AppStorage("logLevel") private var logLevel = "info"
    @AppStorage("systemNotifications") private var systemNotifications = true
    @AppStorage("telegramBotToken") private var telegramBotToken = ""
    @AppStorage("telegramChatID") private var telegramChatID = ""
    @AppStorage("webhookURL") private var webhookURL = ""

    @State private var isPortValid = true
    @State private var isRestarting = false
    @State private var providers: [LLMProviderInfo] = []
    @State private var providerProtocols: [ProviderProtocolInfo] = Self.defaultProtocols
    @State private var providerModels: [String: [String]] = [:]
    @State private var selectedProviderName: String?
    @State private var agentConfig: AppAgentConfig?
    @State private var agentProviderName = ""
    @State private var agentModel = ""
    @State private var mediaConfig = MediaConfigPayload()
    @State private var mediaImageProviderName = ""
    @State private var mediaImageModel = ""
    @State private var mediaVideoProviderName = ""
    @State private var mediaVideoModel = ""
    @State private var isCreatingProvider = false
    @State private var selectedPresetID = "custom"
    @State private var providerName = ""
    @State private var providerAPIKey = ""
    @State private var clearProviderAPIKey = false
    @State private var providerBaseURL = ""
    @State private var providerDefaultModel = ""
    @State private var providerProtocol = "openai_chat_completions"
    @State private var providerKind: ProviderKind = .text
    @State private var providerModelsText = ""
    @State private var showModelList = false
    @State private var isLoadingProviders = false
    @State private var isLoadingAgentConfig = false
    @State private var isLoadingMediaConfig = false
    @State private var isSavingProvider = false
    @State private var isSavingAgentConfig = false
    @State private var isSavingMediaConfig = false
    @State private var isDeletingProvider = false
    @State private var isProbingModels = false
    @State private var loadingModelProviders: Set<String> = []
    @State private var apiError: String?
    @State private var apiNotice: String?
    @State private var automationPermissions: [AutomationPermissionStatus] = []
    @State private var automationAudit: [AutomationAuditEntry] = []
    @State private var automationError: String?
    @State private var isLoadingAutomation = false
    @State private var automationLoadToken = 0
    @State private var researchConfig = ResearchConfig()
    @State private var isLoadingResearchConfig = false
    @State private var isSavingResearchConfig = false
    @State private var researchConfigError: String?
    @State private var researchConfigNotice: String?

    public init(section: SettingsCategory, apiClient: APIClient, serverManager: GoServerManager? = nil) {
        self.section = section
        self.apiClient = apiClient
        self.serverManager = serverManager
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                header
                selectedSection
            }
            .padding(24)
        }
        .background(Theme.workspace)
        .task(id: section) {
            if section == .api {
                await loadProvidersIfNeeded()
            }
            if section == .general || section == .notifications {
                await loadAutomationData()
            }
            if section == .backend {
                await loadResearchConfig()
            }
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
        .padding(18)
        .feishuPanel()
    }

    @ViewBuilder
    private var selectedSection: some View {
        switch section {
        case .general:
            generalSection
        case .api:
            apiSection
        case .agentLibrary:
            AgentLibrarySettingsView(apiClient: apiClient)
        case .backend:
            backendSection
        case .notifications:
            notificationsSection
        case .about:
            aboutSection
        }
    }

    private var generalSection: some View {
        VStack(alignment: .leading, spacing: 18) {
            settingsPanel("应用") {
                settingsRow("开机自启动", detail: "launchd 登录项") {
                    Toggle("", isOn: $launchAtLogin)
                        .labelsHidden()
                        .toggleStyle(.switch)
                }
            }

            automationPanel
        }
    }

    private var apiSection: some View {
        VStack(alignment: .leading, spacing: 18) {
            settingsPanel("应用驱动 AI") {
                agentConfigBlock
            }

            if let apiError {
                statusMessage(apiError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
            }

            if let apiNotice {
                statusMessage(apiNotice, color: Theme.success, icon: "checkmark.circle.fill")
            }

            settingsPanel("媒体生成") {
                mediaConfigBlock
            }

            settingsPanel("模型提供商") {
                apiToolbar

                if isCreatingProvider {
                    createProviderWizard
                } else {
                    providerDashboard
                }
            }
        }
    }

    private var backendSection: some View {
        VStack(alignment: .leading, spacing: 18) {
            settingsPanel("服务") {
                if let serverManager {
                    settingsRow("运行状态", detail: "Go 后端服务") {
                        serverStatusPill(serverManager.state)
                    }
                }

                settingsRow("HTTP API", detail: "客户端连接地址") {
                    Text(apiClient.baseURL)
                        .font(.system(size: 12, weight: .medium, design: .monospaced))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .frame(width: 240, alignment: .trailing)
                }

                settingsRow("服务端口", detail: "Go 后端监听端口") {
                    HStack(spacing: 6) {
                        if !isPortValid {
                            Image(systemName: "exclamationmark.triangle.fill")
                                .font(.system(size: 10))
                                .foregroundStyle(Theme.danger)
                        }
                        TextField("8080", text: $goServerPort)
                            .textFieldStyle(.plain)
                            .font(.system(size: 12, weight: .medium, design: .monospaced))
                            .foregroundStyle(isPortValid ? Theme.textPrimary : Theme.danger)
                            .multilineTextAlignment(.trailing)
                            .frame(width: 80, height: 30)
                            .padding(.horizontal, 10)
                            .background(Theme.panelBackground)
                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                            .overlay(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .stroke(isPortValid ? Theme.separator : Theme.danger, lineWidth: Theme.hairline)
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

                settingsRow("日志级别", detail: "运行日志输出") {
                    LogLevelPicker(selection: $logLevel)
                }

                settingsRow("操作", detail: "端口或日志变更后需重启") {
                    HStack(spacing: 8) {
                        if isRestarting {
                            ProgressView()
                                .controlSize(.small)
                                .frame(width: 32, height: 32)
                        }
                        GhostButton(title: isRestarting ? "重启中" : "重启服务", icon: "arrow.clockwise") {
                            Task { await restartServer() }
                        }
                        .disabled(isRestarting || serverManager == nil)
                    }
                }
            }

            settingsPanel("联网研究预算") {
                researchConfigBlock
            }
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

    private var notificationsSection: some View {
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

            StyledTextInput(
                title: "Telegram Chat ID",
                placeholder: "chat id",
                text: $telegramChatID,
                width: 220
            )

            StyledTextInput(
                title: "Webhook URL",
                placeholder: "https://...",
                text: $webhookURL
            )
        }
    }

    private var researchConfigBlock: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("搜索、读取、并发和综合输出上限")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text("深度联网搜索开启时使用深度预算；并发控制同时影响 query 搜索和网页读取。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                StatusPill("深度并发 \(researchConfig.deepBudget.maxConcurrency)", color: Theme.textTertiary, icon: "rectangle.3.group")
                IconActionButton(icon: "arrow.clockwise", help: "刷新联网研究预算", isLoading: isLoadingResearchConfig) {
                    Task { await loadResearchConfig() }
                }
                .disabled(isLoadingResearchConfig || isSavingResearchConfig)
            }

            if let researchConfigError {
                statusMessage(researchConfigError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
            }
            if let researchConfigNotice {
                statusMessage(researchConfigNotice, color: Theme.success, icon: "checkmark.circle.fill")
            }

            if isLoadingResearchConfig {
                compactLoadingState("加载联网研究预算")
            } else {
                researchBudgetEditor(
                    title: "常规联网搜索",
                    subtitle: "未开启深度检索时使用",
                    budget: $researchConfig.budget
                )
                researchBudgetEditor(
                    title: "深度联网搜索",
                    subtitle: "同时开启“深度搜索”和“联网搜索”时使用",
                    budget: $researchConfig.deepBudget
                )
                researchConfigActions
            }
        }
    }

    private func researchBudgetEditor(title: String, subtitle: String, budget: Binding<ResearchBudgetConfig>) -> some View {
        VStack(alignment: .leading, spacing: 14) {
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
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 4), spacing: 8) {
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
                LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 3), spacing: 8) {
                    ResearchBudgetStepper(title: "超时", detail: "单次联网研究最长秒数", value: budget.maxRunSeconds, range: 10...900, step: 10, suffix: "s")
                    ResearchBudgetStepper(title: "Token", detail: "综合输出和证据摘录预算", value: budget.maxTokens, range: 1200...128000, step: 2000)
                    ResearchBudgetStepper(title: "Provider", detail: "最多调用多少个搜索 provider", value: budget.providerQuota, range: 1...32)
                }
            }
        }
        .padding(12)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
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
    }

    private var aboutSection: some View {
        settingsPanel("版本") {
            settingsRow("LazyTool") {
                StatusPill(appVersion, color: Theme.textTertiary)
            }
            settingsRow("后端接口") {
                StatusPill(apiClient.baseURL, color: Theme.textTertiary, icon: "link")
            }
        }
    }

    private var apiToolbar: some View {
        HStack(spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text(isCreatingProvider ? "新增供应商" : "已配置供应商")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Text(isCreatingProvider ? "选择预设标签只会填充协议和请求地址，模型由你手动输入或探测后选择。" : "这里只显示已经配置 Key 的供应商。")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            if isCreatingProvider {
                GhostButton(title: "返回列表", icon: "chevron.left") {
                    cancelEditing()
                }
            } else {
                PrimaryActionButton(title: "新增", icon: "plus") {
                    startNewProvider()
                }
                IconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoadingProviders) {
                    Task { await loadProviders() }
                }
                .disabled(isLoadingProviders)
            }
        }
    }

    private var agentConfigBlock: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("专用模型")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text("只影响首页的应用驱动 AI；未配置时使用本地动作。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                StatusPill(agentConfig?.ready == true ? "已启用" : "未启用", color: agentConfig?.ready == true ? Theme.success : Theme.textTertiary, icon: agentConfig?.ready == true ? "checkmark.circle.fill" : "minus.circle")
                IconActionButton(icon: "arrow.clockwise", help: "刷新 Agent 配置", isLoading: isLoadingAgentConfig) {
                    Task { await loadAgentConfig() }
                }
                .disabled(isLoadingAgentConfig)
            }

            if isLoadingAgentConfig && agentConfig == nil {
                loadingState
            } else if configuredProviders.isEmpty {
                statusMessage("先在下面新增一个可用的模型供应商，再给应用驱动 AI 单独选择 provider 和模型。", color: Theme.textTertiary, icon: "network.slash")
            } else {
                agentProviderChooser

                if !agentProviderName.isEmpty && selectedAgentProvider == nil {
                    statusMessage("当前 Agent provider 不可用，请重新选择。", color: Theme.warning, icon: "exclamationmark.triangle.fill")
                }

                StyledTextInput(
                    title: "模型",
                    help: "专用于应用驱动 AI，手动输入或先拉取模型后选择",
                    placeholder: "model-id",
                    text: $agentModel
                )

                if !agentModelChoices.isEmpty {
                    agentModelChoiceGrid(agentModelChoices)
                }

                agentConfigActions
            }
        }
    }

    private var agentProviderChooser: some View {
        VStack(alignment: .leading, spacing: 9) {
            HStack {
                Text("Provider")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                Text("仅显示已配置 Key 的供应商")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }

            LazyVGrid(columns: [GridItem(.adaptive(minimum: 178), spacing: 8)], alignment: .leading, spacing: 8) {
                ForEach(sortedProviders) { provider in
                    AgentProviderOptionButton(
                        title: providerDisplayName(provider.name),
                        subtitle: provider.defaultModel,
                        isSelected: agentProviderName == provider.name
                    ) {
                        selectAgentProvider(provider)
                    }
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var agentConfigActions: some View {
        HStack(spacing: 8) {
            if let selectedAgentProvider {
                GhostButton(
                    title: loadingModelProviders.contains(selectedAgentProvider.name) ? "拉取中" : "拉取模型",
                    icon: "antenna.radiowaves.left.and.right"
                ) {
                    Task { await loadModels(for: selectedAgentProvider) }
                }
                .disabled(!selectedAgentProvider.available || loadingModelProviders.contains(selectedAgentProvider.name))
            }
            Spacer()
            GhostButton(title: "停用", icon: "pause") {
                Task { await clearAgentConfig() }
            }
            .disabled(isSavingAgentConfig || isLoadingAgentConfig || !hasAgentConfigDraft)

            PrimaryActionButton(title: isSavingAgentConfig ? "保存中" : "保存", icon: "checkmark") {
                Task { await saveAgentConfig() }
            }
            .disabled(!canSaveAgentConfig || isSavingAgentConfig || isLoadingAgentConfig)
        }
    }

    private var mediaConfigBlock: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("图片与视频模型")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text("用于媒体生成任务；可分别指定 provider 和默认模型。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                StatusPill(hasMediaConfig ? "已配置" : "未配置", color: hasMediaConfig ? Theme.success : Theme.textTertiary, icon: hasMediaConfig ? "checkmark.circle.fill" : "minus.circle")
                IconActionButton(icon: "arrow.clockwise", help: "刷新媒体配置", isLoading: isLoadingMediaConfig) {
                    Task { await loadMediaConfig() }
                }
                .disabled(isLoadingMediaConfig || isSavingMediaConfig)
            }

            if isLoadingMediaConfig {
                compactLoadingState("加载媒体生成配置")
            } else {
                mediaModelEditor(
                    title: "图片",
                    detail: "图像生成 provider 和默认模型",
                    providers: imageProviders,
                    selectedProviderName: $mediaImageProviderName,
                    selectedModel: $mediaImageModel,
                    modelChoices: mediaImageModelChoices
                )

                mediaModelEditor(
                    title: "视频",
                    detail: "视频生成 provider 和默认模型",
                    providers: videoProviders,
                    selectedProviderName: $mediaVideoProviderName,
                    selectedModel: $mediaVideoModel,
                    modelChoices: mediaVideoModelChoices
                )

                mediaConfigActions
            }
        }
    }

    private func mediaModelEditor(
        title: String,
        detail: String,
        providers: [LLMProviderInfo],
        selectedProviderName: Binding<String>,
        selectedModel: Binding<String>,
        modelChoices: [String]
    ) -> some View {
        let selectedProvider = providers.first { $0.name == selectedProviderName.wrappedValue }

        return VStack(alignment: .leading, spacing: 10) {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text(detail)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                if let selectedProvider {
                    IconActionButton(
                        icon: "arrow.clockwise",
                        help: "拉取模型",
                        isLoading: loadingModelProviders.contains(selectedProvider.name)
                    ) {
                        Task { await loadModels(for: selectedProvider) }
                    }
                    .disabled(selectedProvider.kind != .text || !selectedProvider.available || loadingModelProviders.contains(selectedProvider.name))
                }
            }

            if providers.isEmpty {
                statusMessage("暂无可用\(title)供应商，请先新增\(title)类型 provider。", color: Theme.textTertiary, icon: "network.slash")
            } else {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 178), spacing: 8)], alignment: .leading, spacing: 8) {
                    ForEach(providers) { provider in
                        AgentProviderOptionButton(
                            title: providerDisplayName(provider.name),
                            subtitle: provider.defaultModel,
                            isSelected: selectedProviderName.wrappedValue == provider.name
                        ) {
                            if selectedProviderName.wrappedValue != provider.name {
                                selectedModel.wrappedValue = provider.defaultModel
                            }
                            selectedProviderName.wrappedValue = provider.name
                            apiError = nil
                            apiNotice = nil
                        }
                    }
                }

                StyledTextInput(
                    title: "模型",
                    help: "手动输入或从拉取到的模型中选择",
                    placeholder: "model-id",
                    text: selectedModel
                )

                if !modelChoices.isEmpty {
                    LazyVGrid(columns: [GridItem(.adaptive(minimum: 148), spacing: 8)], alignment: .leading, spacing: 8) {
                        ForEach(modelChoices, id: \.self) { model in
                            ModelChoiceButton(
                                title: model,
                                isSelected: selectedModel.wrappedValue == model
                            ) {
                                selectedModel.wrappedValue = model
                            }
                        }
                    }
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var mediaConfigActions: some View {
        HStack(spacing: 8) {
            GhostButton(title: "清空", icon: "xmark") {
                mediaImageProviderName = ""
                mediaImageModel = ""
                mediaVideoProviderName = ""
                mediaVideoModel = ""
                apiError = nil
                apiNotice = nil
            }
            .disabled(isSavingMediaConfig)

            Spacer()

            PrimaryActionButton(title: isSavingMediaConfig ? "保存中" : "保存媒体配置", icon: "checkmark") {
                Task { await saveMediaConfig() }
            }
            .disabled(!canSaveMediaConfig || isSavingMediaConfig || isLoadingMediaConfig)
        }
    }

    private var providerDashboard: some View {
        VStack(alignment: .leading, spacing: 12) {
            if isLoadingProviders && providers.isEmpty {
                loadingState
            } else if providers.isEmpty {
                statusMessage("暂无供应商，点击新增开始配置。", color: Theme.textTertiary, icon: "network.slash")
            } else {
                providerList
            }

            if let selectedProvider {
                editProviderForm(provider: selectedProvider)
            }
        }
    }

    private var providerList: some View {
        VStack(alignment: .leading, spacing: 12) {
            providerListSection(title: "文本", providers: textProviders)
            providerListSection(title: "图片", providers: imageProviders)
            providerListSection(title: "视频", providers: videoProviders)
        }
    }

    private func providerListSection(title: String, providers: [LLMProviderInfo]) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
                .padding(.horizontal, 4)
            if providers.isEmpty {
                statusMessage("暂无\(title)供应商。", color: Theme.textTertiary, icon: "network.slash")
            } else {
                VStack(spacing: 10) {
                    ForEach(providers) { provider in
                        providerRow(provider)
                    }
                }
            }
        }
    }

    private var createProviderWizard: some View {
        VStack(alignment: .leading, spacing: 14) {
            presetChooser
            providerForm(mode: .create, provider: nil)
        }
    }

    private var presetChooser: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text("配置标签")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                Text("预设 / 自定义")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }

            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 96, maximum: 170), spacing: 8, alignment: .leading)],
                alignment: .leading,
                spacing: 8
            ) {
                ForEach(ProviderPresetCatalog.all) { preset in
                    ProviderPresetChip(
                        preset: preset,
                        isSelected: selectedPresetID == preset.id
                    ) {
                        selectPreset(preset)
                    }
                }
            }
        }
        .padding(12)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private func editProviderForm(provider: LLMProviderInfo) -> some View {
        providerForm(mode: .edit, provider: provider)
    }

    private func providerForm(mode: ProviderFormMode, provider: LLMProviderInfo?) -> some View {
        let isCreate = mode == .create

        return VStack(alignment: .leading, spacing: 12) {
            formHeader(mode: mode, provider: provider)

            StyledTextInput(
                title: "名称",
                help: "保存后作为 provider id",
                placeholder: providerNamePlaceholder,
                text: $providerName,
                isDisabled: !isCreate
            )

            StyledTextInput(
                title: "API Key",
                help: apiKeyHelpText,
                placeholder: isCreate ? "粘贴 API Key" : "留空保持现有 Key",
                text: $providerAPIKey,
                isSecure: true
            )

            if !isCreate {
                settingsRow("Key 操作", detail: "保存时同时清空当前 Key") {
                    PillButton(title: "清空 API Key", isSelected: clearProviderAPIKey, role: .danger) {
                        clearProviderAPIKey.toggle()
                    }
                }
            }

            StyledTextInput(
                title: "默认模型",
                help: "手动输入，或用模型探针后从结果中选择",
                placeholder: "model-id",
                text: $providerDefaultModel
            )

            providerKindSelector(isCreate: isCreate)
            protocolSelector
            StyledTextInput(
                title: "请求地址",
                help: "Base URL，不要以 / 结尾",
                placeholder: "https://api.example.com/v1",
                text: $providerBaseURL
            )

            modelListBlock(mode: mode, provider: provider)

            formActions(mode: mode)
        }
        .padding(14)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func formHeader(mode: ProviderFormMode, provider: LLMProviderInfo?) -> some View {
        HStack(spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text(mode == .create ? "连接信息" : "编辑 \(providerDisplayName(provider?.name ?? ""))")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Text(mode == .create ? "填写名称、Key 和模型；预设标签只负责协议和请求地址。" : "可更新 Key、模型、协议和请求地址。")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            if mode == .edit, let provider {
                StatusPill(
                    provider.apiKeyConfigured ? "已配置 Key" : "未配置 Key",
                    color: provider.apiKeyConfigured ? Theme.success : Theme.textTertiary,
                    icon: provider.apiKeyConfigured ? "checkmark.circle.fill" : "minus.circle"
                )
            }
        }
    }

    private func presetSummary(_ preset: ProviderPreset) -> some View {
        HStack(spacing: 10) {
            providerMetric("类型", value: preset.kind.title)
            providerMetric("协议", value: protocolLabel(preset.protocol))
            providerMetric("请求地址", value: preset.baseURL)
        }
    }

    private func providerKindSelector(isCreate: Bool) -> some View {
        settingsRow("类型", detail: isCreate ? "决定可选协议和用途" : "编辑时保持现有类型") {
            HStack(spacing: 8) {
                ForEach(ProviderKind.allCases) { kind in
                    PillButton(title: kind.title, isSelected: providerKind == kind) {
                        if isCreate {
                            providerKind = kind
                            ensureProtocolSupportedByKind()
                        }
                    }
                    .disabled(!isCreate)
                }
            }
        }
    }

    private var protocolSelector: some View {
        VStack(alignment: .leading, spacing: 8) {
            VStack(alignment: .leading, spacing: 3) {
                Text("协议")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Text(protocolDescription(providerProtocol))
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }

            LazyVGrid(columns: [GridItem(.adaptive(minimum: 230), spacing: 8)], alignment: .leading, spacing: 8) {
                ForEach(filteredProviderProtocols) { item in
                    ProtocolOptionButton(
                        title: item.label,
                        isSelected: providerProtocol == item.id
                    ) {
                        providerProtocol = item.id
                    }
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func modelListBlock(mode: ProviderFormMode, provider: LLMProviderInfo?) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text("模型列表")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    Text("探测后可点击模型填入默认模型，也可以手动维护列表。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                if mode == .create {
                    GhostButton(title: isProbingModels ? "探测中" : "模型探针", icon: "antenna.radiowaves.left.and.right") {
                        Task { await probeModels() }
                    }
                    .disabled(providerKind != .text || !canProbeModels || isProbingModels)
                } else if let provider {
                    IconActionButton(
                        icon: "arrow.clockwise",
                        help: "从 provider 拉取模型",
                        isLoading: loadingModelProviders.contains(provider.name)
                    ) {
                        Task { await loadModels(for: provider) }
                    }
                    .disabled(provider.kind != .text || !provider.available || loadingModelProviders.contains(provider.name))
                }
                GhostButton(title: showModelList ? "收起" : "展开", icon: showModelList ? "chevron.up" : "chevron.down") {
                    showModelList.toggle()
                }
            }

            if !formModelChoices.isEmpty {
                modelChoiceGrid(formModelChoices)
            }

            if showModelList {
                StyledTextArea(
                    placeholder: "每行一个模型，也支持逗号分隔",
                    text: $providerModelsText
                )
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func formActions(mode: ProviderFormMode) -> some View {
        HStack {
            if mode == .edit {
                DangerButton(title: "删除") {
                    Task { await deleteSelectedProvider() }
                }
                .disabled(selectedProviderName == nil || isDeletingProvider || isSavingProvider)
            }
            Spacer()
            GhostButton(title: "取消") {
                cancelEditing()
            }
            .disabled(isSavingProvider || isDeletingProvider)

            PrimaryActionButton(title: "保存", icon: "checkmark") {
                Task { await saveProvider() }
            }
            .disabled(!canSaveProvider || isSavingProvider || isDeletingProvider)
        }
    }

    private var loadingState: some View {
        HStack(spacing: 10) {
            ProgressView()
                .controlSize(.small)
            Text("加载中")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(maxWidth: .infinity, minHeight: 96)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private var automationPanel: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text("应用控制能力")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                IconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoadingAutomation) {
                    Task { await loadAutomationData() }
                }
                .disabled(isLoadingAutomation)
            }

            if let automationError {
                statusMessage(automationError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
            }

            if isLoadingAutomation && automationPermissions.isEmpty && automationAudit.isEmpty {
                compactLoadingState("加载自动化状态")
            } else {
                VStack(spacing: 8) {
                    ForEach(automationCapabilities) { capability in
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
                            Spacer()
                            Text(capability.isReady ? "可用" : "受限")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(capability.isReady ? Theme.success : Theme.warning)
                        }
                        .padding(10)
                        .background(Theme.raisedBackground)
                        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                    }
                }

                if automationPermissions.isEmpty {
                    statusMessage("暂无权限状态", color: Theme.textTertiary, icon: "checkmark.circle")
                } else {
                    VStack(spacing: 8) {
                        ForEach(automationPermissions) { permission in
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
                            .padding(10)
                            .background(Theme.raisedBackground)
                            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                        }
                    }
                }

            }
        }
        .padding(16)
        .feishuPanel()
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

    private var sortedProviders: [LLMProviderInfo] {
        configuredProviders.sorted { providerDisplayName($0.name) < providerDisplayName($1.name) }
    }

    private var textProviders: [LLMProviderInfo] {
        sortedProviders.filter { $0.kind == .text }
    }

    private var imageProviders: [LLMProviderInfo] {
        sortedProviders.filter { $0.kind == .image }
    }

    private var videoProviders: [LLMProviderInfo] {
        sortedProviders.filter { $0.kind == .video }
    }

    private var configuredProviders: [LLMProviderInfo] {
        providers.filter(\.apiKeyConfigured)
    }

    private var selectedProvider: LLMProviderInfo? {
        guard let selectedProviderName else { return nil }
        return configuredProviders.first { $0.name == selectedProviderName }
    }

    private var selectedAgentProvider: LLMProviderInfo? {
        textProviders.first { $0.name == agentProviderName }
    }

    private var selectedMediaImageProvider: LLMProviderInfo? {
        imageProviders.first { $0.name == mediaImageProviderName }
    }

    private var selectedMediaVideoProvider: LLMProviderInfo? {
        videoProviders.first { $0.name == mediaVideoProviderName }
    }

    private var selectedPreset: ProviderPreset? {
        ProviderPresetCatalog.all.first { $0.id == selectedPresetID }
    }

    private var canSaveAgentConfig: Bool {
        selectedAgentProvider != nil &&
            !agentModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var hasAgentConfigDraft: Bool {
        !agentProviderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ||
            !agentModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty ||
            agentConfig?.ready == true
    }

    private var agentModelChoices: [String] {
        guard let provider = selectedAgentProvider else { return [] }
        return knownModels(for: provider)
    }

    private var mediaImageModelChoices: [String] {
        guard let provider = selectedMediaImageProvider else { return [] }
        return knownModels(for: provider)
    }

    private var mediaVideoModelChoices: [String] {
        guard let provider = selectedMediaVideoProvider else { return [] }
        return knownModels(for: provider)
    }

    private var hasMediaConfig: Bool {
        hasCompleteImageMediaConfig || hasCompleteVideoMediaConfig
    }

    private var canSaveMediaConfig: Bool {
        let imageEmpty = mediaImageProviderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            mediaImageModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let videoEmpty = mediaVideoProviderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            mediaVideoModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return !hasPartialMediaConfig &&
            (imageEmpty || hasCompleteImageMediaConfig) &&
            (videoEmpty || hasCompleteVideoMediaConfig)
    }

    private var hasPartialMediaConfig: Bool {
        (mediaImageProviderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty != mediaImageModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty) ||
            (mediaVideoProviderName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty != mediaVideoModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
    }

    private var hasCompleteImageMediaConfig: Bool {
        selectedMediaImageProvider != nil &&
            !mediaImageModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var hasCompleteVideoMediaConfig: Bool {
        selectedMediaVideoProvider != nil &&
            !mediaVideoModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var canSaveProvider: Bool {
        let hasRequiredKey = isCreatingProvider
            ? !providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            : (selectedProvider?.apiKeyConfigured == true || !providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || clearProviderAPIKey)
        return !providerName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerDefaultModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerProtocol.isEmpty &&
            hasRequiredKey
    }

    private var filteredProviderProtocols: [ProviderProtocolInfo] {
        let supported = Set(providerKind.supportedProtocols)
        let filtered = providerProtocols.filter { supported.contains($0.id) }
        if filtered.isEmpty {
            return providerKind.supportedProtocols.map { id in
                ProviderProtocolInfo(id: id, label: id, description: "")
            }
        }
        return filtered
    }

    private var canProbeModels: Bool {
        !providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerProtocol.isEmpty
    }

    private var formModelChoices: [String] {
        parseModelsText()
    }

    private var providerNamePlaceholder: String {
        if let selectedPreset, selectedPreset.id != "custom" {
            return "\(selectedPreset.name)-main"
        }
        return "my-provider"
    }

    private var apiKeyHelpText: String {
        if isCreatingProvider {
            return "保存前需要填写 Key；模型探针也会使用它"
        }
        return selectedProvider?.apiKeyConfigured == true ? "留空保持现有 Key" : "当前未配置"
    }

    private var appVersion: String {
        let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String
        return version ?? "1.0.0"
    }

    private func settingsPanel<Content: View>(_ title: String, @ViewBuilder content: () -> Content) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            Text(title)
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)
            VStack(alignment: .leading, spacing: 10) {
                content()
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(16)
        .feishuPanel()
    }

    private func settingsRow<Content: View>(
        _ title: String,
        detail: String? = nil,
        @ViewBuilder control: () -> Content
    ) -> some View {
        HStack(alignment: .center, spacing: 16) {
            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                if let detail {
                    Text(detail)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
            }
            Spacer(minLength: 16)
            control()
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func providerRow(_ provider: LLMProviderInfo) -> some View {
        let models = knownModels(for: provider)
        let isSelected = selectedProviderName == provider.name && !isCreatingProvider

        return VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 8) {
                        Text(providerDisplayName(provider.name))
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        StatusPill(
                            provider.available ? "可用" : "未配置",
                            color: provider.available ? Theme.success : Theme.textTertiary,
                            icon: provider.available ? "checkmark.circle.fill" : "minus.circle"
                        )
                    }
                    Text(provider.name)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }

                Spacer()

                HStack(spacing: 8) {
                    IconActionButton(
                        icon: "arrow.clockwise",
                        help: "刷新模型",
                        isLoading: loadingModelProviders.contains(provider.name)
                    ) {
                        Task { await loadModels(for: provider) }
                    }
                    .disabled(provider.kind != .text || !provider.available || loadingModelProviders.contains(provider.name))

                    GhostButton(title: "编辑", icon: "pencil") {
                        selectProvider(provider)
                    }
                }
            }

            HStack(spacing: 10) {
                providerMetric("协议", value: protocolLabel(provider.protocol))
                providerMetric("默认模型", value: provider.defaultModel)
                providerMetric("模型数", value: "\(models.count)")
            }

            Text(provider.baseURL)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
                .lineLimit(1)
                .truncationMode(.middle)
        }
        .padding(14)
        .background(isSelected ? Theme.selectedBackground : Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.16) : Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func providerMetric(_ title: String, value: String) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.system(size: 10))
                .foregroundStyle(Theme.textTertiary)
            Text(value.isEmpty ? "-" : value)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(1)
                .truncationMode(.middle)
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    private func modelChoiceGrid(_ models: [String]) -> some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 148), spacing: 8)], alignment: .leading, spacing: 8) {
            ForEach(models, id: \.self) { model in
                ModelChoiceButton(
                    title: model,
                    isSelected: providerDefaultModel == model
                ) {
                    providerDefaultModel = model
                }
            }
        }
    }

    private func agentModelChoiceGrid(_ models: [String]) -> some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 148), spacing: 8)], alignment: .leading, spacing: 8) {
            ForEach(models, id: \.self) { model in
                ModelChoiceButton(
                    title: model,
                    isSelected: agentModel == model
                ) {
                    agentModel = model
                }
            }
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func statusMessage(_ message: String, color: Color, icon: String) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
            Text(message)
                .font(.system(size: 12))
                .lineLimit(2)
            Spacer()
        }
        .foregroundStyle(color)
        .padding(12)
        .background(color.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private func compactLoadingState(_ message: String) -> some View {
        HStack(spacing: 8) {
            ProgressView()
                .controlSize(.small)
            Text(message)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .lineLimit(1)
            Spacer()
        }
        .padding(12)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private func knownModels(for provider: LLMProviderInfo) -> [String] {
        providerModels[provider.name] ?? provider.models
    }

    private func providerDisplayName(_ name: String) -> String {
        ProviderPresetCatalog.all.first { $0.name == name }?.title ?? name
            .split(separator: "-")
            .map { $0.capitalized }
            .joined(separator: " ")
    }

    private func protocolLabel(_ id: String) -> String {
        providerProtocols.first { $0.id == id }?.label ?? id
    }

    private func protocolDescription(_ id: String) -> String {
        providerProtocols.first { $0.id == id }?.description ?? ""
    }

    private func startNewProvider() {
        isCreatingProvider = true
        selectedProviderName = nil
        selectPreset(ProviderPresetCatalog.defaultPreset)
        providerAPIKey = ""
        apiError = nil
        apiNotice = nil
    }

    private func selectPreset(_ preset: ProviderPreset) {
        selectedPresetID = preset.id
        providerName = ""
        providerBaseURL = preset.baseURL
        providerDefaultModel = ""
        providerKind = preset.kind
        providerProtocol = preset.protocol
        ensureProtocolSupportedByKind()
        providerModelsText = ""
        clearProviderAPIKey = false
        showModelList = false
    }

    private func selectProvider(_ provider: LLMProviderInfo) {
        isCreatingProvider = false
        selectedProviderName = provider.name
        selectedPresetID = "custom"
        providerName = provider.name
        providerAPIKey = ""
        clearProviderAPIKey = false
        providerBaseURL = provider.baseURL
        providerDefaultModel = provider.defaultModel
        providerKind = provider.kind
        providerProtocol = provider.protocol
        ensureProtocolSupportedByKind()
        providerModelsText = knownModels(for: provider).joined(separator: "\n")
        showModelList = false
        apiError = nil
        apiNotice = nil
    }

    private func selectAgentProvider(_ provider: LLMProviderInfo) {
        if agentProviderName != provider.name {
            agentModel = ""
        }
        agentProviderName = provider.name
        apiError = nil
        apiNotice = nil
    }

    private func ensureProtocolSupportedByKind() {
        if !providerKind.supportedProtocols.contains(providerProtocol) {
            providerProtocol = providerKind.supportedProtocols.first ?? providerProtocol
        }
    }

    private func applyAgentConfig(_ config: AppAgentConfig) {
        agentConfig = config
        agentProviderName = config.provider
        agentModel = config.model
    }

    private func applyMediaConfig(_ config: MediaConfigPayload) {
        mediaConfig = config
        mediaImageProviderName = config.image?.provider ?? ""
        mediaImageModel = config.image?.model ?? ""
        mediaVideoProviderName = config.video?.provider ?? ""
        mediaVideoModel = config.video?.model ?? ""
    }

    private func cancelEditing() {
        isCreatingProvider = false
        selectedProviderName = nil
        clearProviderAPIKey = false
        showModelList = false
    }

    private func parseModelsText() -> [String] {
        providerModelsText
            .components(separatedBy: CharacterSet(charactersIn: ",\n"))
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    private func modelsFromText() -> [String] {
        let models = parseModelsText()
        if models.isEmpty {
            return [providerDefaultModel.trimmingCharacters(in: .whitespacesAndNewlines)].filter { !$0.isEmpty }
        }
        return models
    }

    @MainActor
    private func loadProvidersIfNeeded() async {
        if providers.isEmpty || agentConfig == nil || mediaConfig.outputDir.isEmpty {
            await loadProviders()
        }
    }

    @MainActor
    private func loadAutomationData() async {
        automationLoadToken += 1
        let currentToken = automationLoadToken
        isLoadingAutomation = true
        automationError = nil

        do {
            let permissions = try await apiClient.fetchAutomationPermissions()
            let audit = try await apiClient.fetchAutomationAudit(limit: 20)
            guard currentToken == automationLoadToken else { return }
            automationPermissions = permissions
            automationAudit = audit
            automationError = nil
        } catch {
            guard currentToken == automationLoadToken else { return }
            automationError = error.localizedDescription
        }

        isLoadingAutomation = false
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

    @MainActor
    private func loadProviders() async {
        isLoadingProviders = true
        apiError = nil
        apiNotice = nil
        defer { isLoadingProviders = false }

        do {
            providerProtocols = try await apiClient.fetchProviderProtocols()
        } catch {
            providerProtocols = Self.defaultProtocols
        }

        do {
            providers = try await apiClient.fetchProviders()
            providerModels = Dictionary(uniqueKeysWithValues: providers.map { ($0.name, $0.models) })
            await loadAgentConfig(clearMessages: false)
            await loadMediaConfig(clearMessages: false)
            if isCreatingProvider {
                return
            }
            if let selectedProviderName, let provider = configuredProviders.first(where: { $0.name == selectedProviderName }) {
                selectProvider(provider)
            } else {
                selectedProviderName = nil
            }
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func loadAgentConfig(clearMessages: Bool = true) async {
        isLoadingAgentConfig = true
        if clearMessages {
            apiError = nil
            apiNotice = nil
        }
        defer { isLoadingAgentConfig = false }

        do {
            let config = try await apiClient.fetchAgentConfig()
            applyAgentConfig(config)
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func loadMediaConfig(clearMessages: Bool = true) async {
        isLoadingMediaConfig = true
        if clearMessages {
            apiError = nil
            apiNotice = nil
        }
        defer { isLoadingMediaConfig = false }

        do {
            let config = try await apiClient.fetchMediaConfig()
            applyMediaConfig(config)
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func loadModels(for provider: LLMProviderInfo) async {
        loadingModelProviders.insert(provider.name)
        apiError = nil
        apiNotice = nil
        defer { loadingModelProviders.remove(provider.name) }

        do {
            let models = try await apiClient.fetchModels(provider: provider.name)
            providerModels[provider.name] = models
            if selectedProviderName == provider.name {
                providerModelsText = models.joined(separator: "\n")
                showModelList = true
            }
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func probeModels() async {
        isProbingModels = true
        apiError = nil
        apiNotice = nil
        defer { isProbingModels = false }

        let payload = ProviderModelProbePayload(
            apiKey: providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines),
            baseURL: providerBaseURL.trimmingCharacters(in: .whitespacesAndNewlines),
            protocol: providerProtocol
        )

        do {
            let models = try await apiClient.probeModels(payload)
            providerModelsText = models.joined(separator: "\n")
            showModelList = true
            apiNotice = models.isEmpty ? "未探测到模型，请手动输入模型 ID。" : "已探测到 \(models.count) 个模型，请选择默认模型。"
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func saveProvider() async {
        isSavingProvider = true
        apiError = nil
        apiNotice = nil
        defer { isSavingProvider = false }

        let trimmedName = providerName.trimmingCharacters(in: .whitespacesAndNewlines)
        let key = providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines)
        let payload = ProviderConfigPayload(
            name: trimmedName,
            kind: providerKind,
            apiKey: key.isEmpty ? nil : key,
            clearAPIKey: clearProviderAPIKey,
            baseURL: providerBaseURL.trimmingCharacters(in: .whitespacesAndNewlines),
            defaultModel: providerDefaultModel.trimmingCharacters(in: .whitespacesAndNewlines),
            protocol: providerProtocol,
            models: modelsFromText()
        )

        do {
            let saved = isCreatingProvider
                ? try await apiClient.createProvider(payload)
                : try await apiClient.updateProvider(payload)
            apiNotice = "已保存 \(saved.name)"
            isCreatingProvider = false
            selectedProviderName = nil
            await loadProviders()
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func saveAgentConfig() async {
        guard canSaveAgentConfig else { return }
        isSavingAgentConfig = true
        apiError = nil
        apiNotice = nil
        defer { isSavingAgentConfig = false }

        let payload = AppAgentConfigPayload(
            provider: agentProviderName.trimmingCharacters(in: .whitespacesAndNewlines),
            model: agentModel.trimmingCharacters(in: .whitespacesAndNewlines)
        )

        do {
            let saved = try await apiClient.updateAgentConfig(payload)
            applyAgentConfig(saved)
            apiNotice = "已保存应用驱动 AI 配置"
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func clearAgentConfig() async {
        isSavingAgentConfig = true
        apiError = nil
        apiNotice = nil
        defer { isSavingAgentConfig = false }

        do {
            let saved = try await apiClient.updateAgentConfig(
                AppAgentConfigPayload(provider: "", model: "")
            )
            applyAgentConfig(saved)
            apiNotice = "已停用应用驱动 AI 专用模型"
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func saveMediaConfig() async {
        guard canSaveMediaConfig else { return }
        isSavingMediaConfig = true
        apiError = nil
        apiNotice = nil
        defer { isSavingMediaConfig = false }

        let imageConfig = hasCompleteImageMediaConfig ? selectedMediaImageProvider.map { provider in
            MediaModelConfig(
                provider: provider.name,
                model: mediaImageModel.trimmingCharacters(in: .whitespacesAndNewlines)
            )
        } : nil
        let videoConfig = hasCompleteVideoMediaConfig ? selectedMediaVideoProvider.map { provider in
            MediaModelConfig(
                provider: provider.name,
                model: mediaVideoModel.trimmingCharacters(in: .whitespacesAndNewlines)
            )
        } : nil
        let payload = MediaConfigPayload(
            outputDir: mediaConfig.outputDir,
            taskTTLHours: mediaConfig.taskTTLHours,
            image: imageConfig,
            video: videoConfig
        )

        do {
            let saved = try await apiClient.updateMediaConfig(payload)
            applyMediaConfig(saved)
            apiNotice = "已保存媒体生成配置"
        } catch {
            apiError = error.localizedDescription
        }
    }

    @MainActor
    private func deleteSelectedProvider() async {
        guard let name = selectedProviderName else { return }
        isDeletingProvider = true
        apiError = nil
        apiNotice = nil
        defer { isDeletingProvider = false }

        do {
            try await apiClient.deleteProvider(name: name)
            apiNotice = "已删除 \(name)"
            selectedProviderName = nil
            await loadProviders()
        } catch {
            apiError = error.localizedDescription
        }
    }

    private static let defaultProtocols: [ProviderProtocolInfo] = [
        ProviderProtocolInfo(
            id: "anthropic_messages",
            label: "Anthropic Messages (原生)",
            description: "Anthropic /messages 协议"
        ),
        ProviderProtocolInfo(
            id: "openai_chat_completions",
            label: "OpenAI Chat Completions (需开启路由)",
            description: "OpenAI 兼容 /chat/completions 协议"
        ),
        ProviderProtocolInfo(
            id: "openai_responses_api",
            label: "OpenAI Responses API (需开启路由)",
            description: "OpenAI /responses 协议"
        ),
        ProviderProtocolInfo(
            id: "gemini_generate_content",
            label: "Gemini Native generateContent (需开启路由)",
            description: "Google Gemini generateContent 协议"
        ),
    ]

}

private enum ProviderFormMode {
    case create
    case edit
}

private struct ProviderPresetChip: View {
    let preset: ProviderPreset
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if preset.id == "custom" {
                    Image(systemName: "slider.horizontal.3")
                        .font(.system(size: 11, weight: .semibold))
                }
                Text(preset.title)
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                Spacer(minLength: 0)
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 10)
            .frame(height: 30)
            .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.68))
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(preset.baseURL.isEmpty ? "手动填写配置" : preset.baseURL)
    }
}

private struct StyledTextInput: View {
    let title: String
    var help: String?
    let placeholder: String
    @Binding var text: String
    var isSecure = false
    var isDisabled = false
    var width: CGFloat = 360

    var body: some View {
        HStack(alignment: .center, spacing: 16) {
            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                if let help {
                    Text(help)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
            }
            Spacer(minLength: 16)
            Group {
                if isSecure {
                    SecureField(placeholder, text: $text)
                } else {
                    TextField(placeholder, text: $text)
                }
            }
            .textFieldStyle(.plain)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textPrimary)
            .padding(.horizontal, 12)
            .frame(width: width, height: 34)
            .background(isDisabled ? Theme.hoverBackground : Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
            .disabled(isDisabled)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct StyledTextArea: View {
    let placeholder: String
    @Binding var text: String

    var body: some View {
        ZStack(alignment: .topLeading) {
            if text.isEmpty {
                Text(placeholder)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.horizontal, 13)
                    .padding(.vertical, 11)
            }
            TextEditor(text: $text)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .scrollContentBackground(.hidden)
                .padding(8)
        }
        .frame(minHeight: 86)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct ResearchBudgetStepper: View {
    let title: String
    let detail: String
    @Binding var value: Int
    let range: ClosedRange<Int>
    var step = 1
    var suffix = ""

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text(detail)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(2)
                }
                Spacer(minLength: 8)
                Text("\(value)\(suffix)")
                    .font(.system(size: 12, weight: .semibold, design: .monospaced))
                    .foregroundStyle(Theme.primary)
                    .frame(minWidth: 58, alignment: .trailing)
            }

            Stepper("", value: $value, in: range, step: step)
                .labelsHidden()
                .controlSize(.small)
        }
        .padding(10)
        .frame(maxWidth: .infinity, minHeight: 84, alignment: .topLeading)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct LogLevelPicker: View {
    @Binding var selection: String
    private let levels = ["debug", "info", "warn", "error"]

    var body: some View {
        HStack(spacing: 0) {
            ForEach(levels, id: \.self) { level in
                let isSelected = selection == level
                let levelColor = logLevelColor(level)
                Button(action: { selection = level }) {
                    Text(level)
                        .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
                        .foregroundStyle(isSelected ? .white : levelColor)
                        .padding(.horizontal, 12)
                        .frame(height: 30)
                        .background(isSelected ? levelColor : Color.clear)
                }
                .buttonStyle(.plain)
                .clipShape(
                    UnevenRoundedRectangle(
                        topLeadingRadius: level == levels.first ? 8 : 0,
                        bottomLeadingRadius: level == levels.first ? 8 : 0,
                        bottomTrailingRadius: level == levels.last ? 8 : 0,
                        topTrailingRadius: level == levels.last ? 8 : 0,
                        style: .continuous
                    )
                )
                .animation(.easeInOut(duration: 0.15), value: isSelected)
            }
        }
        .background(Theme.hoverBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func logLevelColor(_ level: String) -> Color {
        switch level {
        case "debug": return Theme.textTertiary
        case "info": return Theme.primary
        case "warn": return Theme.warning
        case "error": return Theme.danger
        default: return Theme.textSecondary
        }
    }
}

private struct PillButton: View {
    enum Role {
        case normal
        case danger
    }

    let title: String
    let isSelected: Bool
    var role: Role = .normal
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: isSelected ? .semibold : .medium))
                .foregroundStyle(foreground)
                .padding(.horizontal, 12)
                .frame(height: 30)
                .background(background)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(border, lineWidth: isSelected ? 0 : Theme.hairline)
                }
        }
        .buttonStyle(.plain)
        .scaleEffect(isSelected ? 1.02 : 1.0)
        .animation(.easeInOut(duration: 0.15), value: isSelected)
    }

    private var foreground: Color {
        if role == .danger {
            return isSelected ? .white : Theme.danger
        }
        return isSelected ? .white : Theme.textSecondary
    }

    private var background: Color {
        if role == .danger {
            return isSelected ? Theme.danger : Theme.danger.opacity(0.08)
        }
        return isSelected ? Theme.primary : Theme.hoverBackground
    }

    private var border: Color {
        isSelected ? Color.clear : Theme.separator
    }
}

private struct ProtocolOptionButton: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack {
                Text(title)
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .minimumScaleFactor(0.82)
                Spacer()
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12))
                }
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 12)
            .frame(height: 36)
            .background(isSelected ? Theme.primarySoft : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct AgentProviderOptionButton: View {
    let title: String
    let subtitle: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                VStack(alignment: .leading, spacing: 3) {
                    Text(title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                    Text(subtitle.isEmpty ? "未设置默认模型" : subtitle)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                }
                Spacer(minLength: 0)
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.primary)
                }
            }
            .padding(.horizontal, 10)
            .frame(height: 44)
            .background(isSelected ? Theme.primarySoft : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct ModelChoiceButton: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                Text(title)
                    .font(.system(size: 11, weight: .medium))
                    .lineLimit(1)
                    .truncationMode(.middle)
                Spacer(minLength: 0)
                if isSelected {
                    Image(systemName: "checkmark.circle.fill")
                        .font(.system(size: 11, weight: .semibold))
                }
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 10)
            .frame(height: 30)
            .background(isSelected ? Theme.primarySoft : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(title)
    }
}

private struct PrimaryActionButton: View {
    let title: String
    var icon: String?
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if let icon {
                    Image(systemName: icon)
                        .font(.system(size: 11, weight: .semibold))
                }
                Text(title)
                    .font(.system(size: 12, weight: .semibold))
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 14)
            .frame(height: 32)
            .background(Theme.primary)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

private struct GhostButton: View {
    let title: String
    var icon: String?
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                if let icon {
                    Image(systemName: icon)
                        .font(.system(size: 11, weight: .medium))
                }
                Text(title)
                    .font(.system(size: 12, weight: .medium))
            }
            .foregroundStyle(Theme.textSecondary)
            .padding(.horizontal, 12)
            .frame(height: 32)
            .background(Theme.hoverBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct DangerButton: View {
    let title: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.danger)
                .padding(.horizontal, 14)
                .frame(height: 32)
                .background(Theme.danger.opacity(0.08))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

private struct AutomationCapability: Identifiable {
    let title: String
    let detail: String
    let isReady: Bool

    var id: String { title }
}

private struct IconActionButton: View {
    let icon: String
    let help: String
    var isLoading = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Group {
                if isLoading {
                    ProgressView()
                        .controlSize(.small)
                } else {
                    Image(systemName: icon)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textSecondary)
                }
            }
            .frame(width: 32, height: 32)
            .background(Theme.hoverBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
        .help(help)
    }
}
