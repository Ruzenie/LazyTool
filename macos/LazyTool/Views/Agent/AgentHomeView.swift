import AVKit
import SwiftUI
import UniformTypeIdentifiers

enum AgentInputBarLayout {
    static let minimumTextLines = 1
    static let maximumTextLines = 6
    static let verticalOffset: CGFloat = 14
}

public struct AgentHomeView: View {
    @Bindable public var appState: AppState
    @State private var selectedTab: AgentHomeResultTab = .answer
    @State private var requestedScroll: AgentMessageScrollRequest?
    @State private var activeQuestionID: UUID?
    @State private var messageViewportHeight: CGFloat = 0
    /// When set, the 来源/媒体 panel shows this assistant reply's sources instead
    /// of the latest one. nil = follow the most recent searched reply.
    @State private var focusedAssistantID: UUID?
    @FocusState private var isInputFocused: Bool
    /// Tracks the last target we scrolled to so we avoid redundant animations.
    @State private var lastScrolledTargetID: String?
    @State private var railHoveredID: UUID?
    @State private var railPanelHoveredID: UUID?
    @State private var railPanelHovering = false
    @State private var railHideTask: Task<Void, Never>?
    @State private var previewedMedia: SearchMediaResult?
    @State private var pendingMessageDeletion: AppAgentMessage?
    @State private var attachedImages: [String] = []

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        ZStack {
            VStack(spacing: 0) {
                header
                conversationArea
            }
            .padding(.trailing, Theme.contentPadding)
            .padding(.bottom, Theme.contentPadding)

            if shouldShowSearchResults {
                GeometryReader { geo in
                    let mode = AppAgentQuestionRailVisualState.displayMode(hoveredID: railHoveredID)
                    let overlayWidth = AgentQuestionRailOverlay.width(for: mode)
                    let padding = AgentQuestionRailOverlay.trailingPadding(for: mode)
                    let x = geo.size.width - padding - overlayWidth / 2
                    let y = geo.size.height / 2
                    AgentQuestionRailOverlay(
                        items: questionRailItems,
                        activeID: currentQuestionRailActiveID,
                        hoveredID: $railHoveredID,
                        panelHoveredID: $railPanelHoveredID,
                        onHoverBegin: { item in
                            railHideTask?.cancel()
                            railPanelHoveredID = nil
                            withAnimation(.easeOut(duration: 0.08)) {
                                railHoveredID = item.id
                            }
                        },
                        onHoverEnd: {
                            scheduleRailHide()
                        },
                        onPanelHoverChanged: { hovering in
                            railPanelHovering = hovering
                            if hovering {
                                railHideTask?.cancel()
                            } else {
                                scheduleRailHide()
                            }
                        },
                        onSelect: { item in
                            selectQuestionRailItem(item)
                            self.railHoveredID = nil
                            self.railPanelHoveredID = nil
                        }
                    )
                    .frame(width: overlayWidth)
                    .position(x: x, y: y)
                    .transition(.opacity)
                }
            }
        }
        .animation(.easeOut(duration: 0.14), value: previewedMedia?.id)
        .ltWindowOverlay(isPresented: mediaLightboxPresentation) {
            if let previewedMedia {
                AgentMediaLightbox(media: previewedMedia) {
                    withAnimation(.easeOut(duration: 0.14)) {
                        self.previewedMedia = nil
                    }
                }
                .transition(.opacity)
                .zIndex(10)
            }
        }
        .ltConfirmationDialog(
            pendingMessageDeleteConfirmation.title,
            isPresented: messageDeletionPresentation,
            message: pendingMessageDeleteConfirmation.message,
            actions: [
                LTDialogAction(pendingMessageDeleteConfirmation.destructiveTitle, role: .destructive) {
                    if let message = pendingMessageDeletion {
                        appState.agentVM.deleteMessage(message.id)
                    }
                    pendingMessageDeletion = nil
                }
            ]
        )
        .onAppear {
            isInputFocused = true
            Task {
                await appState.agentVM.loadConfig()
                await appState.agentVM.loadSearchConfig()
            }
        }
    }

    private func scheduleRailHide() {
        railHideTask?.cancel()
        railHideTask = Task {
            try? await Task.sleep(nanoseconds: 500_000_000)
            await MainActor.run {
                guard !railPanelHovering else { return }
                withAnimation(.easeOut(duration: 0.08)) {
                    railHoveredID = nil
                    railPanelHoveredID = nil
                }
            }
        }
    }

    private var messageDeletionPresentation: Binding<Bool> {
        Binding(
            get: { pendingMessageDeletion != nil },
            set: { isPresented in
                if !isPresented {
                    pendingMessageDeletion = nil
                }
            }
        )
    }

    private var pendingMessageDeleteConfirmation: AppAgentMessageDeleteConfirmation {
        AppAgentMessageDeleteConfirmation(role: pendingMessageDeletion?.role ?? .user)
    }

    private var mediaLightboxPresentation: Binding<Bool> {
        Binding(
            get: { previewedMedia != nil },
            set: { isPresented in
                if !isPresented {
                    previewedMedia = nil
                }
            }
        )
    }

    private var header: some View {
        ZStack {
            HStack(spacing: 10) {
                AppMarkView(size: 26)
                    .frame(width: 32, height: 32)
                    .background(Theme.primarySoft)
                    .clipShape(RoundedRectangle(cornerRadius: 9, style: .continuous))
                VStack(alignment: .leading, spacing: 2) {
                    Text("应用驱动 AI")
                        .font(.system(size: 18, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Text(providerStatus)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
                StatusPill("Agent", color: Theme.primary, icon: "command")
                if appState.agentVM.isSending {
                    ProgressView()
                        .controlSize(.small)
                }
            }

            if shouldShowSearchResults {
                AgentResultTabs(selectedTab: $selectedTab)
            }
        }
        .padding(.horizontal, 4)
        .padding(.top, 2)
        .padding(.bottom, 16)
    }

    private var conversationArea: some View {
        HStack(spacing: 0) {
            ZStack(alignment: .bottom) {
                tabContent
                    .padding(.bottom, 112)
                inputBar
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)

        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .onChange(of: shouldShowSearchResults) { _, visible in
            if !visible {
                selectedTab = .answer
                activeQuestionID = nil
                focusedAssistantID = nil
                railHoveredID = nil
                railPanelHoveredID = nil
            }
        }
    }

    @ViewBuilder
    private var tabContent: some View {
        switch selectedTab {
        case .answer:
            messageList
        case .sources:
            sourcesContent
        case .images:
            mediaContent(kind: .image)
        case .videos:
            mediaContent(kind: .video)
        }
    }

    private func openMediaPreview(_ media: SearchMediaResult) {
        withAnimation(.easeOut(duration: 0.14)) {
            previewedMedia = media
        }
    }

    private var messageList: some View {
        let turnIDs = messageTurnIDs
        return ScrollViewReader { proxy in
            ScrollView {
                LazyVStack(spacing: 10) {
                    if appState.agentVM.messages.isEmpty {
                        emptyState
                    }
                    ForEach(appState.agentVM.messages) { message in
                        AgentMessageBubble(
                            message: message,
                            citationSources: message.citationSources,
                            searchChoices: message.searchChoices,
                            researchState: message.researchRunID.flatMap { appState.agentVM.researchProcesses[$0] },
                            showsActionsByDefault: message.id == latestAssistantMessageID && message.role == .assistant,
                            decision: { action in
                                appState.agentVM.actionDecision(messageID: message.id, action: action)
                            },
                            automationState: { action in
                                appState.agentVM.automationState(messageID: message.id, action: action)
                            },
                            onConfirmKill: confirmKillProcess,
                            onConfirmDiscussion: confirmStartDiscussion,
                            onEditWorkflowDraft: editWorkflowDraft,
                            onCancelAction: { action in
                                appState.agentVM.setActionDecision(.cancelled, messageID: message.id, action: action)
                            },
                            onPrepareAutomation: { messageID, action in
                                Task {
                                    await appState.prepareAutomationPreview(messageID: messageID, action: action)
                                }
                            },
                            onExecuteAutomation: { messageID, action, remember in
                                Task {
                                    await appState.executeAutomation(
                                        messageID: messageID,
                                        action: action,
                                        rememberForLowRisk: remember
                                    )
                                }
                            },
                            onDeleteMessage: { messageID in
                                pendingMessageDeletion = appState.agentVM.messages.first { $0.id == messageID }
                            },
                            onRethinkMessage: { messageID in
                                Task {
                                    _ = await appState.agentVM.rethinkAssistantMessage(messageID)
                                }
                            },
                            onSupplementWithResearch: { messageID in
                                Task {
                                    _ = await appState.agentVM.supplementAssistantMessageWithResearch(messageID)
                                }
                            },
                            onSelectSearchChoice: { choice in
                                Task {
                                    await appState.agentVM.selectSearchChoice(choice)
                                }
                            },
                            onToggleResearch: { runID in
                                appState.agentVM.toggleResearchProcess(runID)
                            },
                            onToggleResearchDebug: { runID in
                                appState.agentVM.toggleResearchDebugPanel(runID)
                            },
                            onSelectResearchEvidence: { runID, evidenceID in
                                appState.agentVM.selectResearchEvidence(evidenceID, runID: runID)
                            },
                            onCancelResearch: { runID in
                                Task {
                                    await appState.agentVM.cancelResearchProcess(runID)
                                }
                            },
                            onRetryResearch: { runID in
                                Task {
                                    await appState.agentVM.retryResearchProcess(runID)
                                }
                            },
                            onShowSources: { messageID in
                                focusedAssistantID = messageID
                                selectedTab = .sources
                            },
                            onOpenMediaPreview: openMediaPreview
                        )
                            .id(message.id)
                            .background(
                                AgentMessageTurnPositionReader(
                                    messageID: message.id,
                                    turnID: turnIDs[message.id]
                                )
                            )
                    }
                    if isAwaitingAssistantResponse {
                        AgentThinkingBubble(progress: appState.agentVM.activeSearchProgress)
                            .id(AgentThinkingBubble.viewID)
                    }
                }
                .frame(maxWidth: 820)
                .padding(.horizontal, Theme.contentPadding)
                .padding(.top, Theme.contentPadding)
                .padding(.bottom, Theme.contentPadding)
                .frame(maxWidth: .infinity)
            }
            .coordinateSpace(name: AgentMessageScrollCoordinateSpace.name)
            .background(AgentMessageViewportReader())
            .scrollIndicators(.hidden)
            .onChange(of: appState.agentVM.messages.count) { _, _ in
                // A new turn arrived — let the panel follow the latest reply again.
                focusedAssistantID = nil
                activeQuestionID = latestQuestionID
                scrollToLatest(proxy)
            }
            .onChange(of: appState.agentVM.isSending) { _, _ in
                scrollToLatest(proxy)
            }
            .onChange(of: requestedScroll) { _, request in
                guard let request else { return }
                scrollToRequest(request, proxy: proxy)
            }
            .onAppear {
                if let requestedScroll {
                    scrollToRequest(requestedScroll, proxy: proxy)
                }
            }
            .onPreferenceChange(AgentMessageViewportHeightPreferenceKey.self) { height in
                messageViewportHeight = height
            }
            .onPreferenceChange(AgentMessageTurnPositionPreferenceKey.self) { positions in
                updateActiveQuestion(from: positions)
            }
        }
    }

    private var sourcesContent: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    Text("来源")
                        .font(.system(size: 18, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Spacer()
                    Text("\(activeCitationSources.count)")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                }

                if activeCitationSources.isEmpty {
                    AgentEmptyResultView(icon: "doc.text.magnifyingglass", title: "暂无来源")
                        .frame(maxWidth: .infinity, minHeight: 260)
                } else {
                    LazyVGrid(
                        columns: [GridItem(.adaptive(minimum: 200), spacing: 9)],
                        spacing: 9
                    ) {
                        ForEach(Array(activeCitationSources.enumerated()), id: \.element.id) { index, source in
                            AgentSourceCard(index: index + 1, source: source)
                        }
                    }
                }
            }
            .frame(maxWidth: 820)
            .padding(.horizontal, Theme.contentPadding)
            .padding(.top, Theme.contentPadding)
            .padding(.bottom, Theme.contentPadding)
            .frame(maxWidth: .infinity)
        }
        .scrollIndicators(.hidden)
    }

    private func mediaContent(kind: SearchMediaKind) -> some View {
        let media = activeSearchMedia.filter { $0.kind == kind && AppAgentMediaRenderer.isRenderable($0) }
        return ScrollView {
            VStack(alignment: .leading, spacing: 14) {
                HStack {
                    Text(kind == .image ? "图片" : "视频")
                        .font(.system(size: 18, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                    Spacer()
                    Text("\(media.count)")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                }

                if media.isEmpty {
                    AgentEmptyResultView(icon: kind == .image ? "photo" : "play.rectangle", title: kind == .image ? "暂无图片" : "暂无视频")
                        .frame(maxWidth: .infinity, minHeight: 260)
                } else {
                    LazyVGrid(
                        columns: [GridItem(.adaptive(minimum: 220), spacing: 12)],
                        spacing: 12
                    ) {
                        ForEach(media) { item in
                            AgentMediaCard(media: item, onOpenPreview: openMediaPreview)
                        }
                    }
                }
            }
            .frame(maxWidth: 820)
            .padding(.horizontal, Theme.contentPadding)
            .padding(.top, Theme.contentPadding)
            .padding(.bottom, Theme.contentPadding)
            .frame(maxWidth: .infinity)
        }
        .scrollIndicators(.hidden)
    }

    private var emptyState: some View {
        VStack(spacing: 14) {
            AppMarkView(size: 42)
                .frame(width: 52, height: 52)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            Text("交给 LazyTool")
                .font(.system(size: 22, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
        }
        .frame(maxWidth: .infinity, minHeight: 360)
    }

    private var inputBar: some View {
        VStack(alignment: .leading, spacing: 8) {
            if !attachedImages.isEmpty {
                attachedImagesBar
            }

            HStack(alignment: .center, spacing: 8) {
                Button {
                    pickImages()
                } label: {
                    Image(systemName: "plus")
                        .font(.system(size: 16, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                        .frame(width: 32, height: 32)
                        .background(Theme.hoverBackground.opacity(0.6))
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                }
                .buttonStyle(.plain)
                .help("添加图片")

                TextField("让 LazyTool 做什么", text: draftBinding, axis: .vertical)
                    .textFieldStyle(.plain)
                    .focused($isInputFocused)
                    .font(.system(size: 14))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(AgentInputBarLayout.minimumTextLines...AgentInputBarLayout.maximumTextLines)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 12)
                    .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
                    .onSubmit { send() }

                Button(action: inputButtonAction) {
                    Image(systemName: isInputBusy ? "stop.fill" : "paperplane.fill")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(isInputBusy ? .white : Theme.textPrimary)
                        .frame(width: 44, height: 44)
                        .background(inputButtonBackground)
                        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .buttonStyle(.plain)
                .disabled(!isInputBusy && !canSend)
                .help(isInputBusy ? "中止回复" : "发送")
            }
            .padding(.all, 10)
            .frame(maxWidth: .infinity)
            .background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 24, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
            .shadow(color: Theme.shadowColor(0.08), radius: 24, x: 0, y: 12)

            inputControlBar
        }
        .frame(maxWidth: 820)
        .padding(.horizontal, Theme.contentPadding)
        .padding(.bottom, 8)
        .offset(y: AgentInputBarLayout.verticalOffset)
        .frame(maxWidth: .infinity)
    }

    private var attachedImagesBar: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 10) {
                ForEach(Array(attachedImages.enumerated()), id: \.offset) { index, dataURL in
                    ZStack(alignment: .topTrailing) {
                        Group {
                            if let image = thumbnailImage(from: dataURL) {
                                Image(nsImage: image)
                                    .resizable()
                                    .aspectRatio(contentMode: .fill)
                            } else {
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .fill(Theme.hoverBackground)
                                    .overlay(
                                        Image(systemName: "photo")
                                            .font(.system(size: 14))
                                            .foregroundStyle(Theme.textTertiary)
                                    )
                            }
                        }
                        .frame(width: 48, height: 48)
                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                        Button {
                            attachedImages.remove(at: index)
                        } label: {
                            Image(systemName: "xmark")
                                .font(.system(size: 7, weight: .bold))
                                .foregroundStyle(Theme.textPrimary)
                                .frame(width: 14, height: 14)
                                .background(Circle().fill(Theme.panelBackground))
                                .overlay(
                                    Circle()
                                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                                )
                        }
                        .buttonStyle(.plain)
                        .offset(x: 4, y: -4)
                    }
                }
            }
            .padding(.horizontal, 2)
            .padding(.vertical, 2)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func pickImages() {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = true
        panel.canChooseFiles = true
        panel.canChooseDirectories = false
        panel.allowedContentTypes = [UTType.image, UTType.png, UTType.jpeg]
        panel.begin { result in
            guard result == .OK else { return }
            var dataURLs: [String] = []
            for url in panel.urls {
                guard let data = try? Data(contentsOf: url) else { continue }
                let ext = url.pathExtension.lowercased()
                let mime: String
                switch ext {
                case "jpg", "jpeg": mime = "image/jpeg"
                case "gif": mime = "image/gif"
                case "webp": mime = "image/webp"
                default: mime = "image/png"
                }
                let base64 = data.base64EncodedString()
                dataURLs.append("data:\(mime);base64,\(base64)")
            }
            attachedImages.append(contentsOf: dataURLs)
        }
    }

    private var inputControlBar: some View {
        HStack(spacing: 8) {
            searchModeToggle
            networkResearchButton
            Spacer(minLength: 0)
        }
        .frame(maxWidth: .infinity)
    }

    private var searchModeToggle: some View {
        Button {
            Task {
                await appState.agentVM.setDeepSearchEnabled(!appState.agentVM.searchConfig.deepSearchEnabled)
            }
        } label: {
            HStack(spacing: 6) {
                Image(systemName: "sparkle.magnifyingglass")
                    .font(.system(size: 13, weight: .semibold))
                Text("深度检索")
                    .font(.system(size: 12, weight: .medium))
            }
            .foregroundStyle(appState.agentVM.searchConfig.deepSearchEnabled ? .white : Theme.textTertiary)
            .padding(.horizontal, 12)
            .frame(height: 30)
            .background(appState.agentVM.searchConfig.deepSearchEnabled ? Theme.primary : Theme.panelBackground)
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(appState.agentVM.searchConfig.deepSearchEnabled ? Theme.primary.opacity(0.35) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .disabled(appState.agentVM.isLoadingSearchConfig || appState.agentVM.isSavingSearchConfig)
        .help(appState.agentVM.searchConfig.deepSearchEnabled ? "深度检索已开启：深入文件正文内容" : "深度检索已关闭：仅匹配文件路径与名称")
    }

    private var networkResearchButton: some View {
        Button {
            appState.agentVM.isNetworkSearchEnabled.toggle()
        } label: {
            HStack(spacing: 6) {
                Image(systemName: "globe")
                    .font(.system(size: 13, weight: .semibold))
                Text("联网搜索")
                    .font(.system(size: 12, weight: .medium))
            }
            .foregroundStyle(appState.agentVM.isNetworkSearchEnabled ? .white : Theme.textTertiary)
            .padding(.horizontal, 12)
            .frame(height: 30)
            .background(appState.agentVM.isNetworkSearchEnabled ? Theme.primary : Theme.panelBackground)
            .clipShape(Capsule())
            .overlay {
                Capsule()
                    .stroke(appState.agentVM.isNetworkSearchEnabled ? Theme.primary.opacity(0.35) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
        .buttonStyle(.plain)
        .disabled(appState.agentVM.isSending)
        .help(appState.agentVM.isNetworkSearchEnabled ? "联网搜索已开启：下一条消息将联网检索" : "联网搜索：开启后下一条消息走联网通道")
    }

    private var canSend: Bool {
        let hasText = !appState.agentVM.selectedDraftText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        return (hasText || !attachedImages.isEmpty) && !isInputBusy
    }

    private var isInputBusy: Bool {
        appState.agentVM.isSending || appState.agentVM.activeCancellableResearchRunID != nil
    }

    private var inputButtonBackground: Color {
        if isInputBusy {
            return Theme.danger
        }
        return canSend ? Theme.hoverBackground : Theme.textTertiary.opacity(0.25)
    }

    private var draftBinding: Binding<String> {
        Binding(
            get: { appState.agentVM.selectedDraftText },
            set: { appState.agentVM.updateSelectedDraft($0) }
        )
    }

    private var isAwaitingAssistantResponse: Bool {
        AppAgentThinkingIndicator.shouldShow(
            activeSearchProgress: appState.agentVM.activeSearchProgress,
            isSending: appState.agentVM.isSending,
            lastMessageRole: appState.agentVM.messages.last?.role
        )
    }

    private var shouldShowSearchResults: Bool {
        AppAgentSearchResult.shouldShowNavigation(
            searchPerformed: activeSearchMessage?.searchPerformed ?? appState.agentVM.lastSearchPerformed,
            sources: activeCitationSources,
            media: activeSearchMedia
        )
    }

    private var providerStatus: String {
        if let provider = appState.agentVM.lastProvider {
            return "由 \(provider) 驱动"
        }
        if let config = appState.agentVM.config, config.ready {
            return "\(config.provider) / \(config.model)"
        }
        return "应用知识与本地动作"
    }

    private var questionMessageIDs: [UUID] {
        appState.agentVM.messages.filter { $0.role == .user }.map(\.id)
    }

    /// One rail dot per user turn, carrying a short preview of the question and
    /// enough text to identify the sent prompt on hover.
    private var questionRailItems: [AgentQuestionRailItem] {
        let messages = appState.agentVM.messages
        var items: [AgentQuestionRailItem] = []
        for message in messages where message.role == .user {
            items.append(
                AgentQuestionRailItem(
                    id: message.id,
                    preview: AgentQuestionRailItem.preview(from: message.content)
                )
            )
        }
        return items
    }

    private var latestQuestionID: UUID? {
        questionMessageIDs.last
    }

    private var currentQuestionRailActiveID: UUID? {
        if let activeQuestionID,
           questionRailItems.contains(where: { $0.id == activeQuestionID }) {
            return activeQuestionID
        }
        return latestQuestionID
    }

    private var messageTurnIDs: [UUID: UUID] {
        var result: [UUID: UUID] = [:]
        var currentQuestionID: UUID?
        for message in appState.agentVM.messages {
            if message.role == .user {
                currentQuestionID = message.id
            }
            if let currentQuestionID {
                result[message.id] = currentQuestionID
            }
        }
        return result
    }

    private var latestAssistantMessageID: UUID? {
        appState.agentVM.messages.last(where: { $0.role == .assistant })?.id
    }

    private var latestSupplementableAssistantMessageID: UUID? {
        appState.agentVM.messages.last(where: {
            $0.role == .assistant && $0.kind != .researchProcess
        })?.id
    }

    private var activeSearchMessage: AppAgentMessage? {
        if let focusedAssistantID,
           let focused = appState.agentVM.messages.first(where: {
               $0.id == focusedAssistantID && $0.role == .assistant && ($0.searchPerformed || !$0.searchMedia.isEmpty)
           }) {
            return focused
        }
        return appState.agentVM.messages.last { $0.role == .assistant && ($0.searchPerformed || !$0.searchMedia.isEmpty) }
    }

    private var activeCitationSources: [AppAgentCitationSource] {
        if let message = activeSearchMessage {
            return message.citationSources
        }
        return appState.agentVM.citationSources
    }

    private var activeSearchMedia: [SearchMediaResult] {
        if let message = activeSearchMessage {
            return message.searchMedia
        }
        return appState.agentVM.searchMedia
    }

    private func scrollToLatest(_ proxy: ScrollViewProxy) {
        let targetID: String?
        if isAwaitingAssistantResponse {
            targetID = AgentThinkingBubble.viewID
        } else {
            targetID = appState.agentVM.messages.last?.id.uuidString
        }
        guard let targetID, targetID != lastScrolledTargetID else { return }
        lastScrolledTargetID = targetID
        withAnimation(.easeOut(duration: 0.18)) {
            if isAwaitingAssistantResponse {
                proxy.scrollTo(AgentThinkingBubble.viewID, anchor: .bottom)
            } else if let lastID = appState.agentVM.messages.last?.id {
                proxy.scrollTo(lastID, anchor: .bottom)
            }
        }
    }

    private func scrollToRequest(_ request: AgentMessageScrollRequest, proxy: ScrollViewProxy) {
        lastScrolledTargetID = nil
        withAnimation(.easeOut(duration: 0.18)) {
            proxy.scrollTo(request.targetID, anchor: .center)
        }
        requestedScroll = nil
    }

    private func selectQuestionRailItem(_ item: AgentQuestionRailItem) {
        selectedTab = .answer
        activeQuestionID = item.id
        focusedAssistantID = searchedAssistantID(after: item.id)
        requestedScroll = AgentMessageScrollRequest(targetID: item.id)
    }

    private func updateActiveQuestion(from positions: [AgentMessageTurnPosition]) {
        guard selectedTab == .answer,
              shouldShowSearchResults,
              !positions.isEmpty else { return }

        let validQuestionIDs = Set(questionMessageIDs)
        let viewportHeight = max(messageViewportHeight, 1)
        let positionsInKnownTurns = positions.filter { validQuestionIDs.contains($0.turnID) }
        let visiblePositions = positionsInKnownTurns.filter {
            $0.maxY >= 0 && $0.minY <= viewportHeight
        }
        let candidates = visiblePositions.isEmpty ? positionsInKnownTurns : visiblePositions
        guard let best = candidates.min(by: { left, right in
            abs(left.midY - scrollReferenceY(viewportHeight: viewportHeight)) <
                abs(right.midY - scrollReferenceY(viewportHeight: viewportHeight))
        }) else { return }

        guard activeQuestionID != best.turnID else { return }
        activeQuestionID = best.turnID
        focusedAssistantID = searchedAssistantID(after: best.turnID)
    }

    private func scrollReferenceY(viewportHeight: CGFloat) -> CGFloat {
        min(max(viewportHeight * 0.34, 96), max(viewportHeight - 60, 96))
    }

    private func searchedAssistantID(after questionID: UUID) -> UUID? {
        let messages = appState.agentVM.messages
        guard let index = messages.firstIndex(where: { $0.id == questionID }) else {
            return nil
        }
        let nextIndex = messages.index(after: index)
        guard nextIndex < messages.endIndex else {
            return nil
        }
        let turnEnd = messages[nextIndex...].firstIndex(where: { $0.role == .user }) ?? messages.endIndex
        return messages[nextIndex..<turnEnd].first(where: {
            $0.role == .assistant && ($0.searchPerformed || !$0.searchMedia.isEmpty)
        })?.id
    }

    private func send() {
        let text = appState.agentVM.selectedDraftText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard (!text.isEmpty || !attachedImages.isEmpty), !appState.agentVM.isSending else { return }

        let imagesToSend = attachedImages
        attachedImages = []
        appState.agentVM.updateSelectedDraft("")

        appState.agentVM.runCancellableResponseTask {
            let response: AppAgentResponse?
            if appState.agentVM.isNetworkSearchEnabled {
                response = await appState.agentVM.sendResearch(text, images: imagesToSend)
            } else {
                response = await appState.agentVM.send(text, images: imagesToSend)
            }
            if let response {
                appState.applyAgentActions(
                    response.actions.filter {
                        !$0.needsUserConfirmation && $0.type != "automation_request"
                    }
                )
            }
        }
    }

    private func inputButtonAction() {
        if let runID = appState.agentVM.activeCancellableResearchRunID {
            Task {
                await appState.agentVM.cancelResearchProcess(runID)
            }
        } else if appState.agentVM.isSending {
            appState.agentVM.cancelCurrentResponse()
        } else {
            send()
        }
    }

    private func startNetworkResearch() {
        let text = appState.agentVM.selectedDraftText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !appState.agentVM.isSending else { return }
        Task {
            let response: AppAgentResponse?
            if !text.isEmpty {
                response = await appState.agentVM.sendResearch(text)
            } else if let messageID = latestSupplementableAssistantMessageID {
                response = await appState.agentVM.supplementAssistantMessageWithResearch(messageID)
            } else {
                response = nil
            }
            if let response {
                appState.applyAgentActions(
                    response.actions.filter {
                        !$0.needsUserConfirmation && $0.type != "automation_request"
                    }
                )
            }
        }
    }

    private func confirmKillProcess(messageID: UUID, action: AppAgentAction) {
        appState.agentVM.setActionDecision(.confirmed, messageID: messageID, action: action)
        guard let automationAction = action.processKillAutomationRequest else { return }
        _ = appState.agentVM.appendAction(automationAction, toMessageID: messageID)
        Task {
            await appState.prepareAutomationPreview(messageID: messageID, action: automationAction)
        }
    }

    private func confirmStartDiscussion(messageID: UUID, action: AppAgentAction) {
        Task {
            await appState.confirmStartDiscussion(messageID: messageID, action: action)
        }
    }

    private func editWorkflowDraft(messageID: UUID, action: AppAgentAction) {
        appState.applyAgentActions([action])
        appState.agentVM.setActionDecision(.confirmed, messageID: messageID, action: action)
    }
}

private enum AgentHomeResultTab: String, CaseIterable, Identifiable {
    case answer = "回答"
    case sources = "来源"
    case images = "图片"
    case videos = "视频"

    var id: String { rawValue }
}

private struct AgentMessageScrollRequest: Equatable {
    let id = UUID()
    let targetID: UUID
}

private struct AgentResultTabs: View {
    @Binding var selectedTab: AgentHomeResultTab

    var body: some View {
        HStack(spacing: 4) {
            ForEach(AgentHomeResultTab.allCases) { tab in
                Button {
                    selectedTab = tab
                } label: {
                    Text(tab.rawValue)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(selectedTab == tab ? Theme.primary : Theme.textSecondary)
                        .frame(minWidth: 58)
                        .frame(height: 34)
                        .background(selectedTab == tab ? Theme.primarySoft.opacity(0.9) : Color.clear)
                        .clipShape(Capsule())
                        .overlay {
                            if selectedTab == tab {
                                Capsule()
                                    .stroke(Theme.primary.opacity(0.16), lineWidth: Theme.hairline)
                            }
                        }
                }
                .buttonStyle(.plain)
            }
        }
        .padding(4)
        .background(Theme.panelBackground)
        .clipShape(Capsule())
        .overlay {
            Capsule()
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .shadow(color: Theme.shadowColor(0.04), radius: 12, x: 0, y: 6)
    }
}

private struct AgentQuestionRailItem: Identifiable, Equatable {
    let id: UUID
    let preview: String

    /// Trims a question down to a short, single-line hover preview.
    static func preview(from content: String) -> String {
        let collapsed = content
            .replacingOccurrences(of: "\n", with: " ")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        let limit = 40
        if collapsed.count > limit {
            return String(collapsed.prefix(limit)) + "…"
        }
        return collapsed
    }
}

private enum AgentMessageScrollCoordinateSpace {
    static let name = "agent-message-scroll-space"
}

private struct AgentMessageTurnPosition: Equatable {
    let messageID: UUID
    let turnID: UUID
    let minY: CGFloat
    let maxY: CGFloat

    var midY: CGFloat {
        (minY + maxY) / 2
    }
}

private struct AgentMessageTurnPositionPreferenceKey: PreferenceKey {
    static var defaultValue: [AgentMessageTurnPosition] = []

    static func reduce(value: inout [AgentMessageTurnPosition], nextValue: () -> [AgentMessageTurnPosition]) {
        value.append(contentsOf: nextValue())
    }
}

private struct AgentMessageViewportHeightPreferenceKey: PreferenceKey {
    static var defaultValue: CGFloat = 0

    static func reduce(value: inout CGFloat, nextValue: () -> CGFloat) {
        value = nextValue()
    }
}

private struct AgentMessageTurnPositionReader: View {
    let messageID: UUID
    let turnID: UUID?

    var body: some View {
        GeometryReader { proxy in
            Color.clear.preference(
                key: AgentMessageTurnPositionPreferenceKey.self,
                value: position(from: proxy)
            )
        }
    }

    private func position(from proxy: GeometryProxy) -> [AgentMessageTurnPosition] {
        guard let turnID else { return [] }
        let frame = proxy.frame(in: .named(AgentMessageScrollCoordinateSpace.name))
        return [
            AgentMessageTurnPosition(
                messageID: messageID,
                turnID: turnID,
                minY: frame.minY,
                maxY: frame.maxY
            )
        ]
    }
}

private struct AgentMessageViewportReader: View {
    var body: some View {
        GeometryReader { proxy in
            Color.clear.preference(
                key: AgentMessageViewportHeightPreferenceKey.self,
                value: proxy.size.height
            )
        }
    }
}

private struct AgentQuestionRailOverlay: View {
    static let railWidth = AppAgentQuestionRailLayout.railWidth

    let items: [AgentQuestionRailItem]
    let activeID: UUID?
    @Binding var hoveredID: UUID?
    @Binding var panelHoveredID: UUID?
    let onHoverBegin: (AgentQuestionRailItem) -> Void
    let onHoverEnd: () -> Void
    let onPanelHoverChanged: (Bool) -> Void
    let onSelect: (AgentQuestionRailItem) -> Void

    static func width(for mode: AppAgentQuestionRailVisualState.DisplayMode) -> CGFloat {
        AppAgentQuestionRailLayout.width(for: mode)
    }

    static func trailingPadding(for mode: AppAgentQuestionRailVisualState.DisplayMode) -> CGFloat {
        AppAgentQuestionRailLayout.trailingPadding(for: mode)
    }

    var body: some View {
        switch AppAgentQuestionRailVisualState.displayMode(hoveredID: hoveredID) {
        case .rail:
            AgentQuestionRailMarkerColumn(
                items: items,
                activeID: activeID,
                hoveredID: $hoveredID,
                onHoverBegin: onHoverBegin,
                onHoverEnd: onHoverEnd,
                onSelect: onSelect
            )
        case .panel:
            if let hoveredID {
                AgentQuestionRailHoverPanel(
                    items: items,
                    activeID: activeID,
                    hoveredID: hoveredID,
                    panelHoveredID: $panelHoveredID,
                    onSelect: onSelect
                )
                .onHover(perform: onPanelHoverChanged)
            }
        }
    }
}

private struct AgentQuestionRailMarkerColumn: View {
    let items: [AgentQuestionRailItem]
    let activeID: UUID?
    @Binding var hoveredID: UUID?
    let onHoverBegin: (AgentQuestionRailItem) -> Void
    let onHoverEnd: () -> Void
    let onSelect: (AgentQuestionRailItem) -> Void

    var body: some View {
        let highlightedID = AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: hoveredID,
            panelHoveredID: nil
        )

        VStack(spacing: 19) {
            ForEach(items) { item in
                let isHighlighted = item.id == highlightedID
                let isHovering = item.id == hoveredID
                Button {
                    onSelect(item)
                } label: {
                    AgentQuestionRailMarker(
                        isHighlighted: isHighlighted,
                        isHovering: isHovering
                    )
                }
                .buttonStyle(.plain)
                .onHover { hovering in
                    if hovering {
                        onHoverBegin(item)
                    } else {
                        onHoverEnd()
                    }
                }
            }
        }
        .frame(maxHeight: .infinity)
        .frame(width: AgentQuestionRailOverlay.railWidth)
        .background(Color.clear)
    }
}

private struct AgentQuestionRailMarker: View {
    let isHighlighted: Bool
    let isHovering: Bool

    var body: some View {
        ZStack {
            Capsule()
                .fill(isHighlighted ? Theme.primary : Theme.textTertiary.opacity(isHovering ? 0.62 : 0.34))
                .frame(width: isHighlighted ? 12 : 8, height: 3)
        }
        .frame(width: 34, height: 22)
        .contentShape(Rectangle())
    }
}

private struct AgentQuestionRailHoverPanel: View {
    static let panelWidth = AppAgentQuestionRailLayout.panelWidth

    let items: [AgentQuestionRailItem]
    let activeID: UUID?
    let hoveredID: UUID
    @Binding var panelHoveredID: UUID?
    let onSelect: (AgentQuestionRailItem) -> Void

    var body: some View {
        let highlightedID = AppAgentQuestionRailVisualState.highlightedID(
            activeID: activeID,
            railHoveredID: hoveredID,
            panelHoveredID: panelHoveredID,
            mode: .panel
        )

        VStack(alignment: .leading, spacing: 0) {
            ForEach(items) { item in
                let isHighlighted = item.id == highlightedID

                HStack(spacing: 12) {
                    Text(item.preview.isEmpty ? "跳转到这轮问答" : item.preview)
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(isHighlighted ? Theme.primary : Theme.textSecondary.opacity(0.78))
                        .lineLimit(1)
                        .truncationMode(.tail)
                        .frame(maxWidth: .infinity, alignment: .leading)

                    Capsule()
                        .fill(isHighlighted ? Theme.primary : Theme.primary.opacity(0.22))
                        .frame(width: isHighlighted ? 12 : 8, height: 3)
                        .frame(width: AppAgentQuestionRailLayout.markerLaneWidth)
                }
                .padding(.leading, 12)
                .padding(.trailing, AppAgentQuestionRailLayout.panelRowTrailingPadding)
                .padding(.vertical, 8)
                .contentShape(Rectangle())
                .onTapGesture {
                    onSelect(item)
                }
                .onHover { hovering in
                    panelHoveredID = hovering ? item.id : nil
                    if hovering {
                        NSCursor.pointingHand.push()
                    } else {
                        NSCursor.pop()
                    }
                }
            }
        }
        .padding(.leading, 14)
        .padding(.trailing, AppAgentQuestionRailLayout.panelOuterTrailingPadding)
        .padding(.vertical, 12)
        .frame(width: Self.panelWidth)
        .background(Theme.primarySoft.opacity(0.32))
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(Theme.primary.opacity(0.18), lineWidth: Theme.hairline)
        )
        .shadow(color: Theme.primary.opacity(0.12), radius: 24, x: 0, y: 12)
        .shadow(color: Theme.shadow, radius: 18, x: 0, y: 10)
    }
}

private struct AgentInlineSource: Identifiable {
    let index: Int
    let source: AppAgentCitationSource

    var id: String { source.id }
}

private struct AgentInlineSourceList: View {
    let sources: [AppAgentCitationSource]
    let onShowAll: () -> Void

    private var visibleSources: [AgentInlineSource] {
        Array(sources.prefix(3).enumerated()).map {
            AgentInlineSource(index: $0.offset + 1, source: $0.element)
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Image(systemName: "doc.text.magnifyingglass")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 16, height: 16)
                Text("来源")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text("\(sources.count)")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundStyle(Theme.primary)
                    .padding(.horizontal, 6)
                    .padding(.vertical, 2)
                    .background(Theme.primarySoft)
                    .clipShape(Capsule())
                Spacer(minLength: 8)
                Button(action: onShowAll) {
                    Image(systemName: "sidebar.right")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                        .frame(width: 22, height: 22)
                }
                .buttonStyle(.plain)
                .help("查看完整来源")
            }

            VStack(alignment: .leading, spacing: 5) {
                ForEach(visibleSources) { item in
                    AgentInlineSourceRow(index: item.index, source: item.source)
                }
            }

            if sources.count > visibleSources.count {
                Button(action: onShowAll) {
                    HStack(spacing: 5) {
                        Text("还有 \(sources.count - visibleSources.count) 条")
                            .font(.system(size: 10, weight: .medium))
                        Image(systemName: "arrow.right")
                            .font(.system(size: 9, weight: .semibold))
                    }
                    .foregroundStyle(Theme.primary)
                }
                .buttonStyle(.plain)
                .help("查看完整来源")
            }
        }
        .padding(.top, 2)
    }
}

private struct AgentInlineSourceRow: View {
    let index: Int
    let source: AppAgentCitationSource

    @State private var isHovering = false

    private var openableURL: URL? {
        guard let uri = source.uri?.trimmingCharacters(in: .whitespacesAndNewlines),
              !uri.isEmpty,
              let url = URL(string: uri),
              let scheme = url.scheme?.lowercased(),
              ["file", "http", "https"].contains(scheme) else {
            return nil
        }
        return url
    }

    var body: some View {
        HStack(alignment: .top, spacing: 7) {
            Text("\(index)")
                .font(.system(size: 9, weight: .bold))
                .foregroundStyle(Theme.primary)
                .frame(width: 18, height: 18)
                .background(Theme.primarySoft)
                .clipShape(Capsule())

            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: 5) {
                    Text(source.title)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    if openableURL != nil {
                        Image(systemName: "arrow.up.right.square")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(isHovering ? Theme.primary : Theme.textTertiary)
                    }
                }
                if !source.detail.isEmpty {
                    Text(source.detail)
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                if !source.snippet.isEmpty {
                    Text(source.snippet)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 5)
        .padding(.vertical, 5)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(isHovering && openableURL != nil ? Theme.hoverBackground : Color.clear)
        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        .contentShape(Rectangle())
        .onHover { isHovering = $0 }
        .onTapGesture {
            if let openableURL {
                NSWorkspace.shared.open(openableURL)
            }
        }
        .help(openableURL != nil ? "打开来源" : source.snippet)
    }
}

private struct AgentSourceCard: View {
    let index: Int
    let source: AppAgentCitationSource

    @State private var isHovering = false

    /// A source is openable when its URI resolves to a file:// or http(s) URL.
    private var openableURL: URL? {
        guard let uri = source.uri?.trimmingCharacters(in: .whitespacesAndNewlines),
              !uri.isEmpty,
              let url = URL(string: uri),
              let scheme = url.scheme?.lowercased(),
              ["file", "http", "https"].contains(scheme) else {
            return nil
        }
        return url
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 6) {
                Text("\(index)")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 20, height: 20)
                    .background(Theme.primarySoft)
                    .clipShape(Capsule())
                Spacer()
                if openableURL != nil {
                    Image(systemName: "arrow.up.right.square")
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(isHovering ? Theme.primary : Theme.textTertiary)
                }
            }
            Text(source.title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
            if !source.detail.isEmpty {
                Text(source.detail)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
            }
            Text(source.snippet)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textSecondary)
                .lineLimit(2)
        }
        .padding(11)
        .frame(maxWidth: .infinity, minHeight: 92, alignment: .topLeading)
        .background(isHovering && openableURL != nil ? Theme.hoverBackground : Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(isHovering && openableURL != nil ? Theme.primary.opacity(0.4) : Theme.separator, lineWidth: Theme.hairline)
        }
        .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .onHover { isHovering = $0 }
        .onTapGesture {
            if let url = openableURL {
                NSWorkspace.shared.open(url)
            }
        }
        .help(openableURL != nil ? "点击打开来源" : source.snippet)
    }
}

private struct AgentSearchChoiceList: View {
    let choices: [SearchChoice]
    let onSelect: (SearchChoice) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(choices) { choice in
                Button {
                    onSelect(choice)
                } label: {
                    HStack(alignment: .top, spacing: 10) {
                        Image(systemName: choice.kind == "folder" ? "folder" : "doc.text")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.primary)
                            .frame(width: 28, height: 28)
                            .background(Theme.primarySoft)
                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                        VStack(alignment: .leading, spacing: 4) {
                            Text(choice.relativePath ?? choice.title)
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundStyle(Theme.textPrimary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                            Text(choiceDetail(choice))
                                .font(.system(size: 10, weight: .medium))
                                .foregroundStyle(Theme.textTertiary)
                                .lineLimit(1)
                                .truncationMode(.middle)
                            Text(choice.snippet)
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.textSecondary)
                                .lineLimit(2)
                        }
                        Spacer(minLength: 6)
                        Image(systemName: "chevron.right")
                            .font(.system(size: 10, weight: .bold))
                            .foregroundStyle(Theme.textTertiary)
                            .padding(.top, 8)
                    }
                    .padding(9)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                }
                .buttonStyle(.plain)
                .help("限定到这个位置继续搜索")
            }
        }
        .padding(.top, 2)
    }

    private func choiceDetail(_ choice: SearchChoice) -> String {
        [choice.sourceTitle, choice.parentPath].compactMap { value in
            guard let value, !value.isEmpty else { return nil }
            return value
        }.joined(separator: " / ")
    }
}

private struct AgentMediaPreview: View {
    let media: SearchMediaResult
    let contentMode: ContentMode
    let onOpenPreview: (SearchMediaResult) -> Void

    var body: some View {
        ZStack(alignment: .topTrailing) {
            preview
                .contentShape(Rectangle())
                .onTapGesture(count: 2) {
                    onOpenPreview(media)
                }

            Button {
                onOpenPreview(media)
            } label: {
                Image(systemName: "arrow.up.left.and.arrow.down.right")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .frame(width: 28, height: 28)
                    .background(Theme.panelBackground.opacity(0.94))
                    .clipShape(Circle())
                    .overlay {
                        Circle()
                            .stroke(Theme.separator, lineWidth: Theme.hairline)
                    }
                    .shadow(color: Theme.shadowColor(0.12), radius: 8, x: 0, y: 4)
            }
            .buttonStyle(.plain)
            .padding(8)
            .help("放大预览")

            AgentMediaDownloadButton(media: media)
                .padding(.top, 8)
                .padding(.trailing, 44)
        }
    }

    @ViewBuilder
    private var preview: some View {
        switch media.kind {
        case .image:
            if AppAgentMediaRenderer.hasEmbeddedData(media.base64Data) {
                AgentEmbeddedImage(media: media, contentMode: contentMode)
            } else if let url = AppAgentMediaRenderer.url(from: media) {
                AgentRemoteImage(url: url, contentMode: contentMode)
            } else {
                AgentMediaFallback(icon: "photo")
            }
        case .video:
            if let url = AppAgentMediaRenderer.url(from: media) {
                AgentVideoPlayer(url: url)
                    .background(Color.black)
            } else {
                AgentMediaFallback(icon: "video")
            }
        }
    }
}

private struct AgentEmbeddedImage: View {
    let media: SearchMediaResult
    let contentMode: ContentMode

    @State private var image: NSImage?
    @State private var failed = false

    var body: some View {
        Group {
            if let image {
                Image(nsImage: image)
                    .resizable()
                    .aspectRatio(contentMode: contentMode)
            } else if failed, let url = AppAgentMediaRenderer.url(from: media) {
                AgentRemoteImage(url: url, contentMode: contentMode)
            } else if failed {
                AgentMediaFallback(icon: "photo")
            } else {
                AgentMediaLoadingView(icon: "photo")
            }
        }
        .task(id: AppAgentMediaRenderer.renderIdentifier(for: media)) {
            if let cached = AppAgentMediaRenderer.cachedImage(from: media) {
                image = cached
                failed = false
                return
            }
            failed = false
            image = await AppAgentMediaRenderer.loadImage(from: media)
            failed = image == nil
        }
    }
}

private struct AgentRemoteImage: View {
    let url: URL
    let contentMode: ContentMode

    var body: some View {
        AsyncImage(url: url) { phase in
            switch phase {
            case let .success(image):
                image.resizable().aspectRatio(contentMode: contentMode)
            case .failure:
                AgentMediaFallback(icon: "photo")
            case .empty:
                AgentMediaLoadingView(icon: "photo")
            @unknown default:
                AgentMediaFallback(icon: "photo")
            }
        }
    }
}

private struct AgentVideoPlayer: View {
    let url: URL
    @State private var player: AVPlayer

    init(url: URL) {
        self.url = url
        _player = State(initialValue: AVPlayer(url: url))
    }

    var body: some View {
        VideoPlayer(player: player)
            .onDisappear {
                player.pause()
            }
    }
}

private struct AgentMediaDownloadButton: View {
    let media: SearchMediaResult

    @State private var isSaving = false
    @State private var didSave = false
    @State private var errorMessage: String?

    var body: some View {
        Button(action: startSave) {
            Group {
                if isSaving {
                    ProgressView()
                        .controlSize(.small)
                } else {
                    Image(systemName: didSave ? "checkmark" : "arrow.down.to.line")
                        .font(.system(size: 12, weight: .semibold))
                }
            }
            .foregroundStyle(didSave ? Theme.success : Theme.textPrimary)
            .frame(width: 28, height: 28)
            .background(Theme.panelBackground.opacity(0.94))
            .clipShape(Circle())
            .overlay {
                Circle()
                    .stroke(didSave ? Theme.success.opacity(0.28) : Theme.separator, lineWidth: Theme.hairline)
            }
            .shadow(color: Theme.shadowColor(0.12), radius: 8, x: 0, y: 4)
        }
        .buttonStyle(.plain)
        .disabled(isSaving || !AppAgentMediaDownload.canDownload(media))
        .help(errorMessage ?? "下载到本地")
    }

    private func startSave() {
        guard !isSaving,
              let destination = chooseDestination() else {
            return
        }
        isSaving = true
        didSave = false
        errorMessage = nil
        Task {
            do {
                try await AppAgentMediaDownload.save(media, to: destination)
                await MainActor.run {
                    isSaving = false
                    didSave = true
                }
                try? await Task.sleep(nanoseconds: 1_200_000_000)
                await MainActor.run {
                    didSave = false
                }
            } catch {
                await MainActor.run {
                    isSaving = false
                    errorMessage = error.localizedDescription
                }
            }
        }
    }

    private func chooseDestination() -> URL? {
        LTFilePanel.saveDestination(
            title: "保存媒体",
            suggestedFilename: AppAgentMediaDownload.suggestedFilename(for: media)
        )
    }
}

private struct AgentMediaLoadingView: View {
    let icon: String

    var body: some View {
        ZStack {
            Image(systemName: icon)
                .font(.system(size: 28, weight: .semibold))
                .foregroundStyle(Theme.textTertiary.opacity(0.55))

            ProgressView()
                .controlSize(.small)
                .frame(width: 30, height: 30)
                .background(Theme.panelBackground.opacity(0.86))
                .clipShape(Circle())
                .offset(x: 28, y: 22)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

private struct AgentMediaFallback: View {
    let icon: String

    var body: some View {
        Image(systemName: icon)
            .font(.system(size: 24, weight: .semibold))
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

private struct AgentInlineMediaGallery: View {
    let media: [SearchMediaResult]
    let onOpenPreview: (SearchMediaResult) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            ForEach(media) { item in
                AgentInlineMediaTile(media: item, onOpenPreview: onOpenPreview)
            }
        }
        .frame(maxWidth: 430, alignment: .leading)
        .padding(.top, 2)
    }
}

private struct AgentInlineMediaTile: View {
    let media: SearchMediaResult
    let onOpenPreview: (SearchMediaResult) -> Void

    var body: some View {
        AgentMediaPreview(media: media, contentMode: .fit, onOpenPreview: onOpenPreview)
            .frame(maxWidth: 430)
            .aspectRatio(aspectRatio, contentMode: .fit)
            .background(Theme.hoverBackground)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
    }

    private var aspectRatio: CGFloat {
        if let width = media.width, let height = media.height, width > 0, height > 0 {
            return CGFloat(width) / CGFloat(height)
        }
        return media.kind == .image ? 1 : 16 / 9
    }
}

private struct AgentMediaCard: View {
    let media: SearchMediaResult
    let onOpenPreview: (SearchMediaResult) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            preview
                .frame(maxWidth: .infinity)
                .aspectRatio(16 / 10, contentMode: .fit)
                .background(Theme.hoverBackground)
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .stroke(Theme.separator, lineWidth: Theme.hairline)
                }

            Text(media.title.isEmpty ? media.kind.rawValue : media.title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(1)

            if let citationID = media.citationID, !citationID.isEmpty {
                Text("[\(citationID)]")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .lineLimit(1)
            }

            if let captureLabel {
                StatusPill(captureLabel, color: captureColor, icon: captureIcon)
                    .help(captureHelp)
            }
        }
        .padding(10)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    @ViewBuilder
    private var preview: some View {
        AgentMediaPreview(media: media, contentMode: .fill, onOpenPreview: onOpenPreview)
    }

    private var captureLabel: String? {
        switch media.captureStatus {
        case "stored":
            return "已入资产库"
        case "failed":
            return "入库失败"
        case "skipped":
            return "未入库"
        default:
            return media.assetID == nil ? nil : "已入资产库"
        }
    }

    private var captureColor: Color {
        switch media.captureStatus {
        case "stored":
            return Theme.success
        case "failed":
            return Theme.danger
        default:
            return Theme.textTertiary
        }
    }

    private var captureIcon: String {
        switch media.captureStatus {
        case "stored":
            return "tray.and.arrow.down.fill"
        case "failed":
            return "exclamationmark.triangle.fill"
        default:
            return "tray"
        }
    }

    private var captureHelp: String {
        if let assetID = media.assetID, !assetID.isEmpty {
            return "资产 ID: \(assetID)"
        }
        if let error = media.captureError, !error.isEmpty {
            return error
        }
        return "未保存到资产库"
    }
}

private struct AgentMediaLightbox: View {
    let media: SearchMediaResult
    let onClose: () -> Void

    var body: some View {
        GeometryReader { geo in
            let maxContentWidth = max(320, geo.size.width - 96)
            let maxContentHeight = max(240, geo.size.height - 128)

            ZStack {
                Color.black.opacity(0.72)
                    .onTapGesture {
                        onClose()
                    }

                VStack(spacing: 12) {
                    HStack(spacing: 10) {
                        Image(systemName: media.kind == .image ? "photo" : "play.rectangle")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(.white.opacity(0.78))

                        Text(media.title.isEmpty ? (media.kind == .image ? "图片预览" : "视频预览") : media.title)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(.white)
                            .lineLimit(1)

                        Spacer()

                        AgentMediaDownloadButton(media: media)

                        Button(action: onClose) {
                            Image(systemName: "xmark")
                                .font(.system(size: 12, weight: .bold))
                                .foregroundStyle(.white)
                                .frame(width: 30, height: 30)
                                .background(Color.white.opacity(0.14))
                                .clipShape(Circle())
                                .overlay {
                                    Circle()
                                        .stroke(Color.white.opacity(0.16), lineWidth: Theme.hairline)
                                }
                        }
                        .buttonStyle(.plain)
                        .help("关闭")
                    }
                    .frame(maxWidth: maxContentWidth)

                    lightboxContent
                        .frame(maxWidth: maxContentWidth, maxHeight: maxContentHeight)
                        .background(Color.black.opacity(0.38))
                        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                        .overlay {
                            RoundedRectangle(cornerRadius: 14, style: .continuous)
                                .stroke(Color.white.opacity(0.12), lineWidth: Theme.hairline)
                        }
                        .shadow(color: Color.black.opacity(0.32), radius: 24, x: 0, y: 18)
                }
                .padding(24)
            }
        }
    }

    @ViewBuilder
    private var lightboxContent: some View {
        switch media.kind {
        case .image:
            if AppAgentMediaRenderer.hasEmbeddedData(media.base64Data) {
                AgentEmbeddedImage(media: media, contentMode: .fit)
            } else if let url = AppAgentMediaRenderer.url(from: media) {
                AgentRemoteImage(url: url, contentMode: .fit)
            } else {
                AgentMediaFallback(icon: "photo")
                    .frame(minWidth: 320, minHeight: 240)
            }
        case .video:
            if let url = AppAgentMediaRenderer.url(from: media) {
                AgentVideoPlayer(url: url)
                    .aspectRatio(aspectRatio, contentMode: .fit)
                    .background(Color.black)
            } else {
                AgentMediaFallback(icon: "video")
                    .frame(minWidth: 320, minHeight: 240)
            }
        }
    }

    private var aspectRatio: CGFloat {
        if let width = media.width, let height = media.height, width > 0, height > 0 {
            return CGFloat(width) / CGFloat(height)
        }
        return media.kind == .image ? 1 : 16 / 9
    }
}

private struct AgentEmptyResultView: View {
    let icon: String
    let title: String

    var body: some View {
        VStack(spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 24, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 48, height: 48)
                .background(Theme.hoverBackground)
                .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            Text(title)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textSecondary)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

private struct AgentThinkingBubble: View {
    static let viewID = "agent-thinking-indicator"

    let progress: AppAgentSearchProgress?

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            VStack(alignment: .leading, spacing: 8) {
                if let progress {
                    ForEach(progress.steps) { step in
                        HStack(spacing: 8) {
                            stepIcon(for: step.phase)
                            Text(step.title)
                                .font(.system(size: 12, weight: .medium))
                                .foregroundStyle(Theme.textSecondary)
                        }
                    }
                } else {
                    HStack(spacing: 8) {
                        ProgressView()
                            .controlSize(.small)
                            .frame(width: 14, height: 14)
                        Text("正在思考...")
                            .font(.system(size: 13, weight: .medium))
                            .foregroundStyle(Theme.textSecondary)
                    }
                }
            }
            .padding(.horizontal, 14)
            .padding(.vertical, 10)
            .background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }

            Spacer(minLength: 80)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .transition(.opacity.combined(with: .move(edge: .bottom)))
    }

    private func stepIcon(for phase: AppAgentSearchPhase) -> some View {
        Group {
            switch phase {
            case .querying:
                Image(systemName: "magnifyingglass")
            case .searching:
                Image(systemName: "doc.text.magnifyingglass")
            case .filtering:
                Image(systemName: "line.3.horizontal.decrease.circle")
            case .thinking:
                ProgressView()
                    .controlSize(.small)
            }
        }
        .font(.system(size: 10, weight: .semibold))
        .foregroundStyle(Theme.textTertiary)
        .frame(width: 28, height: 16)
    }
}

private struct ThinkingDots: View {
    @State private var activeIndex = 0

    var body: some View {
        HStack(spacing: 5) {
            ForEach(0..<3, id: \.self) { index in
                Circle()
                    .fill(Theme.primary)
                    .frame(width: 5, height: 5)
                    .scaleEffect(index == activeIndex ? 1.2 : 0.92)
                    .offset(y: index == activeIndex ? -2 : 0)
                    .opacity(index == activeIndex ? 1.0 : 0.42)
                    .animation(.easeOut(duration: 0.28), value: activeIndex)
            }
        }
        .frame(width: 28, height: 12)
        .task {
            while !Task.isCancelled {
                try? await Task.sleep(for: .milliseconds(330))
                activeIndex = (activeIndex + 1) % 3
            }
        }
    }
}

/// A text view with a scanning shimmer — a bright beam sweeps left-to-right
/// across the text like a spotlight. Uses a single repeating `withAnimation`
/// instead of `TimelineView` so the view body is not re-evaluated on every
/// frame.
private struct WaveHighlightText: View {
    let text: String
    let font: Font
    let baseColor: Color
    @State private var phase: Double = -0.2

    var body: some View {
        Text(text)
            .font(font)
            .foregroundStyle(
                LinearGradient(
                    colors: [baseColor.opacity(0.5), Theme.primary, baseColor.opacity(0.5)],
                    startPoint: UnitPoint(x: phase - 0.1, y: 0.5),
                    endPoint: UnitPoint(x: phase + 0.1, y: 0.5)
                )
            )
            .onAppear {
                withAnimation(.linear(duration: 2.0).repeatForever(autoreverses: false)) {
                    phase = 1.2
                }
            }
    }
}

/// A small rotating globe icon used to signal active network research.
private struct SpinningGlobe: View {
    @State private var rotation = 0.0

    var body: some View {
        Image(systemName: "globe")
            .font(.system(size: 12, weight: .semibold))
            .foregroundStyle(Theme.primary)
            .rotationEffect(.degrees(rotation))
            .onAppear {
                withAnimation(.linear(duration: 2.5).repeatForever(autoreverses: false)) {
                    rotation = 360
                }
            }
    }
}

private struct AgentMessageBubble: View {
    let message: AppAgentMessage
    let citationSources: [AppAgentCitationSource]
    let searchChoices: [SearchChoice]
    let researchState: AppAgentResearchProcessState?
    let showsActionsByDefault: Bool
    let decision: (AppAgentAction) -> AppAgentActionDecision
    let automationState: (AppAgentAction) -> AppAgentAutomationState?
    let onConfirmKill: (UUID, AppAgentAction) -> Void
    let onConfirmDiscussion: (UUID, AppAgentAction) -> Void
    let onEditWorkflowDraft: (UUID, AppAgentAction) -> Void
    let onCancelAction: (AppAgentAction) -> Void
    let onPrepareAutomation: (UUID, AppAgentAction) -> Void
    let onExecuteAutomation: (UUID, AppAgentAction, Bool) -> Void
    let onDeleteMessage: (UUID) -> Void
    let onRethinkMessage: (UUID) -> Void
    let onSupplementWithResearch: (UUID) -> Void
    let onSelectSearchChoice: (SearchChoice) -> Void
    let onToggleResearch: (String) -> Void
    let onToggleResearchDebug: (String) -> Void
    let onSelectResearchEvidence: (String, String?) -> Void
    let onCancelResearch: (String) -> Void
    let onRetryResearch: (String) -> Void
    let onShowSources: (UUID) -> Void
    let onOpenMediaPreview: (SearchMediaResult) -> Void

    @State private var isHovering = false
    @State private var actionFeedback: AppAgentMessageActionFeedback?

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            if message.role == .user {
                Spacer(minLength: 80)
            }
            VStack(alignment: message.role == .user ? .trailing : .leading, spacing: 5) {
                bubbleContent
                if shouldShowMessageActions {
                    AgentMessageActionBar(
                        role: message.role,
                        feedback: actionFeedback,
                        onCopy: copyMessage,
                        onRethink: { onRethinkMessage(message.id) },
                        onSupplementWithResearch: message.role == .assistant
                            ? { onSupplementWithResearch(message.id) }
                            : nil,
                        onDelete: { onDeleteMessage(message.id) }
                    )
                    .transition(.opacity.combined(with: .move(edge: .top)))
                }
            }
            .frame(maxWidth: 620, alignment: message.role == .user ? .trailing : .leading)
            .onHover { hovering in
                withAnimation(.easeOut(duration: 0.12)) {
                    isHovering = hovering
                }
            }
            if message.role == .assistant {
                Spacer(minLength: 80)
            }
        }
        .frame(maxWidth: .infinity, alignment: message.role == .user ? .trailing : .leading)
    }

    private var shouldShowMessageActions: Bool {
        guard message.kind != .researchProcess else { return false }
        return showsActionsByDefault || isHovering
    }

    private var bubbleContent: some View {
        VStack(alignment: .leading, spacing: 8) {
            if message.role == .assistant {
                VStack(alignment: .leading, spacing: 10) {
                    if message.kind == .researchProcess {
                        if let researchState {
                            ResearchRunCard(
                                state: researchState,
                                onToggle: { onToggleResearch(researchState.runID) },
                                onToggleDebug: { onToggleResearchDebug(researchState.runID) },
                                onSelectEvidence: { evidenceID in onSelectResearchEvidence(researchState.runID, evidenceID) },
                                onCancel: { onCancelResearch(researchState.runID) },
                                onRetry: { onRetryResearch(researchState.runID) }
                            )
                        } else {
                            ResearchRunPlaceholderCard(runID: message.researchRunID)
                        }
                    } else {
                        let visibleMedia = AppAgentInlineMedia.visibleMedia(from: message.searchMedia)
                        if message.content.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && visibleMedia.isEmpty {
                            HStack(spacing: 8) {
                                ThinkingDots()
                                WaveHighlightText(
                                    text: "思考中",
                                    font: .system(size: 13, weight: .medium),
                                    baseColor: Theme.textSecondary
                                )
                            }
                        } else {
                            MarkdownText(message.content)
                        }
                        if !visibleMedia.isEmpty {
                            AgentInlineMediaGallery(media: visibleMedia, onOpenPreview: onOpenMediaPreview)
                        }
                        if message.searchPerformed && !citationSources.isEmpty {
                            AgentInlineSourceList(
                                sources: citationSources,
                                onShowAll: { onShowSources(message.id) }
                            )
                        }
                        if !searchChoices.isEmpty {
                            AgentSearchChoiceList(
                                choices: searchChoices,
                                onSelect: onSelectSearchChoice
                            )
                        }
                    }
                }
            } else {
                VStack(alignment: .leading, spacing: 8) {
                    if !message.images.isEmpty {
                        HStack(spacing: 6) {
                            ForEach(Array(message.images.enumerated()), id: \.offset) { index, dataURL in
                                if let image = thumbnailImage(from: dataURL) {
                                    Image(nsImage: image)
                                        .resizable()
                                        .aspectRatio(contentMode: .fill)
                                        .frame(width: 48, height: 48)
                                        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
                                } else {
                                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                                        .fill(Color.white.opacity(0.2))
                                        .frame(width: 48, height: 48)
                                        .overlay(
                                            Image(systemName: "photo")
                                                .font(.system(size: 14))
                                                .foregroundStyle(.white.opacity(0.8))
                                        )
                                }
                            }
                        }
                    }
                    if !message.content.isEmpty {
                        Text(message.content)
                            .font(.system(size: 13))
                            .foregroundStyle(.white)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                }
            }
            if !message.actions.isEmpty {
                messageActionContent
            }
        }
        .padding(.horizontal, message.role == .user ? 13 : 14)
        .padding(.vertical, 10)
        .background(message.role == .user ? Theme.primary : Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 14, style: .continuous)
                .stroke(message.role == .user ? Color.clear : Theme.separator, lineWidth: Theme.hairline)
        }
    }

    @ViewBuilder
    private var messageActionContent: some View {
        if message.actions.contains(where: { $0.type == "edit_workflow_draft" }) {
            VStack(alignment: .leading, spacing: 6) {
                ForEach(message.actions) { action in
                    if action.type == "edit_workflow_draft" {
                        WorkflowDraftActionCard(action: action) {
                            onEditWorkflowDraft(message.id, action)
                        }
                    } else {
                        AgentActionChip(
                            messageID: message.id,
                            action: action,
                            decision: decision(action),
                            onConfirmKill: onConfirmKill,
                            onConfirmDiscussion: onConfirmDiscussion,
                            onCancelAction: onCancelAction
                        )
                    }
                }
            }
        } else if message.actions.contains(where: { $0.type == "automation_request" }) {
            VStack(alignment: .leading, spacing: 6) {
                ForEach(message.actions) { action in
                    if action.type == "automation_request" {
                        AutomationActionCard(
                            messageID: message.id,
                            action: action,
                            state: automationState(action),
                            onPrepare: onPrepareAutomation,
                            onExecute: onExecuteAutomation
                        )
                    } else {
                        AgentActionChip(
                            messageID: message.id,
                            action: action,
                            decision: decision(action),
                            onConfirmKill: onConfirmKill,
                            onConfirmDiscussion: onConfirmDiscussion,
                            onCancelAction: onCancelAction
                        )
                    }
                }
            }
        } else {
            HStack(spacing: 6) {
                ForEach(message.actions) { action in
                    AgentActionChip(
                        messageID: message.id,
                        action: action,
                        decision: decision(action),
                        onConfirmKill: onConfirmKill,
                        onConfirmDiscussion: onConfirmDiscussion,
                        onCancelAction: onCancelAction
                    )
                }
            }
        }
    }

    private func copyMessage() {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(message.content, forType: .string)
        withAnimation(.easeOut(duration: 0.12)) {
            actionFeedback = .copied
        }
        Task {
            try? await Task.sleep(nanoseconds: 1_200_000_000)
            await MainActor.run {
                guard actionFeedback == .copied else { return }
                withAnimation(.easeOut(duration: 0.12)) {
                    actionFeedback = nil
                }
            }
        }
    }
}

private struct AgentMessageActionBar: View {
    let role: AppAgentMessageRole
    let feedback: AppAgentMessageActionFeedback?
    let onCopy: () -> Void
    let onRethink: () -> Void
    let onSupplementWithResearch: (() -> Void)?
    let onDelete: () -> Void

    var body: some View {
        HStack(spacing: 4) {
            if let feedback {
                HStack(spacing: 4) {
                    Image(systemName: "checkmark")
                        .font(.system(size: 9, weight: .bold))
                    Text(feedback.title)
                        .font(.system(size: 11, weight: .medium))
                }
                .foregroundStyle(Theme.primary)
                .padding(.horizontal, 7)
                .frame(height: 24)
                .background(Theme.primarySoft)
                .clipShape(Capsule())
                .transition(.opacity.combined(with: .scale(scale: 0.95)))
            }
            AgentMessageIconButton(icon: "doc.on.doc", help: "复制", action: onCopy)
            if role == .assistant {
                AgentMessageIconButton(icon: "arrow.clockwise", help: "重新思考", action: onRethink)
                if let onSupplementWithResearch {
                    AgentMessageIconButton(icon: "globe", help: "联网补充", action: onSupplementWithResearch)
                }
            }
            AgentMessageIconButton(icon: "trash", help: "删除", role: .destructive, action: onDelete)
        }
        .padding(3)
        .background(Theme.panelBackground.opacity(0.96))
        .clipShape(Capsule())
        .overlay {
            Capsule()
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .shadow(color: Theme.shadowColor(0.06), radius: 10, x: 0, y: 5)
    }
}

private struct AgentMessageIconButton: View {
    let icon: String
    let help: String
    var role: ButtonRole?
    let action: () -> Void

    var body: some View {
        Button(role: role, action: action) {
            Image(systemName: icon)
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(role == .destructive ? Theme.danger : Theme.textSecondary)
                .frame(width: 24, height: 24)
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .help(help)
    }
}

private struct ResearchRunPlaceholderCard: View {
    let runID: String?

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "network")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 24, height: 24)
                .background(Theme.raisedBackground)
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            VStack(alignment: .leading, spacing: 2) {
                Text("联网搜索过程")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(runID.map { "运行记录 \($0)" } ?? "运行记录暂不可用")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textSecondary)
                    .lineLimit(1)
            }
        }
        .frame(maxWidth: 500, alignment: .leading)
    }
}

