import SwiftUI

public struct NewDiscussionView: View {
    @Bindable private var viewModel: DiscussionViewModel
    private let apiClient: APIClient
    private let openAPISettings: () -> Void

    @State private var topic = ""
    @State private var maxRounds = 3
    @State private var maxRoundsText = "3"
    @State private var providers: [LLMProviderInfo] = []
    @State private var systemAgents: [SystemAgent] = []
    @State private var discussionPresets: [DiscussionPreset] = []
    @State private var selectedPresetID: String?
    @State private var selectedSystemAgentIDs: Set<String> = []
    @State private var selectionMode: DiscussionPresetSelection.Mode = .systemPreset
    @State private var providerModels: [String: [String]] = [:]
    @State private var agentModelDrafts: [String: DiscussionAgentModelDraft] = [:]
    @State private var roleDrafts = DiscussionRoleDraft.defaults
    @State private var isLoadingProviders = false
    @State private var loadingModelProviders: Set<String> = []
    @State private var localError: String?

    public init(
        viewModel: DiscussionViewModel,
        apiClient: APIClient,
        openAPISettings: @escaping () -> Void
    ) {
        self.viewModel = viewModel
        self.apiClient = apiClient
        self.openAPISettings = openAPISettings
    }

    public var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                header
                if let message = viewModel.errorMessage ?? localError {
                    discussionStatus(message, color: Theme.danger, icon: "exclamationmark.triangle.fill")
                }
                topicPanel
                presetsPanel
                rolesPanel
                actionBar
            }
            .frame(maxWidth: 920, alignment: .leading)
            .padding(24)
            .frame(maxWidth: .infinity, alignment: .top)
        }
        .background(Theme.workspace)
        .task {
            await loadCatalog()
            await loadProviders()
        }
    }

    private var header: some View {
        HStack(spacing: 12) {
            Image(systemName: "bubble.left.and.bubble.right.fill")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.primary)
                .frame(width: 36, height: 36)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            VStack(alignment: .leading, spacing: 3) {
                Text("新建讨论")
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text("为一个问题分配多个 AI 角色，自动拉齐方案和分歧。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            if viewModel.isStartingDiscussion {
                ProgressView()
                    .controlSize(.small)
            }
        }
        .padding(18)
        .feishuPanel()
    }

    private var topicPanel: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("讨论目标")
                .font(Theme.sectionTitleFont())
                .foregroundStyle(Theme.textPrimary)

            DiscussionTextArea(
                title: "问题",
                placeholder: "例如：把首页 Agent 做成真正能接管应用的方案怎么落地？",
                text: $topic,
                minHeight: 96
            )

            HStack(spacing: 8) {
                Text("轮次")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                ForEach(DiscussionRoundSelection.presets, id: \.self) { round in
                    DiscussionPillButton(title: "\(round)", isSelected: maxRounds == round) {
                        setMaxRounds(round)
                    }
                }
                roundInput
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        }
        .padding(16)
        .feishuPanel()
    }

    private var rolesPanel: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("AI 角色")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text(usePreset ? "从系统 Agent 库选择已调教角色；也可在上方选择自定义角色。" : "从系统 Agent 中勾选预设角色，也可以继续添加手写角色。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                if !usePreset {
                    DiscussionGhostButton(title: "添加角色", icon: "plus") {
                        addRole()
                    }
                }
            }

            if usePreset, let preset = selectedPreset {
                selectedPresetAgents(preset)
            } else if isLoadingProviders {
                HStack(spacing: 10) {
                    ProgressView()
                        .controlSize(.small)
                    Text("加载模型供应商")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                }
                .frame(maxWidth: .infinity, minHeight: 72)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else if providers.isEmpty {
                HStack(spacing: 10) {
                    Image(systemName: "network.slash")
                        .font(.system(size: 13, weight: .medium))
                    Text("还没有可用的模型供应商，先去 API 设置里新增 provider。")
                        .font(.system(size: 12))
                    Spacer()
                    DiscussionGhostButton(title: "API 设置", icon: "network") {
                        openAPISettings()
                    }
                }
                .foregroundStyle(Theme.textTertiary)
                .padding(12)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                customRoleComposer
            }
        }
        .padding(16)
        .feishuPanel()
    }

    private var customRoleComposer: some View {
        VStack(alignment: .leading, spacing: 14) {
            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 8) {
                    StatusPill("系统 Agent \(selectedSystemAgentIDs.count)", color: selectedSystemAgentIDs.isEmpty ? Theme.textTertiary : Theme.primary)
                    Text("可从已调教角色中勾选，也可不选。")
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                    Spacer()
                }

                LazyVGrid(columns: [GridItem(.adaptive(minimum: 250), spacing: 10)], alignment: .leading, spacing: 10) {
                    ForEach(systemAgentChoicesForCustomMode) { agent in
                        systemAgentToggle(agent, enforceMinimum: false)
                    }
                }
            }

            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 8) {
                    StatusPill("手写角色 \(activeCustomRoleDrafts.count)", color: activeCustomRoleDrafts.isEmpty ? Theme.textTertiary : Theme.primary)
                    Text("需要特殊 prompt 或指定模型时在这里添加。")
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                    Spacer()
                }

                ForEach(roleDrafts.indices, id: \.self) { index in
                    DiscussionRoleEditor(
                        draft: $roleDrafts[index],
                        providers: providers,
                        modelChoices: modelChoices(for: roleDrafts[index].provider),
                        isLoadingModels: loadingModelProviders.contains(roleDrafts[index].provider),
                        canRemove: roleDrafts.count > 1,
                        onRemove: {
                            removeRole(id: roleDrafts[index].id)
                        },
                        onLoadModels: {
                            Task { await loadModels(for: roleDrafts[index].provider) }
                        }
                    )
                }
            }
        }
    }

    private var actionBar: some View {
        HStack(spacing: 10) {
            DiscussionGhostButton(title: "取消", icon: "xmark") {
                viewModel.cancelNewDiscussion()
            }
            .disabled(viewModel.isStartingDiscussion)
            Spacer()
            DiscussionPrimaryButton(title: viewModel.isStartingDiscussion ? "讨论中" : "开始讨论", icon: "play.fill") {
                startDiscussion()
            }
            .disabled(!canStart || viewModel.isStartingDiscussion)
        }
    }

    private var canStart: Bool {
        let hasTopic = !topic.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if usePreset {
            return hasTopic && selectedPreset != nil && selectedAgentIDs.count >= 2 && selectedAgentIDs.allSatisfy(agentModelConfigured)
        }
        return hasTopic && customModeParticipants.count >= 2 &&
            activeCustomRoleDrafts.allSatisfy { draft in
                !draft.name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
                    !draft.role.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
                    !draft.provider.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
                    !draft.model.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            } &&
            selectedSystemAgentIDs.allSatisfy(agentModelConfigured)
    }

    private func startDiscussion() {
        localError = nil
        let selectedMaxRounds = DiscussionRoundSelection.normalized(maxRoundsText, fallback: maxRounds)
        setMaxRounds(selectedMaxRounds)
        guard canStart else {
            localError = usePreset ? "需要填写讨论目标，至少选择两个系统 Agent，并为每个 Agent 配好模型。" : "需要填写讨论目标，并至少配置两个完整 AI 角色；已选系统 Agent 也需要模型。"
            return
        }
        if usePreset, let preset = selectedPreset {
            Task {
                await viewModel.createPresetDiscussion(
                    topic: topic.trimmingCharacters(in: .whitespacesAndNewlines),
                    preset: preset,
                    selectedAgentIDs: selectedAgentIDs,
                    agentModels: selectedAgentModelPayload,
                    maxRounds: selectedMaxRounds
                )
            }
            return
        }
        let participants = customModeParticipants
        Task {
            await viewModel.createDiscussion(
                topic: topic.trimmingCharacters(in: .whitespacesAndNewlines),
                maxRounds: selectedMaxRounds,
                participants: participants
            )
        }
    }

    private var selectedPreset: DiscussionPreset? {
        guard usePreset else { return nil }
        return discussionPresets.first { $0.id == selectedPresetID } ?? discussionPresets.first
    }

    private var usePreset: Bool {
        selectionMode == .systemPreset
    }

    private var presetsPanel: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("讨论预设")
                        .font(Theme.sectionTitleFont())
                        .foregroundStyle(Theme.textPrimary)
                    Text("从系统 Agent 库选择一组已调教角色。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
            }

            if discussionPresets.isEmpty {
                Text("未加载到讨论预设，将使用自定义角色。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(12)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 220), spacing: 10)], alignment: .leading, spacing: 10) {
                    ForEach(discussionPresets) { preset in
                        DiscussionPresetButton(
                            preset: preset,
                            agentNames: agentNames(for: preset),
                            isSelected: usePreset && selectedPreset?.id == preset.id
                        ) {
                            selectedPresetID = preset.id
                            selectionMode = .systemPreset
                            setMaxRounds(preset.recommendedRounds)
                            selectedSystemAgentIDs = Set(preset.agentIDs)
                        }
                    }
                    DiscussionCustomPresetButton(isSelected: !usePreset) {
                        selectedPresetID = DiscussionPresetSelection.customID
                        selectionMode = .customRoles
                        if selectedSystemAgentIDs.isEmpty, let selectedPreset {
                            selectedSystemAgentIDs = Set(selectedPreset.agentIDs)
                        }
                    }
                }
            }
        }
        .padding(16)
        .feishuPanel()
    }

    private func selectedPresetAgents(_ preset: DiscussionPreset) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .center, spacing: 12) {
                VStack(alignment: .leading, spacing: 5) {
                    HStack(spacing: 8) {
                        StatusPill("已选 \(selectedAgentIDs.count)", color: selectedAgentIDs.count >= 2 ? Theme.primary : Theme.warning)
                        Text(preset.name)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                            .lineLimit(1)
                    }
                    Text("按本次讨论增删角色；每个角色沿用默认模型，也可单独调整。")
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                Spacer(minLength: 0)
                DiscussionGhostButton(title: "恢复预设", icon: "arrow.counterclockwise") {
                    selectedSystemAgentIDs = Set(preset.agentIDs)
                }
                .disabled(selectedSystemAgentIDs == Set(preset.agentIDs))
            }

            LazyVGrid(columns: [GridItem(.adaptive(minimum: 360), spacing: 10)], alignment: .leading, spacing: 10) {
                ForEach(systemAgentChoices(for: preset)) { agent in
                    systemAgentToggle(agent)
                }
            }
        }
    }

    private func systemAgentToggle(_ agent: SystemAgent) -> some View {
        systemAgentToggle(agent, enforceMinimum: true)
    }

    private func systemAgentToggle(_ agent: SystemAgent, enforceMinimum: Bool) -> some View {
        let isSelected = selectedSystemAgentIDs.contains(agent.id)
        let draft = agentModelDraft(for: agent)
        let models = modelChoices(for: draft.provider)
        return SystemAgentChoiceCard(
            agent: agent,
            isSelected: isSelected,
            category: categoryLabel(agent.category),
            providerTitle: draft.provider.isEmpty ? "Provider 未配置" : providerDisplayName(draft.provider),
            modelTitle: draft.model.isEmpty ? "模型未配置" : draft.model,
            providerActions: configuredProviders.map { provider in
                LTMenuAction(providerDisplayName(provider.name)) {
                    selectAgentProvider(agentID: agent.id, provider: provider)
                }
            },
            modelActions: models.map { model in
                LTMenuAction(model) {
                    updateAgentModel(agentID: agent.id, model: model)
                }
            },
            isModelDisabled: draft.provider.isEmpty || models.isEmpty,
            isRefreshingModels: loadingModelProviders.contains(draft.provider),
            onToggle: {
                toggleSystemAgent(agent.id, enforceMinimum: enforceMinimum)
            },
            onRefreshModels: {
                Task { await loadModels(for: draft.provider) }
            }
        )
    }

    @MainActor
    private func loadCatalog() async {
        do {
            async let agents = apiClient.fetchAgentCatalog(enabled: true, availableIn: "discussion")
            async let presets = apiClient.fetchDiscussionPresets()
            let loadedAgents = try await agents
            systemAgents = loadedAgents.map(\.asSystemAgent)
            discussionPresets = try await presets
            ensureAgentModelDrafts()
            if selectedPresetID == nil {
                selectedPresetID = discussionPresets.first { $0.id == "technical_architecture" }?.id ?? discussionPresets.first?.id
            }
            if selectedSystemAgentIDs.isEmpty, let selectedPreset {
                selectedSystemAgentIDs = Set(selectedPreset.agentIDs)
                setMaxRounds(selectedPreset.recommendedRounds)
            }
            if discussionPresets.isEmpty {
                selectionMode = .customRoles
            }
        } catch {
            selectionMode = .customRoles
        }
    }

    @MainActor
    private func loadProviders() async {
        isLoadingProviders = true
        localError = nil
        defer { isLoadingProviders = false }

        do {
            providers = try await apiClient.fetchProviders()
            providerModels = Dictionary(uniqueKeysWithValues: providers.map { ($0.name, $0.models) })
            applyDefaultProviderIfNeeded()
            ensureAgentModelDrafts()
        } catch {
            localError = error.localizedDescription
        }
    }

    @MainActor
    private func loadModels(for providerName: String) async {
        guard !providerName.isEmpty else { return }
        loadingModelProviders.insert(providerName)
        localError = nil
        defer { loadingModelProviders.remove(providerName) }

        do {
            providerModels[providerName] = try await apiClient.fetchModels(provider: providerName)
            normalizeAgentModelDrafts(for: providerName)
        } catch {
            localError = error.localizedDescription
        }
    }

    private func modelChoices(for providerName: String) -> [String] {
        guard let provider = providers.first(where: { $0.name == providerName }) else { return [] }
        return providerModels[providerName] ?? provider.models
    }

    private var configuredProviders: [LLMProviderInfo] {
        providers.filter(\.available)
    }

    private func providerDisplayName(_ name: String) -> String {
        name
            .split(separator: "-")
            .map { $0.capitalized }
            .joined(separator: " ")
    }

    private func agentModelDraft(for agent: SystemAgent) -> DiscussionAgentModelDraft {
        agentModelDrafts[agent.id] ?? defaultAgentModelDraft(for: agent)
    }

    private func agentModelDraft(for id: String) -> DiscussionAgentModelDraft {
        if let agent = systemAgents.first(where: { $0.id == id }) {
            return agentModelDraft(for: agent)
        }
        return agentModelDrafts[id] ?? DiscussionAgentModelDraft(provider: "", model: "")
    }

    private func defaultAgentModelDraft(for agent: SystemAgent) -> DiscussionAgentModelDraft {
        let provider = providerForAgent(agent)
        let providerModels = modelChoices(for: provider?.name ?? "")
        let model = firstNonEmpty(agent.defaultModel, provider?.defaultModel, providerModels.first)
        return DiscussionAgentModelDraft(provider: provider?.name ?? "", model: model)
    }

    private func providerForAgent(_ agent: SystemAgent) -> LLMProviderInfo? {
        let available = configuredProviders
        if let defaultProvider = agent.defaultProvider?.trimmingCharacters(in: .whitespacesAndNewlines),
           !defaultProvider.isEmpty,
           let provider = available.first(where: { $0.name == defaultProvider }) {
            return provider
        }
        return available.first
    }

    private func agentModelConfigured(_ id: String) -> Bool {
        let draft = agentModelDraft(for: id)
        return !draft.provider.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !draft.model.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var selectedAgentModelPayload: [String: [String: String]] {
        Dictionary(uniqueKeysWithValues: selectedAgentIDs.compactMap { id in
            let draft = agentModelDraft(for: id)
            let provider = draft.provider.trimmingCharacters(in: .whitespacesAndNewlines)
            let model = draft.model.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !provider.isEmpty, !model.isEmpty else { return nil }
            return (id, ["provider": provider, "model": model])
        })
    }

    private var selectedAgentModelOverrides: [String: DiscussionParticipantBuilder.AgentModelOverride] {
        Dictionary(uniqueKeysWithValues: selectedSystemAgentIDs.compactMap { id in
            let draft = agentModelDraft(for: id)
            let provider = draft.provider.trimmingCharacters(in: .whitespacesAndNewlines)
            let model = draft.model.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !provider.isEmpty, !model.isEmpty else { return nil }
            return (id, DiscussionParticipantBuilder.AgentModelOverride(provider: provider, model: model))
        })
    }

    private func firstNonEmpty(_ values: String?...) -> String {
        for value in values {
            let trimmed = value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if !trimmed.isEmpty {
                return trimmed
            }
        }
        return ""
    }

    private func agentNames(for preset: DiscussionPreset) -> String {
        preset.agentIDs.map(agentName(for:)).joined(separator: "、")
    }

    private var selectedAgentIDs: [String] {
        SystemAgentSelection.orderedAgentIDs(
            selectedIDs: selectedSystemAgentIDs,
            presetIDs: selectedPreset?.agentIDs ?? [],
            catalogIDs: systemAgents.map(\.id)
        )
    }

    private var systemAgentChoicesForCustomMode: [SystemAgent] {
        if !systemAgents.isEmpty {
            return systemAgents
        }
        if let preset = discussionPresets.first(where: { $0.id != DiscussionPresetSelection.customID }) {
            return systemAgentChoices(for: preset)
        }
        return []
    }

    private var customModeParticipants: [Discussion.Participant] {
        DiscussionParticipantBuilder.customParticipants(
            selectedSystemAgentIDs: selectedSystemAgentIDs,
            systemAgents: systemAgents,
            customRoles: activeCustomRoleDrafts.map { draft in
                DiscussionParticipantBuilder.CustomRole(
                    id: draft.id,
                    name: draft.name.trimmingCharacters(in: .whitespacesAndNewlines),
                    role: draft.role.trimmingCharacters(in: .whitespacesAndNewlines),
                    provider: draft.provider.trimmingCharacters(in: .whitespacesAndNewlines),
                    model: draft.model.trimmingCharacters(in: .whitespacesAndNewlines),
                    system: draft.system.trimmingCharacters(in: .whitespacesAndNewlines)
                )
            },
            agentModelOverrides: selectedAgentModelOverrides
        )
    }

    private var activeCustomRoleDrafts: [DiscussionRoleDraft] {
        roleDrafts.filter { draft in
            [draft.name, draft.role, draft.provider, draft.model, draft.system].contains {
                !$0.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            }
        }
    }

    private func systemAgentChoices(for preset: DiscussionPreset) -> [SystemAgent] {
        if !systemAgents.isEmpty {
            return systemAgents
        }
        return preset.agentIDs.map { id in
            SystemAgent(
                id: id,
                name: SystemAgentCatalog.displayName(for: id),
                category: "core",
                role: "系统 Agent",
                capabilities: [],
                defaultProvider: nil,
                defaultModel: nil,
                systemPrompt: "",
                styleRules: [],
                outputContract: "",
                availableIn: ["discussion"]
            )
        }
    }

    private func agentName(for id: String) -> String {
        systemAgents.first { $0.id == id }?.name ?? SystemAgentCatalog.displayName(for: id)
    }

    private func agentRole(for id: String) -> String {
        systemAgents.first { $0.id == id }?.role ?? "系统 Agent"
    }

    private func applyDefaultProviderIfNeeded() {
        guard let provider = providers.first else { return }
        for index in roleDrafts.indices where roleDrafts[index].provider.isEmpty {
            roleDrafts[index].provider = provider.name
            roleDrafts[index].model = provider.defaultModel
        }
    }

    private func ensureAgentModelDrafts() {
        var next = agentModelDrafts
        let validIDs = Set(systemAgents.map(\.id))
        next = next.filter { validIDs.contains($0.key) }
        for agent in systemAgents {
            let current = next[agent.id]
            if current == nil ||
                current?.provider.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == true ||
                current?.model.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == true {
                next[agent.id] = defaultAgentModelDraft(for: agent)
            }
        }
        agentModelDrafts = next
    }

    private func normalizeAgentModelDrafts(for providerName: String) {
        let models = modelChoices(for: providerName)
        guard !models.isEmpty else { return }
        for (agentID, draft) in agentModelDrafts where draft.provider == providerName && draft.model.isEmpty {
            agentModelDrafts[agentID] = DiscussionAgentModelDraft(provider: providerName, model: models[0])
        }
    }

    private func selectAgentProvider(agentID: String, provider: LLMProviderInfo) {
        let models = modelChoices(for: provider.name)
        let model = firstNonEmpty(provider.defaultModel, models.first)
        agentModelDrafts[agentID] = DiscussionAgentModelDraft(provider: provider.name, model: model)
    }

    private func updateAgentModel(agentID: String, model: String) {
        var draft = agentModelDraft(for: agentID)
        draft.model = model
        agentModelDrafts[agentID] = draft
    }

    private func toggleSystemAgent(_ id: String, enforceMinimum: Bool = true) {
        if selectedSystemAgentIDs.contains(id) {
            guard !enforceMinimum || selectedSystemAgentIDs.count > 2 else {
                localError = "至少保留两个系统 Agent 参与讨论。"
                return
            }
            selectedSystemAgentIDs.remove(id)
        } else {
            selectedSystemAgentIDs.insert(id)
            if let agent = systemAgents.first(where: { $0.id == id }),
               agentModelDrafts[id] == nil {
                agentModelDrafts[id] = defaultAgentModelDraft(for: agent)
            }
            localError = nil
        }
    }

    private var roundInput: some View {
        HStack(spacing: 6) {
            LTTextInput("自定义", text: $maxRoundsText, width: 54, height: 30, alignment: .center)
                .onSubmit(normalizeRoundInput)
                .onChange(of: maxRoundsText) { _, newValue in
                    let filtered = newValue.filter(\.isNumber)
                    if filtered != newValue {
                        maxRoundsText = filtered
                    }
                    if let value = Int(filtered),
                       (DiscussionRoundSelection.minimum...DiscussionRoundSelection.maximum).contains(value) {
                        maxRounds = value
                    }
                }
                .help("自定义轮次，范围 2-8")
            LTStepper(value: $maxRounds, in: DiscussionRoundSelection.minimum...DiscussionRoundSelection.maximum, width: 48)
                .onChange(of: maxRounds) { _, newValue in
                    maxRoundsText = "\(DiscussionRoundSelection.normalized(newValue))"
                }
        }
    }

    private var isCustomRound: Bool {
        !DiscussionRoundSelection.presets.contains(maxRounds)
    }

    private func setMaxRounds(_ value: Int) {
        maxRounds = DiscussionRoundSelection.normalized(value)
        maxRoundsText = "\(maxRounds)"
    }

    private func normalizeRoundInput() {
        setMaxRounds(DiscussionRoundSelection.normalized(maxRoundsText, fallback: maxRounds))
    }

    private func categoryLabel(_ category: String) -> String {
        switch category {
        case "core": "核心"
        case "specialist": "专项"
        case "execution": "产物"
        default: category
        }
    }

    private func addRole() {
        var draft = DiscussionRoleDraft(
            name: "执行官",
            role: "落地执行",
            system: "把讨论收敛成可执行步骤，关注成本、依赖、验证方式和下一步。"
        )
        if let provider = providers.first {
            draft.provider = provider.name
            draft.model = provider.defaultModel
        }
        roleDrafts.append(draft)
    }

    private func removeRole(id: String) {
        guard roleDrafts.count > 1 else { return }
        roleDrafts.removeAll { $0.id == id }
    }

    private func discussionStatus(_ message: String, color: Color, icon: String) -> some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
            Text(message)
                .font(.system(size: 12))
            Spacer()
        }
        .foregroundStyle(color)
        .padding(12)
        .background(color.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }
}

