import SwiftUI

public struct SettingsView: View {
    public let section: SettingsCategory
    public let apiClient: APIClient

    @AppStorage("launchAtLogin") private var launchAtLogin = false
    @AppStorage("goServerPort") private var goServerPort = "8080"
    @AppStorage("logLevel") private var logLevel = "info"
    @AppStorage("systemNotifications") private var systemNotifications = true
    @AppStorage("telegramBotToken") private var telegramBotToken = ""
    @AppStorage("telegramChatID") private var telegramChatID = ""
    @AppStorage("webhookURL") private var webhookURL = ""

    @State private var providers: [LLMProviderInfo] = []
    @State private var providerProtocols: [ProviderProtocolInfo] = Self.defaultProtocols
    @State private var providerModels: [String: [String]] = [:]
    @State private var selectedProviderName: String?
    @State private var agentConfig: AppAgentConfig?
    @State private var agentProviderName = ""
    @State private var agentModel = ""
    @State private var isCreatingProvider = false
    @State private var selectedPresetID = "custom"
    @State private var providerName = ""
    @State private var providerAPIKey = ""
    @State private var clearProviderAPIKey = false
    @State private var providerBaseURL = ""
    @State private var providerDefaultModel = ""
    @State private var providerProtocol = "openai_chat_completions"
    @State private var providerModelsText = ""
    @State private var showModelList = false
    @State private var isLoadingProviders = false
    @State private var isLoadingAgentConfig = false
    @State private var isSavingProvider = false
    @State private var isSavingAgentConfig = false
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
    @State private var searchConfig = SearchConfig(deepSearchEnabled: false)
    @State private var searchSources: [SearchSource] = []
    @State private var searchSourceTitle = ""
    @State private var searchSourcePath = ""
    @State private var searchNotice: String?
    @State private var searchError: String?
    @State private var isLoadingSearchConfig = false
    @State private var isSavingSearchConfig = false
    @State private var isLoadingSearchSources = false
    @State private var isSavingSearchSource = false
    @State private var indexingSourceIDs: Set<String> = []