private struct ResearchRunCard: View {
    let state: AppAgentResearchProcessState
    let onToggle: () -> Void
    let onToggleDebug: () -> Void
    let onSelectEvidence: (String?) -> Void
    let onCancel: () -> Void
    let onRetry: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                if state.status == .running {
                    SpinningGlobe()
                        .frame(width: 24, height: 24)
                        .background(statusColor.opacity(0.1))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                } else {
                    Image(systemName: statusIcon)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(statusColor)
                        .frame(width: 24, height: 24)
                        .background(statusColor.opacity(0.1))
                        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                }

                VStack(alignment: .leading, spacing: 2) {
                    if state.status == .running {
                        WaveHighlightText(
                            text: statusTitle,
                            font: .system(size: 12, weight: .semibold),
                            baseColor: Theme.textPrimary
                        )
                    } else {
                        Text(statusTitle)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                    }
                    Text(summaryText)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(2)
                }

                Spacer(minLength: 8)
                if state.status == .running {
                    Button(action: onCancel) {
                        Image(systemName: "xmark.circle")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textSecondary)
                            .frame(width: 24, height: 24)
                    }
                    .buttonStyle(.plain)
                    .help("取消联网搜索")
                }
                Button(action: onToggle) {
                    Image(systemName: state.isExpanded ? "chevron.up" : "chevron.down")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textSecondary)
                        .frame(width: 24, height: 24)
                }
                .buttonStyle(.plain)
                .help(state.isExpanded ? "折叠过程" : "展开过程")
            }

            if state.isExpanded {
                VStack(alignment: .leading, spacing: 6) {
                    if let budget = state.budget, budget.hasVisibleValues {
                        ResearchBudgetInlineBar(budget: budget)
                            .padding(.bottom, 2)
                    }
                    if state.isDebugPanelVisible {
                        ResearchProcessDebugPanel(state: state)
                            .padding(.bottom, 2)
                    }
                    ForEach(processRows) { row in
                        HStack(alignment: .top, spacing: 7) {
                            Image(systemName: row.icon)
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(row.color)
                                .frame(width: 16, height: 16)
                            Text(row.title)
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.textSecondary)
                                .fixedSize(horizontal: false, vertical: true)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    if !state.evidence.isEmpty {
                        ResearchEvidenceInlineList(
                            evidence: state.evidence,
                            selectedEvidenceID: state.selectedEvidenceID,
                            onSelect: onSelectEvidence
                        )
                            .padding(.top, 4)
                        if let selectedEvidence {
                            ResearchEvidenceDetailDrawer(
                                evidence: selectedEvidence,
                                onClose: { onSelectEvidence(nil) }
                            )
                            .padding(.top, 2)
                        }
                    }
                }
                .padding(.top, 2)
            }
        }
        .frame(maxWidth: 500, alignment: .leading)
    }

    private var statusTitle: String {
        switch state.status {
        case .running: return "联网搜索中"
        case .cancelling: return "联网搜索取消中"
        case .completed: return "联网搜索完成"
        case .cancelled: return "联网搜索已取消"
        case .failed:
            return state.summary.contains("超时") ? "联网搜索超时" : "联网搜索失败"
        }
    }

    private var summaryText: String {
        // Prefer the latest meaningful event title; fall back to the summary
        // field so the header always reflects current activity.
        if let latest = state.events.last {
            let row = ResearchProcessRow(event: latest)
            if !row.title.isEmpty {
                return row.title
            }
        }
        if !state.summary.isEmpty {
            return state.summary
        }
        return "正在规划、搜索、读取来源并整理证据。"
    }

    private var canRetry: Bool {
        switch state.status {
        case .failed, .cancelled:
            return true
        case .completed:
            return !state.evidence.isEmpty
        case .running, .cancelling:
            return false
        }
    }

    private var retryHelpText: String {
        state.evidence.isEmpty ? "重试联网搜索" : "基于已采纳证据重新综合答案"
    }

    private var statusIcon: String {
        switch state.status {
        case .running: return "network"
        case .cancelling: return "stop.circle"
        case .completed: return "checkmark.circle.fill"
        case .cancelled: return "minus.circle"
        case .failed: return "xmark.octagon.fill"
        }
    }

    private var statusColor: Color {
        switch state.status {
        case .running: return Theme.primary
        case .cancelling: return Theme.warning
        case .completed: return Theme.success
        case .cancelled: return Theme.textTertiary
        case .failed: return Theme.danger
        }
    }

    private var processRows: [ResearchProcessRow] {
        if state.events.isEmpty {
            return [
                ResearchProcessRow(
                    id: "research-placeholder-\(state.runID)",
                    title: "准备联网搜索「\(state.query)」",
                    icon: "sparkle.magnifyingglass",
                    color: Theme.primary
                )
            ]
        }
        // Show only the latest 3 events in the collapsed header; the full
        // list is available in the debug panel if needed.
        let latest = state.events.suffix(3)
        return latest.map { event in
            ResearchProcessRow(event: event)
        }
    }

    private var selectedEvidence: ResearchEvidence? {
        guard let selectedEvidenceID = state.selectedEvidenceID else { return nil }
        return state.evidence.first { $0.id == selectedEvidenceID }
    }
}