private struct DiscussionRoleDraft: Identifiable, Equatable {
    let id = UUID().uuidString
    var name: String
    var role: String
    var provider = ""
    var model = ""
    var system: String

    static let defaults: [DiscussionRoleDraft] = [
        DiscussionRoleDraft(
            name: "产品负责人",
            role: "产品决策",
            system: "从用户目标、体验路径和范围控制出发，指出应该做什么以及不该做什么。"
        ),
        DiscussionRoleDraft(
            name: "系统架构师",
            role: "技术方案",
            system: "从架构、数据流、接口边界和长期可维护性出发，给出清晰技术方案。"
        ),
        DiscussionRoleDraft(
            name: "风险审查",
            role: "反方质疑",
            system: "主动找出方案中的风险、缺口、成本和验证盲点，并提出修正建议。"
        )
    ]
}

private struct DiscussionAgentModelDraft: Equatable {
    var provider: String
    var model: String
}

private struct SystemAgentChoiceCard: View {
    let agent: SystemAgent
    let isSelected: Bool
    let category: String
    let providerTitle: String
    let modelTitle: String
    let providerActions: [LTMenuAction]
    let modelActions: [LTMenuAction]
    let isModelDisabled: Bool
    let isRefreshingModels: Bool
    let onToggle: () -> Void
    let onRefreshModels: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            headerRow
            bottomRow
        }
        .padding(12)
        .frame(maxWidth: .infinity, minHeight: 124, alignment: .topLeading)
        .background(isSelected ? Theme.primarySoft.opacity(0.28) : Theme.raisedBackground.opacity(0.72))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.32) : Theme.separator.opacity(0.72), lineWidth: Theme.hairline)
        }
        .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .onTapGesture {
            onToggle()
        }
    }

    private var headerRow: some View {
        HStack(alignment: .center, spacing: 11) {
            selectionMark
            AgentAvatarView(
                id: agent.id,
                name: agent.name,
                size: 36,
                showsRing: isSelected,
                symbol: agent.avatarSymbol,
                accentHex: agent.avatarAccent,
                backgroundHex: agent.avatarBackground,
                imageDataURL: agent.avatarImage
            )
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 7) {
                    Text(agent.name)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(isSelected ? Theme.textPrimary : Theme.textSecondary)
                        .lineLimit(1)
                    Text(category)
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textTertiary)
                        .padding(.horizontal, 7)
                        .frame(height: 20)
                        .background(isSelected ? Theme.primarySoft : Theme.hoverBackground)
                        .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
                }
                Text(agent.role)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            Spacer(minLength: 0)
        }
        .contentShape(Rectangle())
    }

    private var selectionMark: some View {
        ZStack {
            RoundedRectangle(cornerRadius: 5, style: .continuous)
                .fill(isSelected ? Theme.primary : Color.clear)
                .frame(width: 18, height: 18)
                .overlay {
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .stroke(isSelected ? Theme.primary : Theme.textTertiary.opacity(0.72), lineWidth: 1.4)
                }
            if isSelected {
                Image(systemName: "checkmark")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundStyle(.white)
            }
        }
        .frame(width: 24, height: 24)
    }

    @ViewBuilder
    private var bottomRow: some View {
        if isSelected {
            modelConfigRow
        } else {
            HStack(spacing: 8) {
                Image(systemName: "plus.circle")
                    .font(.system(size: 11, weight: .semibold))
                Text("点击卡片加入本次讨论")
                    .font(.system(size: 11, weight: .medium))
                Spacer(minLength: 0)
            }
            .foregroundStyle(Theme.textTertiary)
            .padding(.leading, 35)
            .frame(height: 32)
        }
    }

    private var modelConfigRow: some View {
        HStack(spacing: 8) {
            CompactAgentMenu(
                title: providerTitle,
                icon: "network",
                width: 138,
                actions: providerActions
            )
            CompactAgentMenu(
                title: modelTitle,
                icon: "cpu",
                width: 170,
                actions: modelActions
            )
            .disabled(isModelDisabled)
            DiscussionIconButton(
                icon: isRefreshingModels ? "arrow.triangle.2.circlepath" : "antenna.radiowaves.left.and.right",
                help: "拉取模型",
                style: .normal,
                action: onRefreshModels
            )
            .disabled(isModelDisabled || isRefreshingModels)
        }
        .padding(.leading, 35)
        .frame(height: 32)
    }
}

