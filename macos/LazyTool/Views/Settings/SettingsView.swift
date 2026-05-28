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
    @State private var isSavingProvider = false
    @State private var isDeletingProvider = false
    @State private var loadingModelProviders: Set<String> = []
    @State private var apiError: String?
    @State private var apiNotice: String?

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
        case .backend:
            backendSection
        case .notifications:
            notificationsSection
        case .about:
            aboutSection
        }
    }

    private var generalSection: some View {
        settingsPanel("应用") {
            settingsRow("开机自启动", detail: "launchd 登录项") {
                Toggle("", isOn: $launchAtLogin)
                    .labelsHidden()
                    .toggleStyle(.switch)
            }
        }
    }

    private var apiSection: some View {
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
                Text(isCreatingProvider ? "先选择预设，再填写名称、Key 和模型。" : "点击供应商可编辑，新增时可从预设快速开始。")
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
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text("预设供应商")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                Text("自定义配置需手动填写必要字段")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }

            LazyVGrid(
                columns: [GridItem(.adaptive(minimum: 136, maximum: 190), spacing: 12, alignment: .leading)],
                alignment: .leading,
                spacing: 12
            ) {
                ForEach(Self.providerPresets) { preset in
                    ProviderPresetChip(
                        preset: preset,
                        isSelected: selectedPresetID == preset.id
                    ) {
                        selectPreset(preset)
                    }
                }
            }
        }
        .padding(14)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private func editProviderForm(provider: LLMProviderInfo) -> some View {
        providerForm(mode: .edit, provider: provider)
    }

    private func providerForm(mode: ProviderFormMode, provider: LLMProviderInfo?) -> some View {
        let isCreate = mode == .create
        let isPreset = isCreate && selectedPresetID != "custom"

        return VStack(alignment: .leading, spacing: 12) {
            formHeader(mode: mode, provider: provider)

            if let selectedPreset, isPreset {
                presetSummary(selectedPreset)
            }

            StyledTextInput(
                title: "名称",
                help: "保存后作为 provider id",
                placeholder: "my-provider",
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
                help: "任务和讨论室默认使用的模型",
                placeholder: "model-id",
                text: $providerDefaultModel
            )

            if !isPreset {
                protocolSelector
                StyledTextInput(
                    title: "请求地址",
                    help: "Base URL，不要以 / 结尾",
                    placeholder: "https://api.example.com/v1",
                    text: $providerBaseURL
                )
            }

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
                Text(mode == .create ? "预设已填好协议和请求地址。" : "可更新 Key、模型、协议和请求地址。")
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
                    Text("可选。留空时自动使用默认模型。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                if mode == .edit, let provider {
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

    private var sortedProviders: [LLMProviderInfo] {
        providers.sorted { providerDisplayName($0.name) < providerDisplayName($1.name) }
    }

    private var selectedProvider: LLMProviderInfo? {
        guard let selectedProviderName else { return nil }
        return providers.first { $0.name == selectedProviderName }
    }

    private var selectedPreset: ProviderPreset? {
        Self.providerPresets.first { $0.id == selectedPresetID }
    }

    private var canSaveProvider: Bool {
        !providerName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerDefaultModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerProtocol.isEmpty
    }

    private var apiKeyHelpText: String {
        if isCreatingProvider {
            return selectedPresetID == "custom" ? "自定义配置可先留空" : "预设只需要填写 Key"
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

                IconActionButton(
                    icon: "arrow.clockwise",
                    help: "刷新模型",
                    isLoading: loadingModelProviders.contains(provider.name)
                ) {
                    Task { await loadModels(for: provider) }
                }
                .disabled(!provider.available || loadingModelProviders.contains(provider.name))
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
        .contentShape(Rectangle())
        .onTapGesture {
            selectProvider(provider)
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

    private func knownModels(for provider: LLMProviderInfo) -> [String] {
        providerModels[provider.name] ?? provider.models
    }

    private func providerDisplayName(_ name: String) -> String {
        Self.providerPresets.first { $0.name == name }?.title ?? name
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
        selectPreset(Self.providerPresets[0])
        providerAPIKey = ""
        apiError = nil
        apiNotice = nil
    }

    private func selectPreset(_ preset: ProviderPreset) {
        selectedPresetID = preset.id
        providerName = preset.name
        providerBaseURL = preset.baseURL
        providerDefaultModel = preset.defaultModel
        providerProtocol = preset.protocol
        providerModelsText = preset.models.joined(separator: "\n")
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

    private func cancelEditing() {
        isCreatingProvider = false
        if let selectedProvider {
            selectProvider(selectedProvider)
        } else if let first = sortedProviders.first {
            selectProvider(first)
        } else {
            selectedProviderName = nil
        }
    }

    private func modelsFromText() -> [String] {
        let models = providerModelsText
            .components(separatedBy: CharacterSet(charactersIn: ",\n"))
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
        if models.isEmpty {
            return [providerDefaultModel.trimmingCharacters(in: .whitespacesAndNewlines)].filter { !$0.isEmpty }
        }
        return models
    }

    @MainActor
    private func loadProvidersIfNeeded() async {
        if providers.isEmpty {
            await loadProviders()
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
            if isCreatingProvider {
                return
            }
            if let selectedProviderName, let provider = providers.first(where: { $0.name == selectedProviderName }) {
                selectProvider(provider)
            } else if let provider = sortedProviders.first {
                selectProvider(provider)
            }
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
            selectedProviderName = saved.name
            await loadProviders()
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

    private static let providerPresets: [ProviderPreset] = [
        ProviderPreset(id: "custom", name: "", title: "自定义配置", baseURL: "", protocol: "openai_chat_completions", defaultModel: "", models: [], badge: nil),
        ProviderPreset(id: "claude", name: "claude", title: "Claude Official", baseURL: "https://api.anthropic.com/v1", protocol: "anthropic_messages", defaultModel: "claude-sonnet-4-6", models: ["claude-opus-4-7", "claude-sonnet-4-6", "claude-haiku-4-5-20251001"], badge: "第三方", isFeatured: true),
        ProviderPreset(id: "siliconflow", name: "siliconflow", title: "SiliconFlow", baseURL: "https://api.siliconflow.cn/v1", protocol: "openai_chat_completions", defaultModel: "deepseek-ai/DeepSeek-V3", models: ["deepseek-ai/DeepSeek-V3", "Qwen/Qwen3-Coder-480B-A35B-Instruct"], badge: nil, isFeatured: true),
        ProviderPreset(id: "openrouter", name: "openrouter", title: "OpenRouter", baseURL: "https://openrouter.ai/api/v1", protocol: "openai_chat_completions", defaultModel: "anthropic/claude-sonnet-4.5", models: ["anthropic/claude-sonnet-4.5", "openai/gpt-4o"], badge: nil),
        ProviderPreset(id: "gemini", name: "gemini", title: "Gemini Native", baseURL: "https://generativelanguage.googleapis.com/v1beta", protocol: "gemini_generate_content", defaultModel: "gemini-2.5-pro", models: ["gemini-2.5-pro", "gemini-2.5-flash"], badge: nil),
        ProviderPreset(id: "deepseek", name: "deepseek", title: "DeepSeek", baseURL: "https://api.deepseek.com", protocol: "openai_chat_completions", defaultModel: "deepseek-chat", models: ["deepseek-chat", "deepseek-reasoner"], badge: nil),
        ProviderPreset(id: "glm", name: "glm", title: "Zhipu GLM", baseURL: "https://open.bigmodel.cn/api/paas/v4", protocol: "openai_chat_completions", defaultModel: "glm-4-plus", models: ["glm-4-plus", "glm-4-flash", "glm-4-long"], badge: nil),
        ProviderPreset(id: "kimi", name: "kimi", title: "Kimi", baseURL: "https://api.moonshot.cn/v1", protocol: "openai_chat_completions", defaultModel: "moonshot-v1-auto", models: ["moonshot-v1-auto", "moonshot-v1-32k", "moonshot-v1-128k"], badge: nil),
        ProviderPreset(id: "kimi-coding", name: "kimi-coding", title: "Kimi For Coding", baseURL: "https://api.kimi.com/coding", protocol: "openai_chat_completions", defaultModel: "kimi-coding", models: ["kimi-coding"], badge: nil),
        ProviderPreset(id: "mimo", name: "mimo", title: "Xiaomi MiMo", baseURL: "https://api.xiaomimimo.com/anthropic", protocol: "anthropic_messages", defaultModel: "MiMo-Coding", models: ["MiMo-Coding"], badge: nil),
        ProviderPreset(id: "modelscope", name: "modelscope", title: "ModelScope", baseURL: "https://api-inference.modelscope.cn/v1", protocol: "openai_chat_completions", defaultModel: "Qwen/Qwen3-Coder-480B-A35B-Instruct", models: ["Qwen/Qwen3-Coder-480B-A35B-Instruct"], badge: nil, isFeatured: true),
        ProviderPreset(id: "aihubmix", name: "aihubmix", title: "AiHubMix", baseURL: "https://aihubmix.com/v1", protocol: "openai_chat_completions", defaultModel: "gpt-4o", models: ["gpt-4o", "claude-3-5-sonnet"], badge: nil),
        ProviderPreset(id: "dmxapi", name: "dmxapi", title: "DMXAPI", baseURL: "https://www.dmxapi.com/v1", protocol: "openai_chat_completions", defaultModel: "gpt-4o", models: ["gpt-4o", "claude-3-5-sonnet"], badge: nil, isFeatured: true),
        ProviderPreset(id: "therouter", name: "therouter", title: "TheRouter", baseURL: "https://api.therouter.ai/v1", protocol: "openai_chat_completions", defaultModel: "anthropic/claude-sonnet-4.5", models: ["anthropic/claude-sonnet-4.5"], badge: nil),
        ProviderPreset(id: "novita", name: "novita", title: "Novita AI", baseURL: "https://api.novita.ai/v3/openai", protocol: "openai_chat_completions", defaultModel: "meta-llama/llama-3.1-8b-instruct", models: ["meta-llama/llama-3.1-8b-instruct"], badge: nil),
        ProviderPreset(id: "nvidia", name: "nvidia", title: "Nvidia", baseURL: "https://integrate.api.nvidia.com/v1", protocol: "openai_chat_completions", defaultModel: "nvidia/llama-3.1-nemotron-70b-instruct", models: ["nvidia/llama-3.1-nemotron-70b-instruct"], badge: nil),
        ProviderPreset(id: "minimax", name: "minimax", title: "MiniMax", baseURL: "https://api.minimax.chat/v1", protocol: "openai_chat_completions", defaultModel: "MiniMax-Text-01", models: ["MiniMax-Text-01"], badge: nil, isFeatured: true),
        ProviderPreset(id: "aws-bedrock-key", name: "aws-bedrock", title: "AWS Bedrock (API Key)", baseURL: "https://bedrock-runtime.us-east-1.amazonaws.com", protocol: "openai_chat_completions", defaultModel: "anthropic.claude-3-5-sonnet-20241022-v2:0", models: ["anthropic.claude-3-5-sonnet-20241022-v2:0"], badge: nil),
    ]
}

private enum ProviderFormMode {
    case create
    case edit
}

private struct ProviderPreset: Identifiable {
    let id: String
    let name: String
    let title: String
    let baseURL: String
    let `protocol`: String
    let defaultModel: String
    let models: [String]
    let badge: String?
    var isFeatured = false
}

private struct ProviderPresetChip: View {
    let preset: ProviderPreset
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                if preset.id == "custom" {
                    Image(systemName: "slider.horizontal.3")
                        .font(.system(size: 13, weight: .semibold))
                }
                Text(preset.title)
                    .font(.system(size: 13, weight: .semibold))
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                Spacer(minLength: 0)
            }
            .foregroundStyle(isSelected ? .white : Theme.textSecondary)
            .padding(.horizontal, 14)
            .frame(height: 48)
            .background(isSelected ? Theme.primary : Theme.hoverBackground.opacity(0.72))
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(alignment: .topTrailing) {
                if preset.isFeatured {
                    Image(systemName: "star.fill")
                        .font(.system(size: 10, weight: .bold))
                        .foregroundStyle(.white)
                        .frame(width: 28, height: 20)
                        .background(Theme.warning)
                        .clipShape(Capsule())
                        .offset(x: 8, y: -8)
                }
            }
            .overlay(alignment: .bottomLeading) {
                if let badge = preset.badge {
                    Text(badge)
                        .font(.system(size: 9, weight: .medium))
                        .foregroundStyle(.white)
                        .padding(.horizontal, 6)
                        .padding(.vertical, 2)
                        .background(Color.black.opacity(0.7))
                        .clipShape(RoundedRectangle(cornerRadius: 4, style: .continuous))
                        .offset(x: 10, y: 10)
                }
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