private struct ResearchBudgetInlineBar: View {
    let budget: AppAgentResearchBudget

    private let columns = [
        GridItem(.adaptive(minimum: 108), spacing: 6, alignment: .leading)
    ]

    var body: some View {
        LazyVGrid(columns: columns, alignment: .leading, spacing: 4) {
            ForEach(items) { item in
                HStack(spacing: 4) {
                    Image(systemName: item.icon)
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 12, height: 12)
                    Text(item.title)
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
            }
        }
        .padding(.leading, 23)
        .accessibilityLabel("联网搜索预算")
    }

    private var items: [ResearchBudgetInlineItem] {
        var values: [ResearchBudgetInlineItem] = []
        if let queryCount = budget.queryCount, let maxQueries = budget.maxQueries {
            values.append(ResearchBudgetInlineItem(icon: "magnifyingglass", title: "query \(queryCount)/\(maxQueries)"))
        } else if let maxQueries = budget.maxQueries {
            values.append(ResearchBudgetInlineItem(icon: "magnifyingglass", title: "query <= \(maxQueries)"))
        } else if let queryCount = budget.queryCount {
            values.append(ResearchBudgetInlineItem(icon: "magnifyingglass", title: "\(queryCount) 组 query"))
        }
        if let maxSearchResults = budget.maxSearchResults {
            values.append(ResearchBudgetInlineItem(icon: "doc.text.magnifyingglass", title: "候选 <= \(maxSearchResults)"))
        }
        if let maxFetches = budget.maxFetches {
            values.append(ResearchBudgetInlineItem(icon: "arrow.down.doc", title: "读取 <= \(maxFetches)"))
        }
        if let maxConcurrency = budget.maxConcurrency {
            values.append(ResearchBudgetInlineItem(icon: "rectangle.3.group", title: "并发 \(maxConcurrency)"))
        }
        if let maxRunSeconds = budget.maxRunSeconds {
            values.append(ResearchBudgetInlineItem(icon: "timer", title: "\(maxRunSeconds)s"))
        }
        if let maxTokens = budget.maxTokens {
            values.append(ResearchBudgetInlineItem(icon: "textformat.size", title: "token <= \(maxTokens)"))
        }
        if let providerQuota = budget.providerQuota {
            values.append(ResearchBudgetInlineItem(icon: "speedometer", title: "provider <= \(providerQuota)"))
        }
        return values
    }
}