private struct CompactAgentMenu: View {
    let title: String
    let icon: String
    let width: CGFloat
    let actions: [LTMenuAction]

    var body: some View {
        Menu {
            ForEach(actions) { item in
                Button {
                    guard item.isEnabled else { return }
                    item.action()
                } label: {
                    if let itemIcon = item.icon {
                        Label(item.title, systemImage: itemIcon)
                    } else {
                        Text(item.title)
                    }
                }
                .disabled(!item.isEnabled)
            }
        } label: {
            Label {
                Text(title)
                    .lineLimit(1)
                    .truncationMode(.middle)
            } icon: {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .medium))
            }
            .font(.system(size: 11, weight: .medium))
            .foregroundStyle(Theme.textSecondary)
            .padding(.horizontal, 10)
            .frame(width: width, height: 30)
            .background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .menuStyle(.borderlessButton)
    }
}

private struct DiscussionRoleEditor: View {
    @Binding var draft: DiscussionRoleDraft
    let providers: [LLMProviderInfo]
    let modelChoices: [String]
    let isLoadingModels: Bool
    let canRemove: Bool
    let onRemove: () -> Void
    let onLoadModels: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                DiscussionTextField(title: "名称", placeholder: "角色名称", text: $draft.name, width: 180)
                DiscussionTextField(title: "职责", placeholder: "例如：技术方案", text: $draft.role, width: 220)
                Spacer()
                if canRemove {
                    DiscussionIconButton(icon: "trash", help: "删除角色", action: onRemove)
                }
            }

            providerGrid

            HStack(alignment: .center, spacing: 10) {
                DiscussionTextField(title: "模型", placeholder: "model-id", text: $draft.model)
                DiscussionGhostButton(title: isLoadingModels ? "拉取中" : "拉取模型", icon: "antenna.radiowaves.left.and.right", action: onLoadModels)
                    .disabled(draft.provider.isEmpty || isLoadingModels)
            }

            if !modelChoices.isEmpty {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 148), spacing: 8)], alignment: .leading, spacing: 8) {
                    ForEach(modelChoices, id: \.self) { model in
                        DiscussionModelChip(title: model, isSelected: draft.model == model) {
                            draft.model = model
                        }
                    }
                }
            }

            DiscussionTextArea(
                title: "System Prompt",
                placeholder: "告诉这个 AI 角色应该如何思考和发言",
                text: $draft.system,
                minHeight: 76
            )
        }
        .padding(14)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var providerGrid: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Provider")
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 160), spacing: 8)], alignment: .leading, spacing: 8) {
                ForEach(providers) { provider in
                    DiscussionProviderButton(
                        title: providerDisplayName(provider.name),
                        subtitle: provider.defaultModel,
                        isSelected: draft.provider == provider.name
                    ) {
                        draft.provider = provider.name
                        if draft.model.isEmpty {
                            draft.model = provider.defaultModel
                        }
                    }
                }
            }
        }
    }

    private func providerDisplayName(_ name: String) -> String {
        name
            .split(separator: "-")
            .map { $0.capitalized }
            .joined(separator: " ")
    }
}

