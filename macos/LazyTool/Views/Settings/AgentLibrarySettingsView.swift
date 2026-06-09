import SwiftUI
import AppKit
import UniformTypeIdentifiers

struct AgentLibrarySettingsView: View {
    let apiClient: APIClient

    @State private var agents: [AgentCatalogItem] = []
    @State private var selectedAgentID: String?
    @State private var draft = AgentDraft()
    @State private var mode: AgentLibraryMode = .list
    @State private var searchText = ""
    @State private var selectedFilter: AgentLibraryFilter = .all
    @State private var isLoading = false
    @State private var isSaving = false
    @State private var errorMessage: String?
    @State private var noticeMessage: String?
    @State private var pendingDelete: AgentCatalogItem?

    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            switch mode {
            case .list:
                listPage
            case .detail:
                if let selectedAgent {
                    detailPage(selectedAgent)
                } else {
                    listPage
                }
            case .create:
                editPage(title: "新增自定义 Agent", isCreate: true)
            case .edit:
                editPage(title: "编辑自定义 Agent", isCreate: false)
            }
        }
        .task {
            await loadAgents()
        }
        .confirmationDialog(
            "删除自定义 Agent？",
            isPresented: Binding(
                get: { pendingDelete != nil },
                set: { if !$0 { pendingDelete = nil } }
            ),
            presenting: pendingDelete
        ) { agent in
            Button("删除", role: .destructive) {
                Task { await delete(agent) }
            }
            Button("取消", role: .cancel) {
                pendingDelete = nil
            }
        } message: { agent in
            Text("将删除“\(agent.name)”。已有讨论记录不会受影响。")
        }
    }

    private var listPage: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .center, spacing: 12) {
                VStack(alignment: .leading, spacing: 3) {
                    Text("Agent 市场")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text("启用的 Agent 才会出现在讨论室；内置只读，自定义可编辑。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                AgentLibraryButton(title: "新增自定义", icon: "plus", style: .primary) {
                    startCreate()
                }
                AgentLibraryIconButton(icon: "arrow.clockwise", help: "刷新", isLoading: isLoading) {
                    Task { await loadAgents() }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

            statusMessages

            HStack(spacing: 10) {
                HStack(spacing: 7) {
                    Image(systemName: "magnifyingglass")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                    TextField("搜索名称、职责、能力", text: $searchText)
                        .textFieldStyle(.plain)
                        .font(.system(size: 12))
                }
                .padding(.horizontal, 12)
                .frame(height: 32)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }

                AgentLibraryFilterMenu(selection: $selectedFilter)
            }
            .padding(.horizontal, 14)

            if isLoading && agents.isEmpty {
                compactLoadingState
                    .padding(.horizontal, 14)
            } else if filteredAgents.isEmpty {
                AgentLibraryEmptyState(
                    title: agents.isEmpty ? "还没有 Agent" : "没有匹配的 Agent",
                    message: agents.isEmpty ? "刷新后会显示内置 Agent，也可以创建自定义 Agent。" : "调整搜索或筛选条件后再试。"
                )
                .padding(.horizontal, 14)
            } else {
                LazyVGrid(
                    columns: [GridItem(.adaptive(minimum: 260), spacing: 10, alignment: .top)],
                    alignment: .leading,
                    spacing: 10
                ) {
                    ForEach(filteredAgents) { agent in
                        AgentLibraryCard(
                            agent: agent,
                            isSelected: selectedAgentID == agent.id,
                            onOpen: { openDetail(agent) },
                            onToggle: { enabled in
                                Task { await setEnabled(agent, enabled: enabled) }
                            }
                        )
                    }
                }
                .padding(.horizontal, 14)
                .padding(.bottom, 14)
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

    private func detailPage(_ agent: AgentCatalogItem) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 12) {
                AgentLibraryIconButton(icon: "chevron.left", help: "返回") {
                    mode = .list
                }
                AgentAvatarView(
                    id: agent.id,
                    name: agent.name,
                    size: 36,
                    symbol: agent.avatarSymbol,
                    accentHex: agent.avatarAccent,
                    backgroundHex: agent.avatarBackground,
                    imageDataURL: agent.avatarImage
                )
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 8) {
                        Text(agent.name)
                            .font(.system(size: 15, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                        AgentSourceBadge(agent: agent)
                    }
                    Text(agent.role)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(2)
                }
                Spacer()
                Toggle("", isOn: Binding(
                    get: { agent.enabled },
                    set: { enabled in Task { await setEnabled(agent, enabled: enabled) } }
                ))
                .labelsHidden()
                .toggleStyle(.switch)
                if agent.editable {
                    AgentLibraryButton(title: "编辑", icon: "pencil", style: .secondary) {
                        draft = AgentDraft(agent: agent)
                        selectedAgentID = agent.id
                        mode = .edit
                    }
                    AgentLibraryButton(title: "删除", icon: "trash", style: .danger) {
                        pendingDelete = agent
                    }
                } else {
                    AgentLibraryButton(title: "复制自定义", icon: "doc.on.doc", style: .secondary) {
                        draft = AgentDraft(copying: agent)
                        mode = .create
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

            statusMessages

            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    AgentLibraryDetailGrid(agent: agent)

                    VStack(alignment: .leading, spacing: 8) {
                        Text("System Prompt")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.textTertiary)
                            .padding(.leading, 2)
                        ReadOnlyTextBlock(agent.systemPrompt)
                        Text("发言规则")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.textTertiary)
                            .padding(.leading, 2)
                        ReadOnlyTextBlock(agent.styleRules.isEmpty ? "未配置" : agent.styleRules.map { "- \($0)" }.joined(separator: "\n"))
                        Text("输出契约")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.textTertiary)
                            .padding(.leading, 2)
                        ReadOnlyTextBlock(agent.outputContract)
                    }
                }
                .padding(14)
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

    private func editPage(title: String, isCreate: Bool) -> some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 12) {
                AgentLibraryIconButton(icon: "chevron.left", help: "返回") {
                    cancelEditing()
                }
                VStack(alignment: .leading, spacing: 3) {
                    Text(title)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text("编辑自定义 Agent 的头像、职责、能力和 prompt。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                AgentLibraryButton(title: "取消", icon: nil, style: .secondary) {
                    cancelEditing()
                }
                AgentLibraryButton(title: isSaving ? "保存中" : "保存", icon: "checkmark", style: .primary) {
                    Task { await saveDraft(isCreate: isCreate) }
                }
                .disabled(!draft.canSave || isSaving)
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .overlay(alignment: .bottom) { Divider().padding(.leading, 14) }

            statusMessages

            ScrollView {
                VStack(alignment: .leading, spacing: 10) {
                    HStack(alignment: .center, spacing: 12) {
                        AgentAvatarView(
                            id: selectedAgentID ?? draft.name,
                            name: draft.name,
                            size: 46,
                            symbol: draft.avatarSymbol,
                            accentHex: draft.avatarAccent,
                            backgroundHex: draft.avatarBackground,
                            imageDataURL: draft.avatarImage
                        )
                        VStack(alignment: .leading, spacing: 8) {
                            HStack(spacing: 8) {
                                AgentLibraryButton(title: "上传头像", icon: "photo", style: .secondary) {
                                    selectAvatarImage()
                                }
                                AgentLibraryButton(title: "移除图片", icon: "xmark", style: .secondary) {
                                    draft.avatarImage = ""
                                }
                                .disabled(draft.avatarImage.isEmpty)
                            }
                            HStack(spacing: 10) {
                                AgentLibraryTextField(title: "图标", placeholder: "paperplane.fill", text: $draft.avatarSymbol, width: 130)
                                AgentLibraryTextField(title: "主色", placeholder: "#3370FF", text: $draft.avatarAccent, width: 110)
                                AgentLibraryTextField(title: "背景", placeholder: "#E8F0FF", text: $draft.avatarBackground, width: 110)
                            }
                        }
                    }

                    AgentLibraryTextField(title: "名称", placeholder: "发布协调员", text: $draft.name)
                    AgentLibraryTextField(title: "分类", placeholder: "core / specialist / execution / custom", text: $draft.category)
                    AgentLibraryTextField(title: "职责", placeholder: "这个 Agent 负责什么", text: $draft.role)
                    AgentLibraryTextField(title: "能力标签", placeholder: "release, rollback, coordination", text: $draft.capabilitiesText)
                    HStack(spacing: 10) {
                        AgentLibraryTextField(title: "默认 Provider", placeholder: "可为空", text: $draft.defaultProvider)
                        AgentLibraryTextField(title: "默认模型", placeholder: "可为空", text: $draft.defaultModel)
                    }
                    AgentLibraryTextArea(title: "System Prompt", placeholder: "描述 Agent 的工作方式、边界和判断标准", text: $draft.systemPrompt, minHeight: 118)
                    AgentLibraryTextArea(title: "发言规则", placeholder: "每行一条规则", text: $draft.styleRulesText, minHeight: 86)
                    AgentLibraryTextArea(title: "输出契约", placeholder: "描述期望输出结构", text: $draft.outputContract, minHeight: 96)
                }
                .padding(14)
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

    @ViewBuilder
    private var statusMessages: some View {
        if let errorMessage {
            AgentLibraryStatusMessage(text: errorMessage, color: Theme.danger, icon: "exclamationmark.triangle.fill")
        }
        if let noticeMessage {
            AgentLibraryStatusMessage(text: noticeMessage, color: Theme.success, icon: "checkmark.circle.fill")
        }
    }

    private var compactLoadingState: some View {
        HStack(spacing: 10) {
            ProgressView()
                .controlSize(.small)
            Text("加载 Agent 库")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(maxWidth: .infinity, minHeight: 60)
    }

    private var filteredAgents: [AgentCatalogItem] {
        let query = searchText.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return agents.filter { agent in
            selectedFilter.matches(agent) && matches(agent, query: query)
        }
    }

    private var selectedAgent: AgentCatalogItem? {
        guard let selectedAgentID else { return nil }
        return agents.first { $0.id == selectedAgentID }
    }

    private func matches(_ agent: AgentCatalogItem, query: String) -> Bool {
        guard !query.isEmpty else { return true }
        let haystack = ([agent.name, agent.role, agent.category, agent.systemPrompt, agent.outputContract] + agent.capabilities)
            .joined(separator: " ")
            .lowercased()
        return haystack.contains(query)
    }

    private func openDetail(_ agent: AgentCatalogItem) {
        selectedAgentID = agent.id
        mode = .detail
        noticeMessage = nil
        errorMessage = nil
    }

    private func startCreate() {
        draft = AgentDraft()
        selectedAgentID = nil
        errorMessage = nil
        noticeMessage = nil
        mode = .create
    }

    private func cancelEditing() {
        if selectedAgentID != nil {
            mode = .detail
        } else {
            mode = .list
        }
        errorMessage = nil
    }

    @MainActor
    private func loadAgents() async {
        isLoading = true
        errorMessage = nil
        defer { isLoading = false }
        do {
            agents = try await apiClient.fetchAgentCatalog()
            if let selectedAgentID, !agents.contains(where: { $0.id == selectedAgentID }) {
                self.selectedAgentID = nil
                mode = .list
            }
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    private func setEnabled(_ agent: AgentCatalogItem, enabled: Bool) async {
        do {
            let updated = try await apiClient.setAgentEnabled(id: agent.id, enabled: enabled)
            upsert(updated)
            noticeMessage = enabled ? "已启用 \(agent.name)" : "已停用 \(agent.name)"
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    private func saveDraft(isCreate: Bool) async {
        guard draft.canSave else { return }
        isSaving = true
        errorMessage = nil
        defer { isSaving = false }
        do {
            let saved: AgentCatalogItem
            if isCreate {
                saved = try await apiClient.createCustomAgent(draft.payload)
            } else if let selectedAgentID {
                saved = try await apiClient.updateCustomAgent(id: selectedAgentID, payload: draft.payload)
            } else {
                return
            }
            upsert(saved)
            selectedAgentID = saved.id
            mode = .detail
            noticeMessage = "已保存 \(saved.name)"
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    @MainActor
    private func delete(_ agent: AgentCatalogItem) async {
        pendingDelete = nil
        guard agent.editable else { return }
        do {
            try await apiClient.deleteCustomAgent(id: agent.id)
            agents.removeAll { $0.id == agent.id }
            selectedAgentID = nil
            mode = .list
            noticeMessage = "已删除 \(agent.name)"
        } catch {
            errorMessage = error.localizedDescription
        }
    }

    private func upsert(_ agent: AgentCatalogItem) {
        if let index = agents.firstIndex(where: { $0.id == agent.id }) {
            agents[index] = agent
        } else {
            agents.append(agent)
        }
    }

    private func selectAvatarImage() {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = false
        panel.canChooseDirectories = false
        panel.canChooseFiles = true
        panel.allowedContentTypes = [.png, .jpeg]
        guard panel.runModal() == .OK, let url = panel.url else { return }
        guard let image = NSImage(contentsOf: url),
              let dataURL = Self.avatarDataURL(from: image) else {
            errorMessage = "头像图片读取失败"
            return
        }
        draft.avatarImage = dataURL
        noticeMessage = "头像已载入"
    }

    private static func avatarDataURL(from image: NSImage) -> String? {
        let targetSize = NSSize(width: 256, height: 256)
        let resized = NSImage(size: targetSize)
        resized.lockFocus()
        NSGraphicsContext.current?.imageInterpolation = .high
        let source = centeredCropRect(imageSize: image.size)
        image.draw(in: NSRect(origin: .zero, size: targetSize), from: source, operation: .copy, fraction: 1)
        resized.unlockFocus()
        guard let tiff = resized.tiffRepresentation,
              let bitmap = NSBitmapImageRep(data: tiff),
              let png = bitmap.representation(using: .png, properties: [:]) else {
            return nil
        }
        return "data:image/png;base64,\(png.base64EncodedString())"
    }

    private static func centeredCropRect(imageSize: NSSize) -> NSRect {
        guard imageSize.width > 0, imageSize.height > 0 else {
            return NSRect(origin: .zero, size: imageSize)
        }
        let side = min(imageSize.width, imageSize.height)
        return NSRect(
            x: (imageSize.width - side) / 2,
            y: (imageSize.height - side) / 2,
            width: side,
            height: side
        )
    }
}

private enum AgentLibraryMode {
    case list
    case detail
    case create
    case edit
}

private enum AgentLibraryFilter: String, CaseIterable, Identifiable {
    case all = "全部"
    case enabled = "已启用"
    case disabled = "未启用"
    case system = "内置"
    case custom = "自定义"
    case core = "核心"
    case specialist = "专项"
    case execution = "执行"

    var id: String { rawValue }

    func matches(_ agent: AgentCatalogItem) -> Bool {
        switch self {
        case .all:
            return true
        case .enabled:
            return agent.enabled
        case .disabled:
            return !agent.enabled
        case .system:
            return agent.isSystem
        case .custom:
            return agent.isCustom
        case .core:
            return agent.category == "core"
        case .specialist:
            return agent.category == "specialist"
        case .execution:
            return agent.category == "execution"
        }
    }
}

private struct AgentDraft {
    var name = ""
    var category = "custom"
    var role = ""
    var capabilitiesText = ""
    var defaultProvider = ""
    var defaultModel = ""
    var systemPrompt = ""
    var styleRulesText = "先给结论，再给理由。"
    var outputContract = ""
    var avatarSymbol = "sparkles"
    var avatarAccent = "#3370FF"
    var avatarBackground = "#E8F0FF"
    var avatarImage = ""

    init() {}

    init(agent: AgentCatalogItem) {
        name = agent.name
        category = agent.category
        role = agent.role
        capabilitiesText = agent.capabilities.joined(separator: ", ")
        defaultProvider = agent.defaultProvider ?? ""
        defaultModel = agent.defaultModel ?? ""
        systemPrompt = agent.systemPrompt
        styleRulesText = agent.styleRules.joined(separator: "\n")
        outputContract = agent.outputContract
        avatarSymbol = agent.avatarSymbol ?? "sparkles"
        avatarAccent = agent.avatarAccent ?? "#3370FF"
        avatarBackground = agent.avatarBackground ?? "#E8F0FF"
        avatarImage = agent.avatarImage ?? ""
    }

    init(copying agent: AgentCatalogItem) {
        self.init(agent: agent)
        name = "\(agent.name) 副本"
        category = agent.category == "custom" ? "custom" : agent.category
    }

    var canSave: Bool {
        !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !role.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !systemPrompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !outputContract.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var payload: CustomAgentPayload {
        CustomAgentPayload(
            name: name,
            category: category,
            role: role,
            capabilities: splitList(capabilitiesText),
            defaultProvider: defaultProvider,
            defaultModel: defaultModel,
            systemPrompt: systemPrompt,
            styleRules: splitList(styleRulesText),
            outputContract: outputContract,
            availableIn: ["discussion"],
            avatarSymbol: avatarSymbol,
            avatarAccent: avatarAccent,
            avatarBackground: avatarBackground,
            avatarImage: avatarImage
        )
    }

    private func splitList(_ value: String) -> [String] {
        value
            .components(separatedBy: CharacterSet(charactersIn: ",\n"))
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }
}

private struct AgentLibraryCard: View {
    let agent: AgentCatalogItem
    let isSelected: Bool
    let onOpen: () -> Void
    let onToggle: (Bool) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(alignment: .top, spacing: 10) {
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
                    HStack(spacing: 6) {
                        Text(agent.name)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                            .lineLimit(1)
                        AgentSourceBadge(agent: agent)
                    }
                    Text(agent.role)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(2)
                }
                Spacer(minLength: 0)
                Toggle("", isOn: Binding(get: { agent.enabled }, set: onToggle))
                    .labelsHidden()
                    .toggleStyle(.switch)
            }

            if !agent.capabilities.isEmpty {
                HStack(spacing: 6) {
                    ForEach(agent.capabilities.prefix(3), id: \.self) { capability in
                        Text(capability)
                            .font(.system(size: 10, weight: .medium))
                            .foregroundStyle(Theme.textSecondary)
                            .padding(.horizontal, 7)
                            .frame(height: 22)
                            .background(Theme.hoverBackground)
                            .clipShape(Capsule())
                    }
                    Spacer(minLength: 0)
                }
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, minHeight: 112, alignment: .topLeading)
        .background(isSelected ? Theme.selectedBackground : Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
        }
        .contentShape(Rectangle())
        .onTapGesture(perform: onOpen)
    }
}

private struct AgentSourceBadge: View {
    let agent: AgentCatalogItem

    var body: some View {
        Text(agent.isSystem ? "内置" : "自定义")
            .font(.system(size: 10, weight: .semibold))
            .foregroundStyle(agent.isSystem ? Theme.textTertiary : Theme.success)
            .padding(.horizontal, 7)
            .frame(height: 20)
            .background(agent.isSystem ? Theme.hoverBackground : Theme.success.opacity(0.10))
            .clipShape(Capsule())
    }
}

private struct AgentLibraryDetailGrid: View {
    let agent: AgentCatalogItem

    var body: some View {
        LazyVGrid(columns: [GridItem(.adaptive(minimum: 210), spacing: 10)], alignment: .leading, spacing: 10) {
            AgentLibraryMetric(title: "分类", value: agent.category)
            AgentLibraryMetric(title: "状态", value: agent.enabled ? "已启用，讨论室可见" : "未启用，讨论室隐藏")
            AgentLibraryMetric(title: "默认 Provider", value: agent.defaultProvider ?? "跟随讨论配置")
            AgentLibraryMetric(title: "默认模型", value: agent.defaultModel ?? "跟随 Provider 默认")
        }
        if !agent.capabilities.isEmpty {
            VStack(alignment: .leading, spacing: 8) {
                Text("能力标签")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                    .padding(.leading, 2)
                FlowTags(values: agent.capabilities)
            }
        }
    }
}

private struct FlowTags: View {
    let values: [String]

    var body: some View {
        HStack(spacing: 6) {
            ForEach(values, id: \.self) { value in
                Text(value)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                    .padding(.horizontal, 8)
                    .frame(height: 24)
                    .background(Theme.hoverBackground)
                    .clipShape(Capsule())
            }
            Spacer(minLength: 0)
        }
    }
}

private struct AgentLibraryMetric: View {
    let title: String
    let value: String

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
            Text(value.isEmpty ? "未配置" : value)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }
}

private struct ReadOnlyTextBlock: View {
    let text: String

    init(_ text: String) {
        self.text = text
    }

    var body: some View {
        Text(text.isEmpty ? "未配置" : text)
            .font(.system(size: 12))
            .foregroundStyle(Theme.textSecondary)
            .textSelection(.enabled)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }
}

private struct AgentLibraryTextField: View {
    let title: String
    let placeholder: String
    @Binding var text: String
    var width: CGFloat?

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            TextField(placeholder, text: $text)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .padding(.horizontal, 12)
                .frame(width: width, height: 34)
                .frame(maxWidth: width == nil ? .infinity : nil)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
        }
        .frame(maxWidth: width == nil ? .infinity : nil, alignment: .leading)
    }
}

private struct AgentLibraryTextArea: View {
    let title: String
    let placeholder: String
    @Binding var text: String
    var minHeight: CGFloat

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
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
            .frame(minHeight: minHeight)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }
}

private struct AgentLibraryFilterMenu: View {
    @Binding var selection: AgentLibraryFilter

    var body: some View {
        Menu {
            ForEach(AgentLibraryFilter.allCases) { filter in
                Button(filter.rawValue) {
                    selection = filter
                }
            }
        } label: {
            HStack(spacing: 7) {
                Image(systemName: "line.3.horizontal.decrease.circle")
                    .font(.system(size: 12, weight: .medium))
                Text(selection.rawValue)
                    .font(.system(size: 12, weight: .medium))
            }
            .foregroundStyle(Theme.textSecondary)
            .padding(.horizontal, 12)
            .frame(height: 36)
            .background(Theme.raisedBackground)
            .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 9, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .menuStyle(.borderlessButton)
        .fixedSize()
    }
}

private struct AgentLibraryStatusMessage: View {
    let text: String
    let color: Color
    let icon: String

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
            Text(text)
                .font(.system(size: 12))
                .lineLimit(3)
            Spacer(minLength: 0)
        }
        .foregroundStyle(color)
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
    }
}

private struct AgentLibraryEmptyState: View {
    let title: String
    let message: String

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: "person.2.slash")
                .font(.system(size: 20, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
            Text(title)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text(message)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(maxWidth: .infinity, minHeight: 140)
    }
}

private enum AgentLibraryButtonStyle {
    case primary
    case secondary
    case danger
}

private struct AgentLibraryButton: View {
    let title: String
    let icon: String?
    let style: AgentLibraryButtonStyle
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
            .foregroundStyle(foreground)
            .padding(.horizontal, 12)
            .frame(height: 32)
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
        switch style {
        case .primary:
            .white
        case .secondary:
            Theme.textSecondary
        case .danger:
            Theme.danger
        }
    }

    private var background: Color {
        switch style {
        case .primary:
            Theme.primary
        case .secondary:
            Theme.hoverBackground
        case .danger:
            Theme.danger.opacity(0.08)
        }
    }

    private var border: Color {
        style == .primary ? Color.clear : Theme.separator
    }
}

private struct AgentLibraryIconButton: View {
    let icon: String
    let help: String
    var isLoading = false
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            ZStack {
                if isLoading {
                    ProgressView()
                        .controlSize(.small)
                } else {
                    Image(systemName: icon)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                }
            }
            .frame(width: 32, height: 32)
            .background(Theme.hoverBackground)
            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(help)
        .disabled(isLoading)
    }
}