private struct ResearchBudgetInlineItem: Identifiable {
    let icon: String
    let title: String

    var id: String { "\(icon)-\(title)" }
}

private struct ResearchProcessDebugPanel: View {
    let state: AppAgentResearchProcessState

    private let columns = [
        GridItem(.adaptive(minimum: 94), spacing: 6, alignment: .leading)
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 6) {
                Image(systemName: "ladybug")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 16, height: 16)
                Text("过程诊断")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Spacer(minLength: 8)
                if let status = latestVerification?.payload?.status {
                    Text(status)
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
            }

            LazyVGrid(columns: columns, alignment: .leading, spacing: 5) {
                ForEach(metricItems) { item in
                    HStack(spacing: 5) {
                        Image(systemName: item.icon)
                            .font(.system(size: 9, weight: .semibold))
                            .foregroundStyle(Theme.textTertiary)
                            .frame(width: 12, height: 12)
                        VStack(alignment: .leading, spacing: 1) {
                            Text(item.value)
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(Theme.textPrimary)
                                .lineLimit(1)
                            Text(item.title)
                                .font(.system(size: 9, weight: .medium))
                                .foregroundStyle(Theme.textTertiary)
                                .lineLimit(1)
                        }
                    }
                }
            }

            ForEach(reasonRows) { row in
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: row.icon)
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 12, height: 12)
                    Text(row.text)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textSecondary)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }

    private var metricItems: [ResearchDebugMetric] {
        var items: [ResearchDebugMetric] = [
            ResearchDebugMetric(icon: "list.number", title: "事件", value: "\(state.events.count)"),
            ResearchDebugMetric(icon: "magnifyingglass", title: "query", value: "\(count("research.query.started"))"),
            ResearchDebugMetric(icon: "forward.end", title: "跳过", value: "\(count("research.query.skipped"))"),
            ResearchDebugMetric(icon: "xmark.circle", title: "搜索失败", value: "\(count("research.query.failed"))"),
            ResearchDebugMetric(icon: "arrow.down.doc", title: "读取", value: "\(count("research.fetch.done"))"),
            ResearchDebugMetric(icon: "exclamationmark.triangle", title: "读取失败", value: "\(count("research.fetch.failed"))"),
            ResearchDebugMetric(icon: "checkmark.seal", title: "采纳", value: "\(state.evidence.count)"),
            ResearchDebugMetric(icon: "nosign", title: "拒绝", value: "\(count("research.evidence.rejected"))")
        ]
        if let budget = state.budget {
            if let maxFetches = budget.maxFetches {
                items.append(ResearchDebugMetric(icon: "tray.and.arrow.down", title: "读取上限", value: "\(maxFetches)"))
            }
            if let providerQuota = budget.providerQuota {
                items.append(ResearchDebugMetric(icon: "speedometer", title: "provider", value: "\(providerQuota)"))
            }
        }
        if let payload = latestVerification?.payload {
            if let supported = payload.supportedClaims, let unsupported = payload.unsupported {
                let weak = payload.weaklySupportedClaims ?? 0
                items.append(ResearchDebugMetric(icon: "checkmark.shield", title: "claim", value: "\(supported)/\(weak)/\(unsupported)"))
            }
            if let ratio = payload.coverageRatio {
                items.append(ResearchDebugMetric(icon: "chart.pie", title: "证据覆盖", value: percent(ratio)))
            }
            if let ratio = payload.citationCoverageRatio {
                items.append(ResearchDebugMetric(icon: "number", title: "引用覆盖", value: percent(ratio)))
            }
            if let invalid = payload.invalidCitations, !invalid.isEmpty {
                items.append(ResearchDebugMetric(icon: "exclamationmark.octagon", title: "无效引用", value: "\(invalid.count)"))
            }
        }
        return items
    }

    private var reasonRows: [ResearchDebugReasonRow] {
        var rows: [ResearchDebugReasonRow] = []
        if let skipped = groupedReasons(for: "research.query.skipped", keyPath: \.reason) {
            rows.append(ResearchDebugReasonRow(icon: "forward.end", text: "跳过原因：\(skipped)"))
        }
        if let rejected = groupedReasons(for: "research.evidence.rejected", keyPath: \.reason) {
            rows.append(ResearchDebugReasonRow(icon: "nosign", text: "拒绝原因：\(rejected)"))
        }
        if let fetchErrors = groupedReasons(for: "research.fetch.failed", keyPath: \.error) {
            rows.append(ResearchDebugReasonRow(icon: "xmark.circle", text: "读取错误：\(fetchErrors)"))
        }
        if let notes = latestVerification?.payload?.notes, !notes.isEmpty {
            rows.append(ResearchDebugReasonRow(icon: "checkmark.shield", text: "校验：\(notes.prefix(2).joined(separator: "；"))"))
        }
        return rows
    }

    private var latestVerification: ResearchRunEvent? {
        state.events.last { $0.type == "research.verification.done" }
    }

    private func count(_ eventType: String) -> Int {
        state.events.filter { $0.type == eventType }.count
    }

    private func groupedReasons(for eventType: String, keyPath: KeyPath<ResearchEventPayload, String?>) -> String? {
        var counts: [String: Int] = [:]
        for event in state.events where event.type == eventType {
            let value = event.payload?[keyPath: keyPath]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            guard !value.isEmpty else { continue }
            counts[value, default: 0] += 1
        }
        guard !counts.isEmpty else { return nil }
        return counts
            .sorted { left, right in
                if left.value == right.value {
                    return left.key < right.key
                }
                return left.value > right.value
            }
            .prefix(3)
            .map { "\($0.key) x\($0.value)" }
            .joined(separator: "，")
    }

    private func percent(_ value: Double) -> String {
        "\(Int((value * 100).rounded()))%"
    }
}