private struct DiscussionTextField: View {
    let title: String
    let placeholder: String
    @Binding var text: String
    var width: CGFloat = 280

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            LTTextInput(placeholder, text: $text, width: width, height: 34)
        }
    }
}

private struct DiscussionTextArea: View {
    let title: String
    let placeholder: String
    @Binding var text: String
    var minHeight: CGFloat

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            LTTextArea(placeholder, text: $text, height: minHeight)
        }
    }
}

private struct DiscussionProviderButton: View {
    let title: String
    let subtitle: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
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
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 10)
            .frame(height: 44)
            .background(isSelected ? Theme.primarySoft : Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct DiscussionPresetButton: View {
    let preset: DiscussionPreset
    let agentNames: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 8) {
                    Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textTertiary)
                    Text(preset.name)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    Spacer(minLength: 0)
                }
                Text(preset.purpose)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
                Text(agentNames)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, minHeight: 106, alignment: .topLeading)
            .padding(12)
            .background(isSelected ? Theme.primarySoft : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct DiscussionCustomPresetButton: View {
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            VStack(alignment: .leading, spacing: 8) {
                HStack(spacing: 8) {
                    Image(systemName: isSelected ? "checkmark.circle.fill" : "circle")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textTertiary)
                    Text("自定义角色")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    Spacer(minLength: 0)
                }
                Text("混搭系统 Agent 和手写角色，自由决定本次讨论成员。")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
                Text("可勾选已调教角色，也可新增自定义 prompt")
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(2)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, minHeight: 106, alignment: .topLeading)
            .padding(12)
            .background(isSelected ? Theme.primarySoft : Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
    }
}

