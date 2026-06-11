import SwiftUI
import AppKit

public struct InitializationView: View {
    @Bindable public var appState: AppState

    @State private var selectedPreset = ProviderPresetCatalog.defaultPreset
    @State private var providerName = ProviderPresetCatalog.defaultPreset.name
    @State private var apiKey = ""
    @State private var defaultModel = ProviderPresetCatalog.defaultModel(for: ProviderPresetCatalog.defaultPreset)
    @State private var baseURL = ProviderPresetCatalog.defaultPreset.baseURL
    @State private var providerProtocol = ProviderPresetCatalog.defaultPreset.protocol
    @State private var isSaving = false
    @State private var isProbingModels = false
    @State private var probedModels: [String] = []
    @State private var localError: String?
    @State private var notice: String?

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        ZStack(alignment: .top) {
            Theme.workspace.ignoresSafeArea()
            WindowDragRegion()
                .frame(maxWidth: .infinity)
                .frame(height: Theme.titlebarInsetHeight)
            trafficLights
            VStack(spacing: 18) {
                header
                content
            }
            .frame(width: 680)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
        .onAppear {
            applyPreset(selectedPreset)
        }
    }

    private var trafficLights: some View {
        HStack(spacing: 9) {
            OnboardingWindowButton(color: Color(hex: 0xFF5F57), action: closeWindow)
            OnboardingWindowButton(color: Color(hex: 0xFFBD2E), action: minimizeWindow)
            OnboardingWindowButton(color: Color(hex: 0x28C840), action: zoomWindow)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .padding(.top, 26)
        .padding(.leading, 30)
    }

    private var header: some View {
        VStack(spacing: 12) {
            ZStack(alignment: .bottomTrailing) {
                AppMarkView(size: 46)
                    .frame(width: 58, height: 58)
                    .background(Theme.panelBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 16, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                    .shadow(color: Color.black.opacity(0.05), radius: 14, x: 0, y: 8)

                Image(systemName: statusIcon)
                    .font(.system(size: 9, weight: .bold))
                    .foregroundStyle(.white)
                    .frame(width: 18, height: 18)
                    .background(statusColor)
                    .clipShape(Circle())
                    .overlay {
                        Circle()
                            .stroke(Theme.workspace, lineWidth: 2)
                    }
                    .offset(x: 2, y: 2)
            }
            VStack(spacing: 5) {
                Text("初始化 LazyTool")
                    .font(.system(size: 22, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(statusSubtitle)
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textTertiary)
                    .multilineTextAlignment(.center)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.top, 8)
    }

    @ViewBuilder
    private var content: some View {
        switch appState.initializationState {
        case .starting, .loadingWorkspace:
            loadingPanel
        case let .backendError(message):
            backendErrorPanel(message)
        case .needsAPIConfiguration:
            apiSetupPanel
        case .ready:
            loadingPanel
        }
    }

    private var loadingPanel: some View {
        VStack(spacing: 12) {
            ProgressView()
                .controlSize(.regular)
            Text(appState.initializationState == .loadingWorkspace ? "正在加载工作区" : "正在启动后端服务")
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textSecondary)
        }
        .frame(maxWidth: .infinity, minHeight: 160)
        .padding(18)
        .feishuPanel(cornerRadius: 14)
    }

    private func backendErrorPanel(_ message: String) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            statusMessage("后端服务启动失败：\(message)", color: Theme.danger, icon: "xmark.octagon.fill")
            Text("LazyTool 的设备、规则、讨论室和 Agent 会话都依赖本机后端。后端未运行时不会进入功能页面。")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
                .fixedSize(horizontal: false, vertical: true)
            HStack {
                Spacer()
                Button {
                    Task { await appState.retryBootstrap() }
                } label: {
                    Label("重试启动", systemImage: "arrow.clockwise")
                        .font(.system(size: 12, weight: .semibold))
                }
                .buttonStyle(.borderedProminent)
                .tint(Theme.primary)
            }
        }
        .padding(18)
        .feishuPanel(cornerRadius: 14)
    }

    private var apiSetupPanel: some View {
        VStack(alignment: .leading, spacing: 16) {
            statusMessage("需要先配置一个可用 API，配置完成后才会进入应用。", color: Theme.warning, icon: "key.fill")

            VStack(alignment: .leading, spacing: 10) {
                Text("Provider")
                    .font(Theme.sectionTitleFont())
                    .foregroundStyle(Theme.textPrimary)
                LazyVGrid(
                    columns: [GridItem(.adaptive(minimum: 96, maximum: 170), spacing: 8, alignment: .leading)],
                    alignment: .leading,
                    spacing: 8
                ) {
                    ForEach(ProviderPresetCatalog.all) { preset in
                        presetButton(preset)
                    }
                }
            }

            VStack(alignment: .leading, spacing: 12) {
                HStack(spacing: 10) {
                    setupTextField(title: "名称", text: $providerName, placeholder: "provider-id", width: 170)
                    setupTextField(title: "默认模型", text: $defaultModel, placeholder: "model-id")
                }
                setupSecureField(title: "API Key", text: $apiKey, placeholder: "粘贴 API Key")
                setupTextField(title: "请求地址", text: $baseURL, placeholder: "https://api.example.com/v1")
            }

            modelProbeBlock

            if let localError {
                statusMessage(localError, color: Theme.danger, icon: "exclamationmark.triangle.fill")
            }
            if let notice {
                statusMessage(notice, color: Theme.success, icon: "checkmark.circle.fill")
            }

            HStack {
                Text(protocolLabel(providerProtocol))
                    .font(Theme.metadataFont())
                    .foregroundStyle(Theme.textTertiary)
                Spacer()
                Button {
                    Task { await saveProvider() }
                } label: {
                    HStack(spacing: 7) {
                        if isSaving {
                            ProgressView()
                                .controlSize(.small)
                        } else {
                            Image(systemName: "checkmark")
                        }
                        Text(isSaving ? "保存中" : "保存并进入")
                    }
                    .font(.system(size: 12, weight: .semibold))
                }
                .buttonStyle(.borderedProminent)
                .tint(Theme.primary)
                .disabled(!canSave || isSaving)
            }
        }
        .padding(18)
        .feishuPanel(cornerRadius: 14)
    }

    private var modelProbeBlock: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                VStack(alignment: .leading, spacing: 3) {
                    Text("模型列表")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    Text("探测后可点击模型填入默认模型。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                OnboardingGhostButton(
                    title: isProbingModels ? "探测中" : "模型探针",
                    icon: "antenna.radiowaves.left.and.right"
                ) {
                    Task { await probeModels() }
                }
                .disabled(!canProbeModels || isProbingModels || isSaving)
            }

            if !probedModels.isEmpty {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 148), spacing: 8)], alignment: .leading, spacing: 8) {
                    ForEach(probedModels, id: \.self) { model in
                        OnboardingModelChoiceButton(
                            title: model,
                            isSelected: defaultModel == model
                        ) {
                            defaultModel = model
                            notice = nil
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

    private func presetButton(_ preset: ProviderPreset) -> some View {
        Button {
            selectedPreset = preset
            applyPreset(preset)
        } label: {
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
            .foregroundStyle(selectedPreset == preset ? Theme.primary : Theme.textSecondary)
            .padding(.horizontal, 10)
            .frame(height: 30)
            .background(selectedPreset == preset ? Theme.primarySoft : Theme.hoverBackground.opacity(0.68))
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(selectedPreset == preset ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .help(preset.baseURL.isEmpty ? "手动填写配置" : preset.baseURL)
    }

    private func setupTextField(title: String, text: Binding<String>, placeholder: String, width: CGFloat? = nil) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            TextField(placeholder, text: text)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .padding(.horizontal, 11)
                .frame(height: 34)
                .frame(width: width)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
        }
        .frame(maxWidth: width == nil ? .infinity : width, alignment: .leading)
    }

    private func setupSecureField(title: String, text: Binding<String>, placeholder: String) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
            SecureField(placeholder, text: text)
                .textFieldStyle(.plain)
                .font(.system(size: 12))
                .padding(.horizontal, 11)
                .frame(height: 34)
                .background(Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 9, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }
        }
    }

    private func statusMessage(_ message: String, color: Color, icon: String) -> some View {
        HStack(alignment: .top, spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 12, weight: .semibold))
                .padding(.top, 1)
            Text(message)
                .font(.system(size: 12))
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 0)
        }
        .foregroundStyle(color)
        .padding(11)
        .background(color.opacity(0.08))
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
    }

    private var canSave: Bool {
        !providerName.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !apiKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !defaultModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !baseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var canProbeModels: Bool {
        !apiKey.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !baseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !providerProtocol.isEmpty
    }

    @MainActor
    private func probeModels() async {
        guard canProbeModels else { return }
        isProbingModels = true
        localError = nil
        notice = nil
        defer { isProbingModels = false }

        let payload = ProviderModelProbePayload(
            apiKey: apiKey.trimmingCharacters(in: .whitespacesAndNewlines),
            baseURL: baseURL.trimmingCharacters(in: .whitespacesAndNewlines),
            protocol: providerProtocol
        )

        do {
            let models = try await appState.apiClient.probeModels(payload)
            let uniqueModels = ProviderModelSelection.uniqueModels(models)
            probedModels = uniqueModels
            notice = uniqueModels.isEmpty ? "未探测到模型，请手动输入模型 ID。" : "已探测到 \(uniqueModels.count) 个模型，请选择默认模型。"
        } catch {
            localError = error.localizedDescription
        }
    }

    @MainActor
    private func saveProvider() async {
        guard canSave else { return }
        isSaving = true
        localError = nil
        notice = nil
        defer { isSaving = false }

        let model = defaultModel.trimmingCharacters(in: .whitespacesAndNewlines)
        let payload = ProviderConfigPayload(
            name: providerName.trimmingCharacters(in: .whitespacesAndNewlines),
            apiKey: apiKey.trimmingCharacters(in: .whitespacesAndNewlines),
            baseURL: baseURL.trimmingCharacters(in: .whitespacesAndNewlines),
            defaultModel: model,
            protocol: providerProtocol,
            models: ProviderModelSelection.modelsForSave(defaultModel: model, probedModels: probedModels),
            setAsAgentDefault: true
        )

        do {
            _ = try await appState.apiClient.updateProvider(payload)
            notice = "API 已保存"
            try await appState.refreshInitializationGate()
        } catch {
            localError = error.localizedDescription
        }
    }

    private func applyPreset(_ preset: ProviderPreset) {
        providerName = preset.name
        defaultModel = ProviderPresetCatalog.defaultModel(for: preset)
        baseURL = preset.baseURL
        providerProtocol = preset.protocol
        probedModels = []
        localError = nil
        notice = nil
    }

    private var statusIcon: String {
        switch appState.initializationState {
        case .backendError: "xmark.octagon.fill"
        case .needsAPIConfiguration: "key.fill"
        case .ready: "checkmark.circle.fill"
        case .starting, .loadingWorkspace: "server.rack"
        }
    }

    private var statusColor: Color {
        switch appState.initializationState {
        case .backendError: Theme.danger
        case .needsAPIConfiguration: Theme.warning
        case .ready: Theme.success
        case .starting, .loadingWorkspace: Theme.primary
        }
    }

    private var statusSubtitle: String {
        switch appState.initializationState {
        case .backendError: "后端未运行，暂不能进入功能页面。"
        case .needsAPIConfiguration: "首次使用需要配置模型 API。"
        case .loadingWorkspace: "配置已就绪，正在载入应用数据。"
        case .ready: "准备就绪。"
        case .starting: "正在检查本机服务与配置。"
        }
    }

    private func protocolLabel(_ id: String) -> String {
        switch id {
        case "anthropic_messages": return "Anthropic Messages"
        case "gemini_generate_content": return "Gemini generateContent"
        case "openai_responses_api": return "OpenAI Responses API"
        default: return "OpenAI Chat Completions"
        }
    }

    private func closeWindow() {
        activeWindow?.performClose(nil)
    }

    private func minimizeWindow() {
        activeWindow?.miniaturize(nil)
    }

    private func zoomWindow() {
        activeWindow?.zoom(nil)
    }

    private var activeWindow: NSWindow? {
        NSApplication.shared.keyWindow
            ?? NSApplication.shared.mainWindow
            ?? NSApplication.shared.windows.first { $0.canBecomeMain }
    }
}

private struct OnboardingWindowButton: View {
    let color: Color
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Circle()
                .fill(color)
                .frame(width: 13, height: 13)
                .overlay {
                    Circle()
                        .stroke(Color.black.opacity(0.08), lineWidth: 0.5)
                }
        }
        .buttonStyle(.plain)
    }
}

private struct OnboardingModelChoiceButton: View {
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

private struct OnboardingGhostButton: View {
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