private struct ResearchDebugMetric: Identifiable {
    let icon: String
    let title: String
    let value: String

    var id: String { "\(icon)-\(title)-\(value)" }
}

private struct ResearchDebugReasonRow: Identifiable {
    let icon: String
    let text: String

    var id: String { "\(icon)-\(text)" }
}

private struct ResearchProcessRow: Identifiable {
    let id: String
    let title: String
    let icon: String
    let color: Color

    init(id: String, title: String, icon: String, color: Color) {
        self.id = id
        self.title = title
        self.icon = icon
        self.color = color
    }

    init(event: ResearchRunEvent) {
        self.id = event.id
        let payload = event.payload
        switch event.type {
        case "research.started":
            title = "开始研究「\(payload?.query ?? "")」"
            icon = "network"
            color = Theme.primary
        case "research.plan.created":
            if let queryCount = payload?.queryCount, let maxFetches = payload?.maxFetches {
                var details = ["\(queryCount) 组 query", "最多读取 \(maxFetches) 个来源"]
                if let maxSearchResults = payload?.maxSearchResults {
                    details.append("候选上限 \(maxSearchResults)")
                }
                if let maxRunSeconds = payload?.maxRunSeconds {
                    details.append("\(maxRunSeconds)s")
                }
                title = "已生成搜索计划：\(details.joined(separator: "，"))"
            } else {
                title = "已生成搜索计划"
            }
            icon = "list.bullet.clipboard"
            color = Theme.primary
        case "research.query.started":
            title = "搜索 \(payload?.query ?? "")"
            icon = "magnifyingglass"
            color = Theme.primary
        case "research.query.result":
            title = "搜索完成，获得 \(payload?.resultCount ?? 0) 条候选"
            icon = "doc.text.magnifyingglass"
            color = Theme.success
        case "research.query.skipped":
            let target = payload?.query ?? payload?.title ?? payload?.url ?? "候选"
            title = "跳过 \(target)：\(payload?.reason ?? "预算或策略限制")"
            icon = "forward.end"
            color = Theme.textTertiary
        case "research.query.failed":
            title = "搜索失败：\(payload?.error ?? "")"
            icon = "exclamationmark.triangle"
            color = Theme.danger
        case "research.fetch.started":
            title = "读取 \(payload?.title ?? payload?.url ?? "")"
            icon = "arrow.down.doc"
            color = Theme.primary
        case "research.fetch.fallback_selected":
            let target = payload?.title ?? payload?.url ?? "候选"
            if let relevance = payload?.searchRelevance {
                title = "候选摘要相关性较低，仍读取验证 \(target)（相关 \(Int((relevance * 100).rounded()))%）"
            } else {
                title = "候选摘要相关性较低，仍读取验证 \(target)"
            }
            icon = "arrow.down.doc"
            color = Theme.warning
        case "research.fetch.done":
            let target = payload?.title ?? payload?.url ?? ""
            var details: [String] = []
            if payload?.rendered == true {
                details.append("浏览器渲染")
            }
            if let statusCode = payload?.statusCode {
                details.insert("HTTP \(statusCode)", at: 0)
            }
            if let typeLabel = Self.contentTypeLabel(payload?.contentType) {
                let insertIndex = payload?.statusCode == nil ? 0 : min(1, details.count)
                details.insert(typeLabel, at: insertIndex)
            }
            if let languageLabel = Self.languageLabel(payload?.language) {
                details.append(languageLabel)
            }
            title = details.isEmpty ? "已读取 \(target)" : "已读取 \(target)（\(details.joined(separator: "，"))）"
            icon = "checkmark.circle"
            color = Theme.success
        case "research.fetch.failed":
            let target = payload?.title ?? payload?.url ?? ""
            if let reason = payload?.error, !reason.isEmpty {
                title = "读取失败：\(target)：\(reason)"
            } else {
                title = "读取失败：\(target)"
            }
            icon = "xmark.circle"
            color = Theme.danger
        case "research.evidence.accepted":
            let sourceTitle = payload?.evidenceItem?.title ?? payload?.title ?? payload?.domain ?? "来源"
            var details = [payload?.sourceType, Self.contentTypeLabel(payload?.contentType)]
                .compactMap { value in
                    let trimmed = value?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                    return trimmed.isEmpty ? nil : trimmed
                }
            if let languageLabel = Self.languageLabel(payload?.language ?? payload?.evidenceItem?.language) {
                details.append(languageLabel)
            }
            if payload?.rendered == true {
                details.append("浏览器渲染")
            }
            if !details.isEmpty {
                title = "采纳 \(sourceTitle)（\(details.joined(separator: "，"))）"
            } else {
                title = "采纳 \(sourceTitle)"
            }
            icon = "checkmark.seal"
            color = Theme.success
        case "research.evidence.rejected":
            let sourceTitle = payload?.title ?? payload?.url ?? "来源"
            var details: [String] = []
            if let sourceType = payload?.sourceType, !sourceType.isEmpty {
                details.append(sourceType)
            }
            if let typeLabel = Self.contentTypeLabel(payload?.contentType) {
                details.append(typeLabel)
            }
            if let languageLabel = Self.languageLabel(payload?.language) {
                details.append(languageLabel)
            }
            if payload?.rendered == true {
                details.append("浏览器渲染")
            }
            if let score = payload?.score {
                details.append("相关 \(Int((score * 100).rounded()))%")
            }
            if let contentLength = payload?.contentLength {
                details.append("\(contentLength) 字")
            }
            let suffix = details.isEmpty ? "" : "（\(details.joined(separator: "，"))）"
            title = "拒绝 \(sourceTitle)\(suffix)：\(payload?.reason ?? "质量不足")"
            icon = "nosign"
            color = Theme.textTertiary
        case "research.conflict.checked":
            if let sourceCount = payload?.sourceCount, let domainCount = payload?.domainCount {
                if let weakCount = payload?.weakCount, weakCount > 0 {
                    title = "完成冲突检查：\(sourceCount) 个来源 / \(domainCount) 个域名，弱来源 \(weakCount) 个"
                } else {
                    title = "完成冲突检查：\(sourceCount) 个来源 / \(domainCount) 个域名"
                }
            } else {
                title = "完成冲突检查"
            }
            icon = "arrow.triangle.branch"
            color = Theme.primary
        case "research.synthesis.started":
            if let evidenceCount = payload?.evidenceCount {
                title = "开始综合答案：基于 \(evidenceCount) 个来源"
            } else {
                title = "开始综合答案"
            }
            icon = "text.append"
            color = Theme.primary
        case "research.answer.delta":
            title = "正在生成最终回复"
            icon = "text.bubble"
            color = Theme.primary
        case "research.verification.done":
            if let supported = payload?.supportedClaims, let unsupported = payload?.unsupported {
                title = "完成证据校验：\(supported) 条有引用，\(unsupported) 条待复核"
            } else if let supported = payload?.supportedClaims {
                title = "完成证据校验：\(supported) 条结论有来源支撑"
            } else {
                title = "完成证据校验"
            }
            icon = "checkmark.shield"
            color = Theme.success
        case "research.done":
            title = payload?.summary ?? "联网搜索完成"
            icon = "checkmark.circle.fill"
            color = Theme.success
        case "research.cancelled":
            title = payload?.summary ?? "联网搜索已取消"
            icon = "minus.circle"
            color = Theme.textTertiary
        case "research.error":
            title = payload?.summary ?? "联网搜索失败：\(payload?.error ?? "")"
            icon = "xmark.octagon"
            color = Theme.danger
        default:
            title = event.type
            icon = "circle"
            color = Theme.textTertiary
        }
    }