private struct DiscussionModelChip: View {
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
                        .font(.system(size: 10, weight: .semibold))
                }
            }
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 10)
            .frame(height: 30)
            .background(isSelected ? Theme.primarySoft : Theme.panelBackground)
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

private struct DiscussionPillButton: View {
    let title: String
    let isSelected: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(isSelected ? .white : Theme.textSecondary)
                .padding(.horizontal, 12)
                .frame(height: 30)
                .background(isSelected ? Theme.primary : Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

private struct DiscussionPrimaryButton: View {
    let title: String
    let icon: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .semibold))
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

private struct DiscussionGhostButton: View {
    let title: String
    let icon: String
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 6) {
                Image(systemName: icon)
                    .font(.system(size: 11, weight: .medium))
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

private struct DiscussionIconButton: View {
    enum Style {
        case normal
        case danger
    }

    let icon: String
    let help: String
    var style: Style = .danger
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(foregroundColor)
                .frame(width: 32, height: 32)
                .background(backgroundColor)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(borderColor, lineWidth: Theme.hairline)
                }
        }
        .buttonStyle(.plain)
        .help(help)
    }

    private var foregroundColor: Color {
        switch style {
        case .normal:
            Theme.textSecondary
        case .danger:
            Theme.danger
        }
    }

    private var backgroundColor: Color {
        switch style {
        case .normal:
            Theme.hoverBackground
        case .danger:
            Theme.danger.opacity(0.08)
        }
    }

    private var borderColor: Color {
        switch style {
        case .normal:
            Theme.separator
        case .danger:
            Color.clear
        }
    }
}
