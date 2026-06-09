import SwiftUI

private struct DefaultModelSummaryRow: Identifiable {
    let title: String
    let provider: String
    let model: String
    let icon: String

    var id: String {
        "\(title)-\(provider)-\(model)"
    }
}

struct APISettingsView: View {
    let apiClient: APIClient
    private let showToast: (String, AppNotificationLevel) -> Void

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
    @State private var providerFilter: SettingsProviderFilter = .all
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
    @State private var isEditingAgentDefault = false
    @State private var isEditingMediaDefault = false
    @State private var loadingModelProviders: Set<String> = []
    @State private var apiError: String?
    @State private var apiNotice: String?

    init(
        apiClient: APIClient,
        showToast: @escaping (String, AppNotificationLevel) -> Void = { _, _ in }
    ) {
        self.apiClient = apiClient
        self.showToast = showToast
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 20) {
            settingsPanel("配置概览") {
                apiOverviewBlock
            }

            settingsPanel("默认模型") {
                defaultModelDashboard
            }

            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .center, spacing: 10) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("模型提供商")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textTertiary)
                        Text(providerManagerSummary)
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.textTertiary)
                            .lineLimit(2)
                    }
                    .padding(.leading, 4)
                    Spacer()
                    if isCreatingProvider {
                        GhostButton(title: "取消新增", icon: "xmark") {
                            cancelEditing()
                        }
                        .disabled(isSavingProvider)
                    } else {
                        GhostButton(title: "新增", icon: "plus") {
                            startCreatingProvider()
                        }
                        .disabled(isLoadingProviders)
                        SettingsIconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoadingProviders) {
                            Task { await loadProviders() }
                        }
                        .disabled(isLoadingProviders)
                    }
                }

                VStack(alignment: .leading, spacing: 0) {
                    if isCreatingProvider {
                        createProviderWizard
                    } else {
                        providerDashboard
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
            }
        }
        .task {
            await loadProvidersIfNeeded()
        }
    }

    private var defaultModelDashboard: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 320), spacing: 12)], alignment: .leading, spacing: 12) {
            agentDefaultCard
            mediaDefaultCard
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var apiOverviewBlock: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 180), spacing: 10)], alignment: .leading, spacing: 10) {
            SettingsMetricTile(
                title: "应用驱动 AI",
                value: agentConfig?.ready == true ? "已启用" : "未启用",
                detail: agentOverviewDetail,
                icon: "sparkles",
                color: agentConfig?.ready == true ? Theme.success : Theme.textTertiary
            )
            SettingsMetricTile(
                title: "媒体生成",
                value: hasMediaConfig ? "已配置" : "未配置",
                detail: mediaOverviewDetail,
                icon: "photo.on.rectangle.angled",
                color: hasMediaConfig ? Theme.success : Theme.textTertiary
            )
            SettingsMetricTile(
                title: "Provider",
                value: "\(providerOverview.availableConfigured)/\(providerOverview.totalConfigured) 可用",
                detail: providerOverviewDetail,
                icon: "network",
                color: providerOverview.availableConfigured > 0 ? Theme.primary : Theme.textTertiary
            )
        }
        .padding(14)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private var agentDefaultCard: some View {
        VStack(alignment: .leading, spacing: 12) {
            compactCardHeader(
                title: "应用驱动 AI",
                detail: "首页应用驱动 AI 的默认模型",
                statusTitle: agentConfig?.ready == true ? "已启用" : "未启用",
                statusColor: agentConfig?.ready == true ? Theme.success : Theme.textTertiary,
                statusIcon: agentConfig?.ready == true ? "checkmark.circle.fill" : "minus.circle",
                refreshLoading: isLoadingAgentConfig
            ) {
                Task { await loadAgentConfig() }
            }

            if isLoadingAgentConfig && agentConfig == nil {
                settingsCompactLoadingState("加载应用驱动 AI 配置")
            } else if textProviders.isEmpty {
                compactEmptyState("暂无可用文本 Provider", icon: "network.slash")
            } else if shouldShowAgentDefaultEditor {
                agentDefaultEditor
            } else {
                configuredDefaultSummary(
                    rows: [
                        DefaultModelSummaryRow(
                            title: "当前模型",
                            provider: providerDisplayName(agentProviderName),
                            model: agentModel,
                            icon: "sparkles"
                        )
                    ],
                    editTitle: "更改"
                ) {
                    isEditingAgentDefault = true
                }
            }
        }
        .compactSettingsCard()
    }

    private var agentDefaultEditor: some View {
        VStack(alignment: .leading, spacing: 12) {
            compactProviderChooser(
                title: "Provider",
                providers: textProviders,
                selectedName: agentProviderName
            ) { provider in
                selectAgentProvider(provider)
            }

            compactModelInput(
                title: "模型",
                placeholder: "model-id",
                text: $agentModel
            )

            if !agentModelChoices.isEmpty {
                compactModelChoices(agentModelChoices, selected: agentModel) { model in
                    agentModel = model
                }
            }

            agentConfigActions
        }
    }

    private var mediaDefaultCard: some View {
        VStack(alignment: .leading, spacing: 12) {
            compactCardHeader(
                title: "媒体生成",
                detail: "图片与视频生成的默认模型",
                statusTitle: hasMediaConfig ? "已配置" : "未配置",
                statusColor: hasMediaConfig ? Theme.success : Theme.textTertiary,
                statusIcon: hasMediaConfig ? "checkmark.circle.fill" : "minus.circle",
                refreshLoading: isLoadingMediaConfig
            ) {
                Task { await loadMediaConfig() }
            }

            if isLoadingMediaConfig {
                settingsCompactLoadingState("加载媒体生成配置")
            } else if shouldShowMediaDefaultEditor {
                mediaDefaultEditor
            } else {
                configuredDefaultSummary(
                    rows: mediaDefaultSummaryRows,
                    editTitle: "更改"
                ) {
                    isEditingMediaDefault = true
                }
            }
        }
        .compactSettingsCard()
    }

    private var mediaDefaultEditor: some View {
        VStack(alignment: .leading, spacing: 12) {
            compactMediaLane(
                title: "图片",
                providers: imageProviders,
                selectedProviderName: $mediaImageProviderName,
                selectedModel: $mediaImageModel,
                modelChoices: mediaImageModelChoices
            )
            Divider().background(Theme.separator)
            compactMediaLane(
                title: "视频",
                providers: videoProviders,
                selectedProviderName: $mediaVideoProviderName,
                selectedModel: $mediaVideoModel,
                modelChoices: mediaVideoModelChoices
            )
            mediaConfigActions
        }
    }

    private func configuredDefaultSummary(
        rows: [DefaultModelSummaryRow],
        editTitle: String,
        edit: @escaping () -> Void
    ) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            ForEach(rows) { row in
                HStack(spacing: 10) {
                    Image(systemName: row.icon)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.primary)
                        .frame(width: 22, height: 22)
                        .background(Theme.primarySoft)
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))

                    VStack(alignment: .leading, spacing: 2) {
                        Text(row.title)
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.textTertiary)
                        Text(row.model)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                            .lineLimit(1)
                            .truncationMode(.middle)
                        Text(row.provider)
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.textTertiary)
                            .lineLimit(1)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 9)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.hoverBackground.opacity(0.5))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            }

            HStack {
                Spacer()
                GhostButton(title: editTitle, icon: "pencil") {
                    edit()
                }
            }
        }
    }

    private func compactCardHeader(
        title: String,
        detail: String,
        statusTitle: String,
        statusColor: Color,
        statusIcon: String,
        refreshLoading: Bool,
        refresh: @escaping () -> Void
    ) -> some View {
        HStack(alignment: .top, spacing: 10) {
            VStack(alignment: .leading, spacing: 3) {
                Text(title)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(detail)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            StatusPill(statusTitle, color: statusColor, icon: statusIcon)
            SettingsIconActionButton(icon: "arrow.clockwise", help: "刷新", isLoading: refreshLoading, action: refresh)
                .disabled(refreshLoading)
        }
    }

    private func compactProviderChooser(
        title: String,
        providers: [LLMProviderInfo],
        selectedName: String,
        select: @escaping (LLMProviderInfo) -> Void
    ) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(title)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 150), spacing: 8)], alignment: .leading, spacing: 8) {
                ForEach(providers) { provider in
                    AgentProviderOptionButton(
                        title: providerDisplayName(provider.name),
                        subtitle: providerChooserSubtitle(provider),
                        isSelected: selectedName == provider.name
                    ) {
                        select(provider)
                    }
                }
            }
        }
    }

    private func compactModelInput(title: String, placeholder: String, text: Binding<String>) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
            TextField(placeholder, text: text)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .padding(.horizontal, 11)
                .frame(height: 32)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
        }
    }

    private func compactModelChoices(_ models: [String], selected: String, select: @escaping (String) -> Void) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 132), spacing: 8)], alignment: .leading, spacing: 8) {
                ForEach(models.prefix(8), id: \.self) { model in
                    ModelChoiceButton(title: model, isSelected: selected == model) {
                        select(model)
                    }
                }
            }
            if models.count > 8 {
                Text("已显示前 8 个模型，可继续手动输入完整模型 ID。")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
            }
        }
    }

    private func compactMediaLane(
        title: String,
        providers: [LLMProviderInfo],
        selectedProviderName: Binding<String>,
        selectedModel: Binding<String>,
        modelChoices: [String]
    ) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 8) {
                Text(title)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                if let provider = providers.first(where: { $0.name == selectedProviderName.wrappedValue }) {
                    SettingsIconActionButton(
                        icon: "arrow.clockwise",
                        help: "拉取模型",
                        isLoading: loadingModelProviders.contains(provider.name)
                    ) {
                        Task { await loadModels(for: provider) }
                    }
                    .disabled(!provider.available || loadingModelProviders.contains(provider.name))
                }
            }

            if providers.isEmpty {
                compactEmptyState("暂无可用\(title) Provider", icon: "network.slash")
            } else {
                compactProviderChooser(
                    title: "Provider",
                    providers: providers,
                    selectedName: selectedProviderName.wrappedValue
                ) { provider in
                    if selectedProviderName.wrappedValue != provider.name {
                        selectedModel.wrappedValue = provider.defaultModel
                    }
                    selectedProviderName.wrappedValue = provider.name
                    apiError = nil
                    apiNotice = nil
                }

                compactModelInput(title: "模型", placeholder: "model-id", text: selectedModel)

                if !modelChoices.isEmpty {
                    compactModelChoices(modelChoices, selected: selectedModel.wrappedValue) { model in
                        selectedModel.wrappedValue = model
                    }
                }
            }
        }
    }

    private func compactEmptyState(_ message: String, icon: String) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
            Text(message)
                .font(.system(size: 12))
            Spacer()
        }
        .foregroundStyle(Theme.textTertiary)
        .padding(10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.hoverBackground.opacity(0.7))
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    // MARK: - Agent Config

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

    // MARK: - Media Config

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

            PrimaryActionButton(title: isSavingMediaConfig ? "保存中" : "保存", icon: "checkmark") {
                Task { await saveMediaConfig() }
            }
            .disabled(!canSaveMediaConfig || isSavingMediaConfig || isLoadingMediaConfig)
        }
    }

    // MARK: - Provider Dashboard

    private var providerDashboard: some View {
        VStack(alignment: .leading, spacing: 0) {
            providerFilterBar
                .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

            if isLoadingProviders && providers.isEmpty {
                loadingState
            } else if providers.isEmpty {
                settingsStatusMessage("暂无供应商，点击新增开始配置。", color: Theme.textTertiary, icon: "network.slash")
            } else if providersForSelectedFilter.isEmpty {
                settingsStatusMessage("当前分类暂无已配置 Provider。", color: Theme.textTertiary, icon: "network.slash")
            } else {
                providerFilteredList
            }

            if let selectedProvider {
                editProviderForm(provider: selectedProvider)
                    .overlay(alignment: .top) { Divider().padding(.leading, 14) }
            }
        }
    }

    private var providerFilterBar: some View {
        VStack(alignment: .leading, spacing: 10) {
            VStack(alignment: .leading, spacing: 2) {
                Text("Provider 管理")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(selectedProviderFilterSummary)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)

            LazyVGrid(columns: [GridItem(.adaptive(minimum: 72, maximum: 110), spacing: 6)], alignment: .leading, spacing: 6) {
                ForEach(SettingsProviderFilter.allCases) { filter in
                    PillButton(
                        title: "\(filter.title) \(providerCount(for: filter))",
                        isSelected: providerFilter == filter
                    ) {
                        providerFilter = filter
                        clearSelectionIfNeeded(for: filter)
                    }
                }
            }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
    }

    private var providerFilteredList: some View {
        VStack(spacing: 0) {
            ForEach(Array(providersForSelectedFilter.enumerated()), id: \.element.id) { index, provider in
                providerRow(provider)
                    .overlay(alignment: .bottom) {
                        if index < providersForSelectedFilter.count - 1 {
                            Divider().padding(.leading, 14)
                        }
                    }
            }
        }
    }

    private func providerCount(for filter: SettingsProviderFilter) -> Int {
        SettingsPresentation.filteredProviders(providers, filter: filter).count
    }

    private func clearSelectionIfNeeded(for filter: SettingsProviderFilter) {
        guard let selectedProviderName,
              let selected = configuredProviders.first(where: { $0.name == selectedProviderName }),
              let kind = filter.kind,
              selected.kind != kind
        else {
            return
        }
        self.selectedProviderName = nil
    }

    private var selectedProviderFilterSummary: String {
        if providerFilter == .all {
            return "显示所有已配置 provider，可刷新模型或进入编辑。"
        }
        return "当前只显示\(providerFilter.title) provider。"
    }

    private var providersForSelectedFilter: [LLMProviderInfo] {
        SettingsPresentation
            .filteredProviders(providers, filter: providerFilter)
            .sorted { providerDisplayName($0.name) < providerDisplayName($1.name) }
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
                    .font(.system(size: 13, weight: .medium))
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
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func editProviderForm(provider: LLMProviderInfo) -> some View {
        providerForm(mode: .edit, provider: provider)
    }

    private func providerForm(mode: ProviderFormMode, provider: LLMProviderInfo?) -> some View {
        let isCreate = mode == .create

        return VStack(alignment: .leading, spacing: 0) {
            formHeader(mode: mode, provider: provider)
                .padding(.horizontal, 14)
                .padding(.vertical, 10)
                .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

            VStack(alignment: .leading, spacing: 0) {
                formGroupLabel("身份信息", detail: isCreate ? "Provider 名称和用途类型" : "Provider 名称不可修改，类型保持现有值")
                StyledTextInput(
                    title: "名称",
                    help: "保存后作为 provider id",
                    placeholder: providerNamePlaceholder,
                    text: $providerName,
                    isDisabled: !isCreate
                )

                providerKindSelector(isCreate: isCreate)

                formGroupLabel("认证", detail: isCreate ? "保存前需要填写 API Key" : "留空会保留当前 Key")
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

                formGroupLabel("模型与协议", detail: "选择协议，维护默认模型和可选模型列表")
                StyledTextInput(
                    title: "默认模型",
                    help: "手动输入，或用模型探针后从结果中选择",
                    placeholder: "model-id",
                    text: $providerDefaultModel
                )

                protocolSelector

                modelListBlock(mode: mode, provider: provider)

                formGroupLabel("请求地址", detail: "Base URL 不要以 / 结尾")

                StyledTextInput(
                    title: "请求地址",
                    help: "Base URL，不要以 / 结尾",
                    placeholder: "https://api.example.com/v1",
                    text: $providerBaseURL
                )

                formActions(mode: mode)
                    .padding(.horizontal, 14)
                    .padding(.vertical, 10)
            }
        }
    }

    private func formGroupLabel(_ title: String, detail: String) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(title)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
            Text(detail)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
                .lineLimit(1)
            Spacer()
        }
        .padding(.horizontal, 14)
        .padding(.top, 12)
        .padding(.bottom, 4)
        .overlay(alignment: .top) { Divider().padding(.leading, 14) }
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
        VStack(alignment: .leading, spacing: 6) {
            Text("协议")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
                .padding(.leading, 4)
            Text(protocolDescription(providerProtocol))
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
                .padding(.leading, 4)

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
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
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
                    SettingsIconActionButton(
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
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .overlay(alignment: .top) { Divider().padding(.leading, 14) }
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

    // MARK: - Shared Sub-Views

    private var loadingState: some View {
        HStack(spacing: 10) {
            ProgressView()
                .controlSize(.small)
            Text("加载中")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(maxWidth: .infinity, minHeight: 60)
        .padding(.horizontal, 14)
    }

    private func providerRow(_ provider: LLMProviderInfo) -> some View {
        let models = knownModels(for: provider)
        let isSelected = selectedProviderName == provider.name && !isCreatingProvider

        return HStack(spacing: 12) {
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
                HStack(spacing: 12) {
                    Text(provider.defaultModel)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                    Text(protocolLabel(provider.protocol))
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                    if !models.isEmpty {
                        Text("\(models.count) 模型")
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.textTertiary)
                    }
                }
            }

            Spacer()

            HStack(spacing: 8) {
                SettingsIconActionButton(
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
        .padding(.horizontal, 14)
        .padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }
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

    // MARK: - Computed Properties

    private var sortedProviders: [LLMProviderInfo] {
        configuredProviders.sorted { providerDisplayName($0.name) < providerDisplayName($1.name) }
    }

    private var providerOverview: SettingsProviderOverview {
        SettingsPresentation.providerOverview(providers)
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

    private var hasConfiguredAgentDefault: Bool {
        agentConfig?.ready == true &&
            selectedAgentProvider != nil &&
            !agentModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var shouldShowAgentDefaultEditor: Bool {
        SettingsPresentation.shouldShowDefaultModelEditor(
            isEditing: isEditingAgentDefault,
            isConfigured: hasConfiguredAgentDefault
        )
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

    private var shouldShowMediaDefaultEditor: Bool {
        SettingsPresentation.shouldShowDefaultModelEditor(
            isEditing: isEditingMediaDefault,
            isConfigured: hasMediaConfig
        )
    }

    private var mediaDefaultSummaryRows: [DefaultModelSummaryRow] {
        var rows: [DefaultModelSummaryRow] = []
        if let provider = selectedMediaImageProvider,
           !mediaImageModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        {
            rows.append(
                DefaultModelSummaryRow(
                    title: "图片",
                    provider: providerDisplayName(provider.name),
                    model: mediaImageModel,
                    icon: "photo"
                )
            )
        }
        if let provider = selectedMediaVideoProvider,
           !mediaVideoModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        {
            rows.append(
                DefaultModelSummaryRow(
                    title: "视频",
                    provider: providerDisplayName(provider.name),
                    model: mediaVideoModel,
                    icon: "video"
                )
            )
        }
        return rows
    }

    private var agentOverviewDetail: String {
        if agentConfig?.ready == true {
            let provider = agentProviderName.isEmpty ? "Provider 未设置" : providerDisplayName(agentProviderName)
            let model = agentModel.isEmpty ? "模型未设置" : agentModel
            return "\(provider) · \(model)"
        }
        return textProviders.isEmpty ? "先新增文本 Provider" : "选择文本 Provider 和模型后启用"
    }

    private var mediaOverviewDetail: String {
        var parts: [String] = []
        if !mediaImageProviderName.isEmpty || !mediaImageModel.isEmpty {
            parts.append("图片 \(mediaImageModel.isEmpty ? "未选模型" : mediaImageModel)")
        }
        if !mediaVideoProviderName.isEmpty || !mediaVideoModel.isEmpty {
            parts.append("视频 \(mediaVideoModel.isEmpty ? "未选模型" : mediaVideoModel)")
        }
        return parts.isEmpty ? "可分别配置图片和视频模型" : parts.joined(separator: " · ")
    }

    private var providerOverviewDetail: String {
        "文本 \(providerOverview.count(for: .text)) · 图片 \(providerOverview.count(for: .image)) · 视频 \(providerOverview.count(for: .video))"
    }

    private var providerManagerSummary: String {
        guard providerOverview.totalConfigured > 0 else {
            return "新增 provider 后用于 Agent、讨论室和媒体生成。"
        }
        return "已配置 \(providerOverview.totalConfigured) 个，\(providerOverview.availableConfigured) 个可用；\(providerOverviewDetail)"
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
        return !providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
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

    // MARK: - Helpers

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

    private func providerChooserSubtitle(_ provider: LLMProviderInfo) -> String {
        let models = knownModels(for: provider)
        if models.isEmpty {
            return protocolLabel(provider.protocol)
        }
        return "\(models.count) 个模型 · \(protocolLabel(provider.protocol))"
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

    private func startCreatingProvider() {
        isCreatingProvider = true
        selectedProviderName = nil
        providerAPIKey = ""
        apiError = nil
        apiNotice = nil
        if let custom = ProviderPresetCatalog.all.first(where: { $0.id == "custom" }) {
            selectPreset(custom)
        } else {
            selectedPresetID = "custom"
            providerName = ""
            providerBaseURL = ""
            providerDefaultModel = ""
            providerKind = .text
            ensureProtocolSupportedByKind()
            providerModelsText = ""
            clearProviderAPIKey = false
            showModelList = false
        }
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

    private func clearAPIMessages() {
        apiError = nil
        apiNotice = nil
    }

    private func showAPIError(_ message: String) {
        apiError = message
        apiNotice = nil
        showToast(message, .error)
    }

    private func showAPINotice(_ message: String) {
        apiNotice = message
        apiError = nil
        showToast(message, .success)
    }

    // MARK: - Async Operations

    @MainActor
    private func loadProvidersIfNeeded() async {
        if providers.isEmpty || agentConfig == nil || mediaConfig.outputDir.isEmpty {
            await loadProviders()
        }
    }

    @MainActor
    private func loadProviders() async {
        isLoadingProviders = true
        clearAPIMessages()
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
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func loadAgentConfig(clearMessages: Bool = true) async {
        isLoadingAgentConfig = true
        if clearMessages {
            clearAPIMessages()
        }
        defer { isLoadingAgentConfig = false }

        do {
            let config = try await apiClient.fetchAgentConfig()
            applyAgentConfig(config)
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func loadMediaConfig(clearMessages: Bool = true) async {
        isLoadingMediaConfig = true
        if clearMessages {
            clearAPIMessages()
        }
        defer { isLoadingMediaConfig = false }

        do {
            let config = try await apiClient.fetchMediaConfig()
            applyMediaConfig(config)
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func loadModels(for provider: LLMProviderInfo) async {
        loadingModelProviders.insert(provider.name)
        clearAPIMessages()
        defer { loadingModelProviders.remove(provider.name) }

        do {
            let models = try await apiClient.fetchModels(provider: provider.name)
            providerModels[provider.name] = models
            if selectedProviderName == provider.name {
                providerModelsText = models.joined(separator: "\n")
                showModelList = true
            }
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func probeModels() async {
        isProbingModels = true
        clearAPIMessages()
        defer { isProbingModels = false }

        let payload = ProviderModelProbePayload(
            apiKey: providerAPIKey.trimmingCharacters(in: .whitespacesAndNewlines),
            baseURL: providerBaseURL.trimmingCharacters(in: .whitespacesAndNewlines),
            kind: providerKind,
            protocol: providerProtocol
        )

        do {
            let models = try await apiClient.probeModels(payload)
            providerModelsText = models.joined(separator: "\n")
            showModelList = true
            showAPINotice(models.isEmpty ? "未探测到模型，请手动输入模型 ID。" : "已探测到 \(models.count) 个模型，请选择默认模型。")
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func saveProvider() async {
        isSavingProvider = true
        clearAPIMessages()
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
            showAPINotice("已保存 \(saved.name)")
            isCreatingProvider = false
            selectedProviderName = nil
            await loadProviders()
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func saveAgentConfig() async {
        guard canSaveAgentConfig else { return }
        isSavingAgentConfig = true
        clearAPIMessages()
        defer { isSavingAgentConfig = false }

        let payload = AppAgentConfigPayload(
            provider: agentProviderName.trimmingCharacters(in: .whitespacesAndNewlines),
            model: agentModel.trimmingCharacters(in: .whitespacesAndNewlines)
        )

        do {
            let saved = try await apiClient.updateAgentConfig(payload)
            applyAgentConfig(saved)
            isEditingAgentDefault = false
            showAPINotice("已保存应用驱动 AI 配置")
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func clearAgentConfig() async {
        isSavingAgentConfig = true
        clearAPIMessages()
        defer { isSavingAgentConfig = false }

        do {
            let saved = try await apiClient.updateAgentConfig(
                AppAgentConfigPayload(provider: "", model: "")
            )
            applyAgentConfig(saved)
            isEditingAgentDefault = false
            showAPINotice("已停用应用驱动 AI 专用模型")
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func saveMediaConfig() async {
        guard canSaveMediaConfig else { return }
        isSavingMediaConfig = true
        clearAPIMessages()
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
            isEditingMediaDefault = false
            showAPINotice("已保存媒体生成配置")
        } catch {
            showAPIError(error.localizedDescription)
        }
    }

    @MainActor
    private func deleteSelectedProvider() async {
        guard let name = selectedProviderName else { return }
        isDeletingProvider = true
        clearAPIMessages()
        defer { isDeletingProvider = false }

        do {
            try await apiClient.deleteProvider(name: name)
            showAPINotice("已删除 \(name)")
            selectedProviderName = nil
            await loadProviders()
        } catch {
            showAPIError(error.localizedDescription)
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
            label: "OpenAI API 兼容",
            description: "OpenAI 兼容 /chat/completions 协议；也可用于兼容服务的图片/视频模型。"
        ),
        ProviderProtocolInfo(
            id: "openai_responses_api",
            label: "OpenAI Responses API 兼容",
            description: "OpenAI /responses 协议；可用于支持 Responses 的兼容服务。"
        ),
        ProviderProtocolInfo(
            id: "gemini_generate_content",
            label: "Gemini Native generateContent (需开启路由)",
            description: "Google Gemini generateContent 协议"
        ),
    ]
}