    private static func contentTypeLabel(_ contentType: String?) -> String? {
        let value = contentType?.lowercased().trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        guard !value.isEmpty else { return nil }
        if value.contains("pdf") {
            return "PDF"
        }
        if value.contains("html") {
            return "HTML"
        }
        if value.contains("text/plain") {
            return "TXT"
        }
        return value
    }

    private static func languageLabel(_ language: String?) -> String? {
        let value = language?.lowercased().trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        switch value {
        case "zh":
            return "中文"
        case "en":
            return "英文"
        case "mixed":
            return "中英混合"
        default:
            return value.isEmpty || value == "unknown" ? nil : value.uppercased()
        }
    }
}

private struct ResearchEvidenceInlineList: View {
    let evidence: [ResearchEvidence]
    let selectedEvidenceID: String?
    let onSelect: (String?) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Rectangle()
                .fill(Theme.separator)
                .frame(height: Theme.hairline)
                .padding(.vertical, 2)

            HStack(spacing: 6) {
                Image(systemName: "books.vertical")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 16, height: 16)
                Text("采纳来源 \(evidence.count)")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
            }

            VStack(alignment: .leading, spacing: 5) {
                ForEach(Array(evidence.enumerated()), id: \.element.id) { offset, item in
                    ResearchEvidenceInlineRow(
                        index: offset + 1,
                        evidence: item,
                        isSelected: selectedEvidenceID == item.id,
                        onSelect: { onSelect(item.id) }
                    )
                }
            }
        }
    }
}