    public init(section: SettingsCategory, apiClient: APIClient) {
        self.section = section
        self.apiClient = apiClient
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
            if section == .knowledge {
                await loadSearchSettings()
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
        case .knowledge:
            knowledgeSection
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

            settingsPanel("模型提供商") {
                apiToolbar

                if let apiError {
                    statusMessage(apiError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
                }

                if let apiNotice {
                    statusMessage(apiNotice, color: Theme.success, icon: "checkmark.circle.fill")
                }

                if isCreatingProvider {
                    createProviderWizard
                } else {
                    providerDashboard
                }
            }
        }
    }

    private var knowledgeSection: some View {
        VStack(alignment: .leading, spacing: 18) {
            settingsPanel("检索模式") {
                settingsRow(
                    "深度检索",
                    detail: searchConfig.deepSearchEnabled
                        ? "允许后续使用 embedding、AI 重排和查询扩展，会消耗模型 token。"
                        : "当前只使用本地路径/文件名和 FTS，不会调用 embedding 或 AI 重排。"
                ) {
                    HStack(spacing: 10) {
                        StatusPill(
                            searchConfig.deepSearchEnabled ? "深度" : "标准",
                            color: searchConfig.deepSearchEnabled ? Theme.warning : Theme.textTertiary,
                            icon: searchConfig.deepSearchEnabled ? "bolt.fill" : "magnifyingglass"
                        )
                        Toggle("", isOn: Binding(
                            get: { searchConfig.deepSearchEnabled },
                            set: { value in
                                Task { await updateDeepSearchEnabled(value) }
                            }
                        ))
                        .labelsHidden()
                        .toggleStyle(.switch)
                        .disabled(isLoadingSearchConfig || isSavingSearchConfig)
                    }
                }

                if searchConfig.deepSearchEnabled {
                    settingsRow("Embedding 模型", detail: "后续向量检索使用；留空则只开启 AI 高成本能力边界，不实际调用 embedding。") {
                        Text(embeddingConfigSummary)
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(Theme.textSecondary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                            .frame(width: 260, alignment: .trailing)
                    }

                    settingsRow("AI 重排", detail: "只在深度检索开启时允许使用。") {
                        Toggle("", isOn: Binding(
                            get: { searchConfig.rerankEnabled },
                            set: { value in
                                Task { await updateSearchConfig(rerankEnabled: value) }
                            }
                        ))
                        .labelsHidden()
                        .toggleStyle(.switch)
                        .disabled(isSavingSearchConfig)
                    }
                }

                if isLoadingSearchConfig {
                    compactLoadingState("正在加载检索配置")
                }
            }

            settingsPanel("搜索源") {
                HStack(spacing: 8) {
                    Spacer()
                    IconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoadingSearchSources) {
                        Task { await loadSearchSettings() }
                    }
                }

                if let searchError {
                    statusMessage(searchError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
                }
                if let searchNotice {
                    statusMessage(searchNotice, color: Theme.success, icon: "checkmark.circle.fill")
                }

                if isLoadingSearchSources && searchSources.isEmpty {
                    compactLoadingState("正在加载搜索源")
                } else if searchSources.isEmpty {
                    statusMessage("暂无搜索源。LazyTool 内部数据会在后端可用时自动创建。", color: Theme.textTertiary, icon: "doc.text.magnifyingglass")
                } else {
                    VStack(spacing: 10) {
                        ForEach(searchSources) { source in
                            SearchSourceRow(
                                source: source,
                                isIndexing: indexingSourceIDs.contains(source.id),
                                onToggle: {
                                    Task { await updateSearchSource(source, enabled: !source.enabled) }
                                },
                                onIndex: {
                                    Task { await indexSearchSource(source) }
                                },
                                onDelete: source.type == .folder ? {
                                    Task { await deleteSearchSource(source) }
                                } : nil
                            )
                        }
                    }
                }
            }

            settingsPanel("添加本机目录") {
                StyledTextInput(
                    title: "名称",
                    placeholder: "项目文档",
                    text: $searchSourceTitle,
                    width: 420
                )
                VStack(alignment: .leading, spacing: 6) {
                    Text("目录")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textSecondary)
                    DirectoryPickerField("选择要索引的目录", path: $searchSourcePath)
                }
                HStack {
                    Spacer()
                    PrimaryActionButton(title: isSavingSearchSource ? "添加中" : "添加目录", icon: "folder.badge.plus") {
                        Task { await createFolderSearchSource() }
                    }
                    .disabled(isSavingSearchSource || searchSourcePath.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
                }
            }
        }
    }

    private var backendSection: some View {
        settingsPanel("服务") {
            settingsRow("HTTP API", detail: "客户端连接地址") {
                Text(apiClient.baseURL)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .frame(width: 240, alignment: .trailing)
            }

            StyledTextInput(
                title: "服务端口",
                help: "Go 后端监听端口",
                placeholder: "8080",
                text: $goServerPort,
                width: 160
            )

            settingsRow("日志级别", detail: "运行日志输出") {
                HStack(spacing: 8) {
                    ForEach(["debug", "info", "warn", "error"], id: \.self) { level in
                        PillButton(title: level, isSelected: logLevel == level) {
                            logLevel = level
                        }
                    }
                }
            }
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
        VStack(spacing: 10) {
            ForEach(sortedProviders) { provider in
                providerRow(provider)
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
            providerMetric("协议", value: protocolLabel(preset.protocol))
            providerMetric("请求地址", value: preset.baseURL)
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
                ForEach(providerProtocols) { item in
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
                    .disabled(!canProbeModels || isProbingModels)
                } else if let provider {
                    IconActionButton(
                        icon: "arrow.clockwise",
                        help: "从 provider 拉取模型",
                        isLoading: loadingModelProviders.contains(provider.name)
                    ) {
                        Task { await loadModels(for: provider) }
                    }
                    .disabled(!provider.available || loadingModelProviders.contains(provider.name))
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

    private var configuredProviders: [LLMProviderInfo] {
        providers.filter(\.apiKeyConfigured)
    }

    private var selectedProvider: LLMProviderInfo? {
        guard let selectedProviderName else { return nil }
        return configuredProviders.first { $0.name == selectedProviderName }
    }

    private var selectedAgentProvider: LLMProviderInfo? {
        configuredProviders.first { $0.name == agentProviderName }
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

    private var embeddingConfigSummary: String {
        let provider = searchConfig.embeddingProvider.trimmingCharacters(in: .whitespacesAndNewlines)
        let model = searchConfig.embeddingModel.trimmingCharacters(in: .whitespacesAndNewlines)
        if provider.isEmpty || model.isEmpty {
            return "未配置"
        }
        return "\(provider) / \(model)"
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
                    .disabled(!provider.available || loadingModelProviders.contains(provider.name))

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
        providerProtocol = preset.protocol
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
        providerProtocol = provider.protocol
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

    private func applyAgentConfig(_ config: AppAgentConfig) {
        agentConfig = config
        agentProviderName = config.provider
        agentModel = config.model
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
        if providers.isEmpty || agentConfig == nil {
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

    @MainActor
    private func loadSearchSettings() async {
        await loadSearchConfig()
        await loadSearchSources()
    }

    @MainActor
    private func loadSearchConfig() async {
        guard !isLoadingSearchConfig else { return }
        isLoadingSearchConfig = true
        searchError = nil
        defer { isLoadingSearchConfig = false }
        do {
            searchConfig = try await apiClient.fetchSearchConfig()
        } catch {
            searchError = error.localizedDescription
        }
    }

    @MainActor
    private func updateDeepSearchEnabled(_ enabled: Bool) async {
        await updateSearchConfig(
            deepSearchEnabled: enabled,
            rerankEnabled: enabled ? searchConfig.rerankEnabled : false,
            queryExpansionEnabled: enabled ? searchConfig.queryExpansionEnabled : false
        )
    }

    @MainActor
    private func updateSearchConfig(
        deepSearchEnabled: Bool? = nil,
        rerankEnabled: Bool? = nil,
        queryExpansionEnabled: Bool? = nil
    ) async {
        guard !isSavingSearchConfig else { return }
        let next = SearchConfig(
            deepSearchEnabled: deepSearchEnabled ?? searchConfig.deepSearchEnabled,
            embeddingProvider: searchConfig.embeddingProvider,
            embeddingModel: searchConfig.embeddingModel,
            rerankEnabled: rerankEnabled ?? searchConfig.rerankEnabled,
            queryExpansionEnabled: queryExpansionEnabled ?? searchConfig.queryExpansionEnabled
        )
        isSavingSearchConfig = true
        searchError = nil
        searchNotice = nil
        defer { isSavingSearchConfig = false }
        do {
            searchConfig = try await apiClient.updateSearchConfig(next)
            searchNotice = searchConfig.deepSearchEnabled ? "已开启深度检索" : "已关闭深度检索"
        } catch {
            searchError = error.localizedDescription
        }
    }

    @MainActor
    private func loadSearchSources() async {
        guard !isLoadingSearchSources else { return }
        isLoadingSearchSources = true
        searchError = nil
        defer { isLoadingSearchSources = false }
        do {
            searchSources = try await apiClient.fetchSearchSources()
        } catch {
            searchError = error.localizedDescription
        }
    }

    @MainActor
    private func createFolderSearchSource() async {
        guard !isSavingSearchSource else { return }
        let path = searchSourcePath.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !path.isEmpty else { return }
        let title = searchSourceTitle.trimmingCharacters(in: .whitespacesAndNewlines)
        isSavingSearchSource = true
        searchError = nil
        searchNotice = nil
        defer { isSavingSearchSource = false }
        do {
            _ = try await apiClient.createSearchSource(
                type: .folder,
                title: title.isEmpty ? URL(fileURLWithPath: path).lastPathComponent : title,
                path: path
            )
            searchSourceTitle = ""
            searchSourcePath = ""
            searchNotice = "已添加搜索目录"
            await loadSearchSources()
        } catch {
            searchError = error.localizedDescription
        }
    }

    @MainActor
    private func updateSearchSource(_ source: SearchSource, enabled: Bool) async {
        searchError = nil
        searchNotice = nil
        do {
            _ = try await apiClient.updateSearchSource(source, enabled: enabled)
            searchNotice = enabled ? "已启用 \(source.title)" : "已停用 \(source.title)"
            await loadSearchSources()
        } catch {
            searchError = error.localizedDescription
        }
    }

    @MainActor
    private func deleteSearchSource(_ source: SearchSource) async {
        searchError = nil
        searchNotice = nil
        do {
            try await apiClient.deleteSearchSource(id: source.id)
            searchNotice = "已删除 \(source.title)"
            await loadSearchSources()
        } catch {
            searchError = error.localizedDescription
        }
    }

    @MainActor
    private func indexSearchSource(_ source: SearchSource) async {
        guard !indexingSourceIDs.contains(source.id) else { return }
        indexingSourceIDs.insert(source.id)
        searchError = nil
        searchNotice = nil
        defer { indexingSourceIDs.remove(source.id) }
        do {
            let result = try await apiClient.indexSearchSource(id: source.id)
            searchNotice = "已索引 \(result.indexedDocuments) 个文档，\(result.indexedChunks) 个片段"
            await loadSearchSources()
        } catch {
            searchError = error.localizedDescription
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
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(foreground)
                .padding(.horizontal, 12)
                .frame(height: 30)
                .background(background)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(border, lineWidth: Theme.hairline)
                }
        }
        .buttonStyle(.plain)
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

private struct SearchSourceRow: View {
    let source: SearchSource
    let isIndexing: Bool
    let onToggle: () -> Void
    let onIndex: () -> Void
    let onDelete: (() -> Void)?

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(source.enabled ? Theme.primary : Theme.textTertiary)
                .frame(width: 30, height: 30)
                .background(source.enabled ? Theme.primarySoft : Theme.hoverBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            VStack(alignment: .leading, spacing: 3) {
                HStack(spacing: 8) {
                    Text(source.title)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    StatusPill(source.enabled ? "启用" : "停用", color: source.enabled ? Theme.success : Theme.textTertiary)
                }
                Text(detail)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
                    .truncationMode(.middle)
            }

            Spacer(minLength: 12)

            Toggle("", isOn: Binding(
                get: { source.enabled },
                set: { _ in onToggle() }
            ))
            .labelsHidden()
            .toggleStyle(.switch)

            IconActionButton(icon: "arrow.triangle.2.circlepath", help: "重建索引", isLoading: isIndexing, action: onIndex)

            if let onDelete {
                IconActionButton(icon: "trash", help: "删除", action: onDelete)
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

    private var icon: String {
        switch source.type {
        case .app: return "sparkles"
        case .folder: return "folder"
        case .network: return "globe"
        }
    }

    private var detail: String {
        if source.type == .folder, let path = source.path, !path.isEmpty {
            return path
        }
        if let lastIndexedAt = source.lastIndexedAt {
            return "上次索引 \(lastIndexedAt.formatted(date: .abbreviated, time: .shortened))"
        }
        return source.type == .app ? "任务、讨论、Agent 会话和应用状态" : source.status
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