private struct ResearchEvidenceInlineRow: View {
    let index: Int
    let evidence: ResearchEvidence
    let isSelected: Bool
    let onSelect: () -> Void

    private var displayID: String {
        if let citationID = evidence.citationID, citationID > 0 {
            return "\(citationID)"
        }
        return "\(index)"
    }

    private var openableURL: URL? {
        let raw = (evidence.canonicalURL ?? evidence.url).trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = URL(string: raw),
              let scheme = url.scheme?.lowercased(),
              ["http", "https"].contains(scheme) else {
            return nil
        }
        return url
    }

    private var metaText: String {
        var values: [String] = []
        if !evidence.domain.isEmpty {
            values.append(evidence.domain)
        }
        if !evidence.sourceType.isEmpty {
            values.append(evidence.sourceType)
        }
        if let language = evidence.language?.trimmingCharacters(in: .whitespacesAndNewlines), !language.isEmpty, language.lowercased() != "unknown" {
            values.append(language.uppercased())
        }
        values.append("相关 \(Int((evidence.score * 100).rounded()))%")
        return values.joined(separator: " / ")
    }

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Text(displayID)
                .font(.system(size: 9, weight: .bold))
                .foregroundStyle(Theme.primary)
                .frame(width: 18, height: 18)
                .background(Theme.primarySoft)
                .clipShape(Capsule())

            VStack(alignment: .leading, spacing: 3) {
                HStack(alignment: .firstTextBaseline, spacing: 5) {
                    Text(evidence.title)
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                        .truncationMode(.tail)
                    if let url = openableURL {
                        Button {
                            NSWorkspace.shared.open(url)
                        } label: {
                            Image(systemName: "arrow.up.right.square")
                                .font(.system(size: 10, weight: .semibold))
                                .foregroundStyle(Theme.textTertiary)
                        }
                        .buttonStyle(.plain)
                        .help("打开来源")
                    }
                }
                Text(metaText)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(1)
                if let snippet = evidence.snippet?.trimmingCharacters(in: .whitespacesAndNewlines), !snippet.isEmpty {
                    Text(snippet)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(2)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .padding(.horizontal, 5)
        .padding(.vertical, 5)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(isSelected ? Theme.primarySoft : Color.clear)
        .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
        .contentShape(Rectangle())
        .onTapGesture(perform: onSelect)
        .help("查看来源详情")
    }
}

private struct ResearchEvidenceDetailDrawer: View {
    let evidence: ResearchEvidence
    let onClose: () -> Void

    private var displayID: String {
        if let citationID = evidence.citationID, citationID > 0 {
            return "\(citationID)"
        }
        return "?"
    }

    private var sourceURL: String {
        (evidence.canonicalURL ?? evidence.url).trimmingCharacters(in: .whitespacesAndNewlines)
    }

    private var openableURL: URL? {
        guard let url = URL(string: sourceURL),
              let scheme = url.scheme?.lowercased(),
              ["http", "https"].contains(scheme) else {
            return nil
        }
        return url
    }

    private var detailItems: [String] {
        var values: [String] = []
        if !evidence.domain.isEmpty {
            values.append(evidence.domain)
        }
        if !evidence.sourceType.isEmpty {
            values.append(evidence.sourceType)
        }
        if let language = evidence.language?.trimmingCharacters(in: .whitespacesAndNewlines), !language.isEmpty, language.lowercased() != "unknown" {
            values.append(language.uppercased())
        }
        values.append("相关 \(Int((evidence.score * 100).rounded()))%")
        if let weight = evidence.sourceWeight {
            values.append("权重 \(String(format: "%.2f", weight))")
        }
        return values
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .top, spacing: 8) {
                Text(displayID)
                    .font(.system(size: 10, weight: .bold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 20, height: 20)
                    .background(Theme.primarySoft)
                    .clipShape(Capsule())

                VStack(alignment: .leading, spacing: 3) {
                    Text(evidence.title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .fixedSize(horizontal: false, vertical: true)
                    Text(detailItems.joined(separator: " / "))
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(2)
                }

                Spacer(minLength: 8)
                if let url = openableURL {
                    Button {
                        NSWorkspace.shared.open(url)
                    } label: {
                        Image(systemName: "arrow.up.right.square")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.textSecondary)
                            .frame(width: 22, height: 22)
                    }
                    .buttonStyle(.plain)
                    .help("打开来源")
                }
                Button(action: onClose) {
                    Image(systemName: "xmark")
                        .font(.system(size: 10, weight: .bold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 22, height: 22)
                }
                .buttonStyle(.plain)
                .help("关闭详情")
            }

            if !sourceURL.isEmpty {
                Text(sourceURL)
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
                    .textSelection(.enabled)
            }

            if let snippet = evidence.snippet?.trimmingCharacters(in: .whitespacesAndNewlines), !snippet.isEmpty {
                Text(snippet)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textSecondary)
                    .fixedSize(horizontal: false, vertical: true)
                    .textSelection(.enabled)
            }

            if let reason = evidence.reason?.trimmingCharacters(in: .whitespacesAndNewlines), !reason.isEmpty {
                Text(reason)
                    .font(.system(size: 10, weight: .medium))
                    .foregroundStyle(Theme.textTertiary)
                    .fixedSize(horizontal: false, vertical: true)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 9)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 8, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .accessibilityLabel("来源详情")
    }
}

private struct AutomationActionCard: View {
    let messageID: UUID
    let action: AppAgentAction
    let state: AppAgentAutomationState?
    let onPrepare: (UUID, AppAgentAction) -> Void
    let onExecute: (UUID, AppAgentAction, Bool) -> Void

    @State private var rememberForLowRisk = false

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: statusIcon)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(statusColor)
                    .frame(width: 24, height: 24)
                    .background(statusColor.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))

                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    Text(detail)
                        .font(.system(size: 11))
                        .foregroundStyle(detailColor)
                        .lineLimit(3)
                        .fixedSize(horizontal: false, vertical: true)
                }

                Spacer(minLength: 8)
                StatusPill(statusLabel, color: statusColor, icon: statusIcon)
            }

            if showsWhitelistToggle {
                LTToggle("记住低风险授权", isOn: $rememberForLowRisk)
            }

            if let button = actionButton {
                HStack(spacing: 8) {
                    Spacer()
                    Button {
                        if button.kind == .prepare {
                            onPrepare(messageID, action)
                        } else {
                            onExecute(messageID, action, rememberForLowRisk)
                        }
                    } label: {
                        Label(button.title, systemImage: button.icon)
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 10)
                            .frame(height: 26)
                            .background(button.color)
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 9)
        .frame(maxWidth: 420, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(statusColor.opacity(0.18), lineWidth: Theme.hairline)
        }
        .onChange(of: state?.rememberForLowRisk) { _, newValue in
            rememberForLowRisk = newValue ?? false
        }
    }

    private var title: String {
        if let previewAction = state?.preview?.action, !previewAction.isEmpty {
            return previewAction
        }
        if let capability = action.payload["capability"], !capability.isEmpty {
            return capability
        }
        return "外部动作"
    }

    private var detail: String {
        if let receipt = state?.receipt {
            if let error = state?.error, !error.isEmpty {
                return "\(receipt.summary)：\(error)"
            }
            return receipt.summary
        }
        if let error = state?.error, !error.isEmpty {
            return error
        }
        if let preview = state?.preview {
            return preview.summary
        }
        return "需要先生成预览，确认目标、风险和权限。"
    }

    private var statusLabel: String {
        guard let state else { return "待预览" }
        switch state.status {
        case .previewing: return "预览中"
        case .ready: return "待确认"
        case .executing: return "执行中"
        case .success: return "成功"
        case .failed: return "失败"
        case .cancelled: return "已取消"
        }
    }

    private var statusColor: Color {
        guard let state else { return Theme.textTertiary }
        switch state.status {
        case .previewing, .ready, .executing: return Theme.primary
        case .success: return Theme.success
        case .failed: return Theme.danger
        case .cancelled: return Theme.textTertiary
        }
    }

    private var statusIcon: String {
        guard let state else { return "doc.text.magnifyingglass" }
        switch state.status {
        case .previewing: return "arrow.clockwise"
        case .ready: return "checkmark.shield"
        case .executing: return "play.circle"
        case .success: return "checkmark.circle.fill"
        case .failed: return "xmark.octagon.fill"
        case .cancelled: return "minus.circle"
        }
    }

    private var detailColor: Color {
        state?.status == .failed ? Theme.danger : Theme.textSecondary
    }

    private var actionButton: AutomationCardButton? {
        guard let state else {
            return AutomationCardButton(
                title: "生成预览",
                icon: "doc.text.magnifyingglass",
                color: Theme.primary,
                kind: .prepare
            )
        }
        if state.status == .ready {
            return AutomationCardButton(
                title: "确认执行",
                icon: "checkmark.circle",
                color: Theme.success,
                kind: .execute
            )
        }
        if state.status == .failed && state.preview == nil && state.receipt == nil {
            return AutomationCardButton(
                title: "重试预览",
                icon: "arrow.clockwise",
                color: Theme.primary,
                kind: .prepare
            )
        }
        return nil
    }

    private var showsWhitelistToggle: Bool {
        guard state?.status == .ready,
              let preview = state?.preview else { return false }
        return preview.allowWhitelist && preview.risk.lowercased() == "low"
    }
}

private struct WorkflowDraftActionCard: View {
    let action: AppAgentAction
    let onEdit: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 8) {
                Image(systemName: "point.3.connected.trianglepath.dotted")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 24, height: 24)
                    .background(Theme.primarySoft)
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))

                VStack(alignment: .leading, spacing: 2) {
                    Text(title)
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    Text("进入画布继续配置节点、连线和预览动作。")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textSecondary)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                }

                Spacer(minLength: 8)

                Button {
                    onEdit()
                } label: {
                    Label("编辑工作流", systemImage: "slider.horizontal.3")
                        .font(.system(size: 11, weight: .semibold))
                }
                .buttonStyle(.borderedProminent)
                .controlSize(.small)
                .tint(Theme.primary)
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 9)
        .frame(maxWidth: 420, alignment: .leading)
        .background(Theme.raisedBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Theme.primary.opacity(0.18), lineWidth: Theme.hairline)
        }
    }

    private var title: String {
        if let id = action.payload["workflow_id"], !id.isEmpty {
            return "工作流草案"
        }
        return "新工作流"
    }
}

private struct AutomationCardButton {
    enum Kind {
        case prepare
        case execute
    }

    let title: String
    let icon: String
    let color: Color
    let kind: Kind
}

private struct AgentActionChip: View {
    let messageID: UUID
    let action: AppAgentAction
    let decision: AppAgentActionDecision
    let onConfirmKill: (UUID, AppAgentAction) -> Void
    let onConfirmDiscussion: (UUID, AppAgentAction) -> Void
    let onCancelAction: (AppAgentAction) -> Void

    var body: some View {
        if action.needsUserConfirmation {
            confirmationControl
        } else {
            HStack(spacing: 4) {
                Image(systemName: icon)
                    .font(.system(size: 9, weight: .semibold))
                Text(label)
                    .font(.system(size: 10, weight: .medium))
                    .lineLimit(1)
            }
            .foregroundStyle(Theme.primary)
            .padding(.horizontal, 8)
            .frame(height: 24)
            .background(Theme.primarySoft.opacity(0.78))
            .clipShape(Capsule())
        }
    }

    private var confirmationControl: some View {
        HStack(spacing: 6) {
            Image(systemName: decision.icon)
                .font(.system(size: 10, weight: .semibold))
            Text(decision == .pending ? confirmLabel : completedLabel)
                .font(.system(size: 10, weight: .medium))
                .lineLimit(1)

            if decision == .pending {
                Button {
                    confirmAction()
                } label: {
                    Text(confirmButtonTitle)
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(.white)
                        .padding(.horizontal, 8)
                        .frame(height: 22)
                        .background(confirmButtonColor)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)

                Button {
                    onCancelAction(action)
                } label: {
                    Text("取消")
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.textSecondary)
                        .padding(.horizontal, 8)
                        .frame(height: 22)
                        .background(Theme.hoverBackground)
                        .clipShape(Capsule())
                }
                .buttonStyle(.plain)
            }
        }
        .foregroundStyle(decision.color)
        .padding(.horizontal, 8)
        .frame(height: 30)
        .background(decision.color.opacity(0.08))
        .clipShape(Capsule())
    }

    private var icon: String {
        switch action.type {
        case "navigate": return "arrow.right.circle"
        case "open_settings": return "gearshape"
        case "start_rule": return "point.3.connected.trianglepath.dotted"
        case "start_discussion": return "plus.bubble"
        case "open_discussion_session": return "bubble.left.and.bubble.right"
        case "confirm_kill_process": return "xmark.octagon"
        case "kill_process": return "xmark.octagon"
        case "run_executor": return "terminal"
        case "refresh": return "arrow.clockwise"
        default: return "sparkles"
        }
    }

    private var label: String {
        switch action.type {
        case "navigate": return "打开 \(action.target ?? "")"
        case "open_settings": return "设置 \(action.target ?? "")"
        case "start_rule": return "打开工作流"
        case "start_discussion": return "新建讨论"
        case "open_discussion_session": return "打开讨论"
        case "confirm_kill_process": return confirmLabel
        case "kill_process": return "终止 PID \(action.payload["pid"] ?? "")"
        case "run_executor": return "派发 \(action.payload["executor"] ?? "")"
        case "refresh": return "刷新 \(action.target ?? "")"
        default: return action.type
        }
    }

    private var confirmLabel: String {
        if action.type == "start_discussion" {
            return action.payload["topic"]?.isEmpty == false ? "开始讨论" : "新建讨论"
        }
        let name = action.payload["name"] ?? "进程"
        let pid = action.payload["pid"] ?? ""
        return "关闭 \(name)" + (pid.isEmpty ? "" : " PID \(pid)")
    }

    private var confirmButtonTitle: String {
        action.type == "start_discussion" ? "开始" : "确定"
    }

    private var confirmButtonColor: Color {
        action.type == "start_discussion" ? Theme.primary : Theme.danger
    }

    private var completedLabel: String {
        if action.type == "start_discussion", decision == .confirmed {
            return "已创建"
        }
        return decision.label
    }

    private func confirmAction() {
        if action.type == "start_discussion" {
            onConfirmDiscussion(messageID, action)
        } else {
            onConfirmKill(messageID, action)
        }
    }
}

private extension AppAgentActionDecision {
    var label: String {
        switch self {
        case .pending: return ""
        case .confirmed: return "已关闭"
        case .cancelled: return "已取消"
        }
    }

    var icon: String {
        switch self {
        case .pending: return "xmark.octagon"
        case .confirmed: return "checkmark.circle.fill"
        case .cancelled: return "minus.circle"
        }
    }

    var color: Color {
        switch self {
        case .pending: return Theme.danger
        case .confirmed: return Theme.success
        case .cancelled: return Theme.textTertiary
        }
    }
}

private extension AppAgentAction {
    var needsUserConfirmation: Bool {
        type == "confirm_kill_process" || type == "kill_process" || type == "start_discussion"
    }
}
