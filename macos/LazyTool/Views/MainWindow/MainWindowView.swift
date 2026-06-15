import SwiftUI
import AppKit

public struct MainWindowView: View {
    @Bindable public var appState: AppState
    @State private var isNotificationPanelVisible = false
    @State private var listSearchText = ""
    @State private var pendingAgentSessionDeletion: AppAgentSession?
    @State private var pendingDiscussionDeletion: Discussion?
    @State private var pendingWorkflowDeletion: Workflow?
    @State private var pendingRuleDeletion: Rule?
    @State private var workflowBeingEdited: Workflow?
    @State private var selectedExternalAgentPID: Int?
    @State private var isAssetSourceFormPresented = false
    @State private var newAssetSourceTitle = ""
    @State private var newAssetSourcePath = ""
    @State private var newAssetSourceType: AssetSourceType = .watchedFolder
    @State private var windowWidth: CGFloat = 1100

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        ZStack(alignment: .top) {
            HStack(spacing: Theme.columnGap) {
                if appState.currentPage == .settings {
                    NavigationSidebar(appState: appState, width: Theme.navExpandedWidth + 44, showsDivider: false)
                    listColumn(embedded: false)
                } else {
                    NavigationSidebar(appState: appState, width: Theme.navExpandedWidth + 44, showsDivider: appState.currentPage != .assets) {
                        listColumn(embedded: true)
                    }
                }
                detailColumn
                    .padding(.top, Theme.titlebarInsetHeight)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .padding(.leading, Theme.windowPadding)
            .padding(.top, Theme.windowPadding)
            .padding(.bottom, Theme.windowPadding)
            WindowDragRegion()
                .frame(maxWidth: .infinity)
                .frame(height: Theme.titlebarInsetHeight)
            customTrafficLights
            if isNotificationPanelVisible {
                notificationDismissOverlay
            }
            notificationChrome
            toastOverlay
            if isAssetSourceFormPresented {
                assetSourceCreateOverlay
            }
        }
        .background {
            Theme.workspace
                .ignoresSafeArea()
        }
        .background {
            // Single window-width probe feeding the responsive environment.
            GeometryReader { proxy in
                Color.clear
                    .onAppear { windowWidth = proxy.size.width }
                    .onChange(of: proxy.size.width) { _, newWidth in
                        windowWidth = newWidth
                    }
            }
            .allowsHitTesting(MainWindowPersistentChromeHitTesting.windowWidthProbeAllowsHitTesting)
        }
        .environment(\.windowWidth, windowWidth)
        .environment(\.windowWidthClass, widthClass)
        .onChange(of: widthClass) { oldClass, newClass in
            syncListCollapse(from: oldClass, to: newClass)
        }
        .ltConfirmationDialog(
            "删除聊天记录？",
            isPresented: agentSessionDeletionConfirmation,
            message: pendingAgentSessionDeletion.map { "将删除“\($0.title)”及其中的全部消息。" } ?? "",
            actions: [
                LTDialogAction("删除", role: .destructive) {
                    if let session = pendingAgentSessionDeletion {
                        appState.agentVM.deleteSession(session.id)
                    }
                    pendingAgentSessionDeletion = nil
                }
            ]
        )
        .ltConfirmationDialog(
            "删除讨论？",
            isPresented: discussionDeletionConfirmation,
            message: pendingDiscussionDeletion.map { "将删除“\($0.topic)”及其中的全部讨论记录和方案总结。" } ?? "",
            actions: [
                LTDialogAction("删除", role: .destructive) {
                    if let discussion = pendingDiscussionDeletion {
                        appState.discussionVM.deleteDiscussion(discussion.id)
                    }
                    pendingDiscussionDeletion = nil
                }
            ]
        )
        .ltConfirmationDialog(
            "删除工作流？",
            isPresented: workflowDeletionConfirmation,
            message: pendingWorkflowDeletion.map { "将删除“\($0.name)”及其中的全部节点配置。" } ?? "",
            actions: [
                LTDialogAction("删除", role: .destructive) {
                    if let workflow = pendingWorkflowDeletion {
                        Task { await appState.workflowVM.deleteWorkflow(id: workflow.id) }
                    }
                    pendingWorkflowDeletion = nil
                }
            ]
        )
        .ltConfirmationDialog(
            "删除规则？",
            isPresented: ruleDeletionConfirmation,
            message: pendingRuleDeletion.map { "将删除“\($0.name)”。" } ?? "",
            actions: [
                LTDialogAction("删除", role: .destructive) {
                    if let rule = pendingRuleDeletion {
                        appState.ruleVM.deleteRule(id: rule.id)
                    }
                    pendingRuleDeletion = nil
                }
            ]
        )
        .ltModal(isPresented: workflowEditPresentation, width: 420) {
            if let workflow = workflowBeingEdited {
                WorkflowEditSheet(
                    workflow: workflow,
                    onSave: { name, description in
                        appState.workflowVM.selectWorkflow(workflow.id)
                        appState.workflowVM.updateSelectedWorkflowName(name)
                        appState.workflowVM.updateSelectedWorkflowDescription(description)
                        workflowBeingEdited = nil
                        Task {
                            await appState.workflowVM.saveSelectedWorkflow()
                        }
                    },
                    onCancel: {
                        workflowBeingEdited = nil
                    }
                )
            }
        }
        .onAppear {
            let workflowVM = appState.workflowVM
            let ruleVM = appState.ruleVM
            appState.ruleVM.onRuleConfirmed = { [weak workflowVM, weak ruleVM] rule in
                Task { @MainActor in
                    guard let created = await workflowVM?.createWorkflowFromDescription(rule.triggerSummary) else { return }
                    ruleVM?.updateWorkflowID(ruleID: rule.id, workflowID: created.id)
                }
            }
        }
    }

    private var widthClass: WindowWidthClass {
        WindowWidthClass.resolve(width: windowWidth)
    }

    /// Auto-collapses the list sidebar in compact windows and restores the
    /// user's preference when space returns. A manual toggle always wins: it
    /// writes `preferredListExpanded`, which we restore from here.
    private func syncListCollapse(from oldClass: WindowWidthClass, to newClass: WindowWidthClass) {
        if newClass == .compact {
            if !appState.isListCollapsed {
                appState.preferredListExpanded = true
                withAnimation(.easeInOut(duration: Theme.durationBase)) {
                    appState.isListCollapsed = true
                }
            }
        } else if oldClass == .compact, appState.preferredListExpanded, appState.isListCollapsed {
            withAnimation(.easeInOut(duration: Theme.durationBase)) {
                appState.isListCollapsed = false
            }
        }
    }

    /// Binding used by the list sidebar's collapse button: a manual toggle
    /// also records the user's preference so width-class changes restore it.
    private var manualListCollapseBinding: Binding<Bool> {
        Binding(
            get: { appState.isListCollapsed },
            set: { collapsed in
                appState.isListCollapsed = collapsed
                appState.preferredListExpanded = !collapsed
            }
        )
    }

    private var agentSessionDeletionConfirmation: Binding<Bool> {
        Binding(
            get: { pendingAgentSessionDeletion != nil },
            set: { isPresented in
                if !isPresented {
                    pendingAgentSessionDeletion = nil
                }
            }
        )
    }

    private var discussionDeletionConfirmation: Binding<Bool> {
        Binding(
            get: { pendingDiscussionDeletion != nil },
            set: { isPresented in
                if !isPresented {
                    pendingDiscussionDeletion = nil
                }
            }
        )
    }

    private var workflowDeletionConfirmation: Binding<Bool> {
        Binding(
            get: { pendingWorkflowDeletion != nil },
            set: { isPresented in
                if !isPresented {
                    pendingWorkflowDeletion = nil
                }
            }
        )
    }

    private var ruleDeletionConfirmation: Binding<Bool> {
        Binding(
            get: { pendingRuleDeletion != nil },
            set: { isPresented in
                if !isPresented {
                    pendingRuleDeletion = nil
                }
            }
        )
    }

    private var workflowEditPresentation: Binding<Bool> {
        Binding(
            get: { workflowBeingEdited != nil },
            set: { isPresented in
                if !isPresented {
                    workflowBeingEdited = nil
                }
            }
        )
    }

    private var assetSourceCreateOverlay: some View {
        ZStack {
            assetSourceDismissBackdrop

            AssetSourceCreateForm(
                viewModel: appState.assetVM,
                title: $newAssetSourceTitle,
                path: $newAssetSourcePath,
                type: $newAssetSourceType,
                onClose: dismissAssetSourceForm
            )
            .frame(width: AssetCenterSourcePresentation.width)
            .frame(height: AssetCenterSourcePresentation.height)
            .background(Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(Theme.separator, lineWidth: Theme.hairline)
            }
            .shadow(color: Theme.shadowColor(0.16), radius: 24, x: 0, y: 14)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .transition(.opacity.combined(with: .scale(scale: 0.98)))
        .zIndex(2000)
    }

    private var assetSourceDismissBackdrop: some View {
        VStack(spacing: 0) {
            assetSourceDismissRegion
            HStack(spacing: 0) {
                assetSourceDismissRegion
                Color.clear
                    .frame(
                        width: AssetCenterSourcePresentation.width,
                        height: AssetCenterSourcePresentation.height
                    )
                assetSourceDismissRegion
            }
            .frame(height: AssetCenterSourcePresentation.height)
            assetSourceDismissRegion
        }
        .ignoresSafeArea()
    }

    private var assetSourceDismissRegion: some View {
        Color.black.opacity(0.22)
            .contentShape(Rectangle())
            .onTapGesture {
                dismissAssetSourceForm()
            }
    }

    private func presentAssetSourceForm() {
        isAssetSourceFormPresented = true
    }

    private func dismissAssetSourceForm() {
        isAssetSourceFormPresented = false
    }

    private var customTrafficLights: some View {
        MainWindowPassThroughFrame(alignment: .topLeading) {
            HStack(spacing: 9) {
                WindowControlButton(color: Color(hex: 0xFF5F57), action: closeWindow)
                WindowControlButton(color: Color(hex: 0xFFBD2E), action: minimizeWindow)
                WindowControlButton(color: Color(hex: 0x28C840), action: zoomWindow)
            }
            .padding(.top, 26)
            .padding(.leading, 30)
        }
    }

    private var notificationChrome: some View {
        MainWindowPassThroughFrame(alignment: .topTrailing) {
            VStack(alignment: .trailing, spacing: 8) {
                chromeButton
                if isNotificationPanelVisible {
                    notificationPanel
                        .transition(.opacity.combined(with: .move(edge: .top)))
                }
            }
            .padding(.top, 22)
            .padding(.trailing, 18)
        }
        .zIndex(10)
    }

    private var notificationDismissOverlay: some View {
        Color.black.opacity(0.001)
            .ignoresSafeArea()
            .contentShape(Rectangle())
            .onTapGesture {
                withAnimation(.easeInOut(duration: Theme.durationFast)) {
                    isNotificationPanelVisible = false
                }
            }
            .zIndex(9)
    }

    private var toastOverlay: some View {
        MainWindowPassThroughFrame(alignment: .top) {
            if !appState.toastMessages.isEmpty {
                VStack(spacing: 8) {
                    ForEach(appState.toastMessages) { toast in
                        AppToastBanner(message: toast) {
                            appState.dismissToast(toast.id)
                        }
                        .transition(.opacity.combined(with: .move(edge: .top)))
                    }
                }
                .padding(.top, 22)
                .padding(.horizontal, widthClass == .compact ? 24 : 96)
            }
        }
        .zIndex(20)
        .animation(.spring(response: 0.24, dampingFraction: 0.88), value: appState.toastMessages.map(\.id))
    }

    private var chromeButton: some View {
        Button {
            withAnimation(.easeInOut(duration: Theme.durationFast)) {
                isNotificationPanelVisible.toggle()
                if isNotificationPanelVisible {
                    appState.markNotificationsRead()
                }
            }
        } label: {
            ZStack(alignment: .topTrailing) {
                Image(systemName: "bell")
                    .font(.system(size: 15, weight: .medium))
                    .foregroundStyle(Theme.textSecondary)
                    .frame(width: 34, height: 34)
                    .background(Theme.panelBackground.opacity(0.94))
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .shadow(color: Theme.shadowColor(0.05), radius: 8, x: 0, y: 4)
                if appState.unreadNotificationCount > 0 {
                    Circle()
                        .fill(Theme.danger)
                        .frame(width: 8, height: 8)
                        .offset(x: -4, y: 4)
                }
            }
        }
        .buttonStyle(.plain)
        .help("通知")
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

    private var notificationPanel: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("通知")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Spacer()
                if appState.unreadNotificationCount > 0 {
                    StatusPill("\(appState.unreadNotificationCount) 未读", color: Theme.primary)
                } else {
                    StatusPill("\(appState.notifications.count)", color: Theme.textTertiary)
                }
                if !appState.notifications.isEmpty {
                    Button {
                        withAnimation(.easeInOut(duration: Theme.durationFast)) {
                            appState.clearNotifications()
                        }
                    } label: {
                        Text("清空")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.primary)
                    }
                    .buttonStyle(.plain)
                    .help("清空全部通知")
                }
            }

            if appState.notifications.isEmpty {
                Text("暂无通知")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, minHeight: 92)
                    .background(Theme.raisedBackground)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                VStack(spacing: 8) {
                    ForEach(appState.notifications.prefix(20)) { item in
                        NotificationRow(
                            item: item,
                            onDelete: { appState.removeNotification(id: item.id) },
                            onTap: {
                                if let page = item.page {
                                    appState.currentPage = page
                                }
                                item.action?()
                                appState.markNotificationsRead()
                                withAnimation(.easeInOut(duration: Theme.durationFast)) {
                                    isNotificationPanelVisible = false
                                }
                            }
                        )
                    }
                }
            }
        }
        .padding(14)
        .frame(width: 320)
        .background(Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 16, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
        .shadow(color: Theme.shadowColor(0.08), radius: 16, x: 0, y: 10)
    }

    @ViewBuilder
    private func listColumn(embedded: Bool) -> some View {
        ListSidebar(
            title: currentListTitle,
            count: currentListCount,
            isCollapsed: manualListCollapseBinding,
            searchText: $listSearchText,
            isSearchVisible: appState.currentPage != .settings && appState.currentPage != .assets,
            embedded: embedded,
            showsHeader: appState.currentPage != .assets
        ) {
            switch appState.currentPage {
            case .home:
                VStack(spacing: 8) {
                    agentSessionCreateButton
                    ScrollView {
                        LazyVStack(spacing: 8) {
                            ForEach(filteredAgentSessions) { session in
                                AgentSessionListItem(
                                    session: session,
                                    isSelected: appState.agentVM.selectedSessionID == session.id,
                                    isCollapsed: appState.isListCollapsed,
                                    canDelete: true,
                                    onRename: { title in
                                        appState.agentVM.renameSession(session.id, title: title)
                                    },
                                    onDelete: {
                                        pendingAgentSessionDeletion = session
                                    }
                                )
                                .contentShape(Rectangle())
                                .onTapGesture {
                                    appState.agentVM.selectSession(session.id)
                                }
                            }
                        }
                        .padding(.vertical, 10)
                    }
                    .frame(maxHeight: .infinity)
                }
            case .devices:
                VStack(spacing: 0) {
                    if let errorMessage = appState.deviceVM.errorMessage {
                        ErrorBanner(message: errorMessage) {
                            appState.deviceVM.dismissError()
                        }
                    }
                    if appState.deviceVM.isLoading && appState.deviceVM.devices.isEmpty {
                        Spacer()
                        ProgressView("加载设备中…")
                            .progressViewStyle(.circular)
                            .foregroundStyle(Theme.textSecondary)
                        Spacer()
                    } else if filteredDevices.isEmpty && !appState.isListCollapsed {
                        ListColumnEmptyState(
                            icon: "desktopcomputer",
                            title: "暂无设备",
                            message: "设备上线后会显示在这里。"
                        )
                        .padding(.horizontal, 8)
                        .padding(.top, 12)
                    } else {
                        ScrollView {
                            LazyVStack(spacing: 8) {
                                ForEach(filteredDevices) { device in
                                    DeviceListItem(
                                        device: device,
                                        isSelected: appState.deviceVM.selectedDeviceID == device.id,
                                        isCollapsed: appState.isListCollapsed
                                    )
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        appState.deviceVM.selectedDeviceID = device.id
                                    }
                                }
                            }
                            .padding(.vertical, 10)
                        }
                        .frame(maxHeight: .infinity)
                    }
                }
            case .assets:
                Color.clear
            case .rules:
                VStack(spacing: 8) {
                    workflowCreateButton
                    ruleCreateButton
                    ScrollView {
                        LazyVStack(spacing: 8) {
                            ForEach(filteredWorkflows) { workflow in
                                WorkflowListItem(
                                    workflow: workflow,
                                    isSelected: appState.workflowVM.selectedWorkflowID == workflow.id && !appState.ruleVM.isCreatingNew,
                                    isCollapsed: appState.isListCollapsed,
                                    onEdit: {
                                        appState.workflowVM.selectWorkflow(workflow.id)
                                        appState.ruleVM.isCreatingNew = false
                                        workflowBeingEdited = workflow
                                    },
                                    onDelete: {
                                        pendingWorkflowDeletion = workflow
                                    }
                                )
                                .contentShape(Rectangle())
                                .onTapGesture {
                                    appState.workflowVM.selectWorkflow(workflow.id)
                                    appState.ruleVM.isCreatingNew = false
                                }
                            }
                            if !filteredRules.isEmpty {
                                if !appState.isListCollapsed {
                                    HStack {
                                        Text("规则")
                                            .font(.system(size: 11, weight: .semibold))
                                            .foregroundStyle(Theme.textTertiary)
                                        Spacer()
                                    }
                                    .padding(.horizontal, 8)
                                    .padding(.top, 8)
                                }
                                ForEach(filteredRules) { rule in
                                    RuleListItem(
                                        rule: rule,
                                        isSelected: appState.ruleVM.selectedRuleID == rule.id && !appState.ruleVM.isCreatingNew,
                                        isCollapsed: appState.isListCollapsed,
                                        onToggle: {
                                            appState.ruleVM.toggleRule(id: rule.id)
                                        },
                                        onDelete: {
                                            pendingRuleDeletion = rule
                                        },
                                        onRun: rule.workflowID.map { workflowID in
                                            {
                                                Task { @MainActor in
                                                    await appState.workflowVM.runWorkflow(id: workflowID)
                                                }
                                            }
                                        }
                                    )
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        appState.ruleVM.selectedRuleID = rule.id
                                        appState.ruleVM.isCreatingNew = false
                                    }
                                }
                            }
                        }
                        .padding(.vertical, 10)
                    }
                    .frame(maxHeight: .infinity)
                }
            case .discussion:
                VStack(spacing: 8) {
                    discussionCreateButton
                    ScrollView {
                        LazyVStack(spacing: 8) {
                            ForEach(filteredDiscussions) { discussion in
                                DiscussionListItem(
                                    discussion: discussion,
                                    isSelected: appState.discussionVM.selectedDiscussionID == discussion.id,
                                    isCollapsed: appState.isListCollapsed,
                                    onRename: { topic in
                                        appState.discussionVM.renameDiscussion(discussion.id, topic: topic)
                                    },
                                    onDelete: {
                                        pendingDiscussionDeletion = discussion
                                    }
                                )
                                .contentShape(Rectangle())
                                .onTapGesture {
                                    appState.discussionVM.isCreatingDiscussion = false
                                    appState.discussionVM.selectedDiscussionID = discussion.id
                                }
                            }
                        }
                        .padding(.vertical, 10)
                    }
                    .frame(maxHeight: .infinity)
                }
            case .agents:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(filteredHostedAgentSessions) { session in
                            HostedAgentSessionListItem(
                                session: session,
                                isSelected: appState.hostedAgentVM.selectedSessionID == session.id,
                                isCollapsed: appState.isListCollapsed
                            )
                            .contentShape(Rectangle())
                            .onTapGesture {
                                selectedExternalAgentPID = nil
                                appState.hostedAgentVM.selectSession(id: session.id)
                            }
                        }
                        ForEach(filteredLocalAgentProcesses) { process in
                            ExternalAgentProcessListItem(
                                process: process,
                                isSelected: selectedExternalAgentPID == process.pid,
                                isCollapsed: appState.isListCollapsed
                            )
                            .contentShape(Rectangle())
                            .onTapGesture {
                                selectedExternalAgentPID = process.pid
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
                .frame(maxHeight: .infinity)
            case .tasks:
                VStack(spacing: 0) {
                    if let errorMessage = appState.taskVM.errorMessage {
                        ErrorBanner(message: errorMessage) {
                            appState.taskVM.dismissError()
                        }
                    }
                    if appState.taskVM.isLoading && appState.taskVM.tasks.isEmpty {
                        Spacer()
                        ProgressView("加载任务中…")
                            .progressViewStyle(.circular)
                            .foregroundStyle(Theme.textSecondary)
                        Spacer()
                    } else {
                        ScrollView {
                            LazyVStack(spacing: 8) {
                                ForEach(filteredTasks) { task in
                                    TaskListItem(
                                        task: task,
                                        isSelected: appState.taskVM.selectedTaskID == task.id,
                                        isCollapsed: appState.isListCollapsed
                                    )
                                    .contentShape(Rectangle())
                                    .onTapGesture {
                                        appState.taskVM.selectedTaskID = task.id
                                    }
                                    .contextMenu {
                                        Button(role: .destructive) {
                                            Task { await appState.taskVM.deleteTask(id: task.id) }
                                        } label: {
                                            Label("删除任务", systemImage: "trash")
                                        }
                                    }
                                }
                            }
                            .padding(.vertical, 10)
                        }
                        .frame(maxHeight: .infinity)
                    }
                }
            case .settings:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(filteredSettingsCategories) { category in
                            SettingsCategoryListItem(
                                category: category,
                                isSelected: appState.selectedSettingsCategory == category,
                                isCollapsed: appState.isListCollapsed
                            )
                            .contentShape(Rectangle())
                            .onTapGesture {
                                appState.selectedSettingsCategory = category
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
                .frame(maxHeight: .infinity)
            }
        }
        .onChange(of: appState.currentPage) { _, _ in
            listSearchText = ""
        }
    }

    private var discussionCreateButton: some View {
        Button {
            appState.discussionVM.startNewDiscussion()
        } label: {
            if appState.isListCollapsed {
                Image(systemName: "plus.bubble")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 38, height: 38)
                    .background(Theme.primarySoft)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                HStack(spacing: 8) {
                    Image(systemName: "plus.bubble")
                        .font(.system(size: 12, weight: .semibold))
                    Text("新建讨论")
                        .font(.system(size: 12, weight: .semibold))
                    Spacer()
                }
                .foregroundStyle(Theme.primary)
                .padding(.horizontal, 12)
                .frame(height: 38)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
        .buttonStyle(.plain)
        .padding(.horizontal, appState.isListCollapsed ? 0 : 8)
        .padding(.top, 8)
        .help("新建讨论")
    }

    private var workflowCreateButton: some View {
        Button {
            Task { await appState.workflowVM.createManualWorkflow() }
        } label: {
            if appState.isListCollapsed {
                Image(systemName: "plus")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 38, height: 38)
                    .background(Theme.primarySoft)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                HStack(spacing: 8) {
                    Image(systemName: "plus")
                        .font(.system(size: 12, weight: .semibold))
                    Text("新建工作流")
                        .font(.system(size: 12, weight: .semibold))
                    Spacer()
                }
                .foregroundStyle(Theme.primary)
                .padding(.horizontal, 12)
                .frame(height: 38)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
        .buttonStyle(.plain)
        .disabled(appState.workflowVM.isSaving)
        .padding(.horizontal, appState.isListCollapsed ? 0 : 8)
        .padding(.top, 8)
        .help("新建工作流")
    }

    private var ruleCreateButton: some View {
        Button {
            appState.ruleVM.startNewRule()
        } label: {
            if appState.isListCollapsed {
                Image(systemName: "bolt.badge.a")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.success)
                    .frame(width: 38, height: 38)
                    .background(Theme.success.opacity(0.12))
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                HStack(spacing: 8) {
                    Image(systemName: "bolt.badge.a")
                        .font(.system(size: 12, weight: .semibold))
                    Text("新建规则")
                        .font(.system(size: 12, weight: .semibold))
                    Spacer()
                }
                .foregroundStyle(Theme.success)
                .padding(.horizontal, 12)
                .frame(height: 38)
                .background(Theme.success.opacity(0.12))
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
        .buttonStyle(.plain)
        .padding(.horizontal, appState.isListCollapsed ? 0 : 8)
        .help("新建规则")
    }

    private var currentListTitle: String {
        if appState.currentPage == .home {
            return "会话"
        }
        return appState.currentPage.rawValue
    }

    private var currentListCount: Int {
        switch appState.currentPage {
        case .home:
            filteredAgentSessions.count
        case .devices:
            filteredDevices.count
        case .assets:
            filteredAssets.count
        case .rules:
            filteredWorkflows.count
        case .discussion:
            filteredDiscussions.count
        case .agents:
            filteredHostedAgentSessions.count + filteredLocalAgentProcesses.count
        case .tasks:
            filteredTasks.count
        case .settings:
            filteredSettingsCategories.count
        }
    }

    private var filteredAgentSessions: [AppAgentSession] {
        appState.agentVM.sessions.filter { session in
            matches([session.title] + session.messages.map(\.content))
        }
    }

    private var filteredDevices: [Device] {
        appState.deviceVM.devices.filter { device in
            let appValues = device.apps.flatMap { [$0.name, $0.bundleID, "\($0.pid)"] }
            let processValues = device.processes.flatMap { [$0.name, $0.command, $0.args, "\($0.pid)"] }
            return matches([device.name, device.platform] + appValues + processValues)
        }
    }

    private var filteredAssets: [AssetSummary] {
        appState.assetVM.filteredAssets.filter { asset in
            matches([
                asset.title,
                asset.originalPath,
                asset.managedPath,
                asset.sourceTitle,
                asset.kind.rawValue,
                asset.status.rawValue,
                asset.extensionName
            ] + asset.tags.map(\.name))
        }
    }

    private var filteredWorkflows: [Workflow] {
        appState.workflowVM.workflows.filter { workflow in
            let nodeValues = workflow.nodes.flatMap { [$0.title, $0.summary, $0.type.rawValue, $0.status.rawValue] }
            return matches([workflow.name, workflow.description, workflow.status.rawValue, workflow.source.rawValue] + nodeValues)
        }
    }

    private var filteredRules: [Rule] {
        appState.ruleVM.rules.filter { rule in
            matches([rule.name, rule.triggerSummary, rule.actionSummary])
        }
    }

    private var filteredDiscussions: [Discussion] {
        appState.discussionVM.discussions.filter { discussion in
            let participantValues = discussion.participants.flatMap { [$0.name, $0.role, $0.model ?? "", $0.provider ?? ""] }
            let messageValues = discussion.messages.map(\.content)
            return matches([discussion.topic, discussion.summary ?? ""] + participantValues + messageValues)
        }
    }

    private var filteredHostedAgentSessions: [HostedAgentSession] {
        appState.hostedAgentVM.sessions.filter { session in
            matches([
                session.id,
                session.executor,
                session.workdir,
                session.status.rawValue,
                "\(session.pid)",
                session.transcript
            ])
        }
    }

    private var filteredLocalAgentProcesses: [Device.RunningProcess] {
        localAgentProcesses.filter { process in
            matches([
                process.name,
                process.command,
                process.args,
                process.workingDir ?? "",
                "\(process.pid)"
            ])
        }
    }

    private var filteredTasks: [TaskRecord] {
        appState.taskVM.filteredTasks.filter { task in
            matches([
                task.name,
                task.status.rawValue,
                task.source.rawValue,
                task.deviceID ?? "",
                task.output ?? ""
            ])
        }
    }

    private var filteredSettingsCategories: [SettingsCategory] {
        SettingsCategory.allCases.filter { category in
            matches([category.rawValue, category.summary])
        }
    }

    private func matches(_ values: [String]) -> Bool {
        let query = listSearchText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !query.isEmpty else { return true }
        return values.contains { value in
            value.localizedCaseInsensitiveContains(query)
        }
    }

    private var localAgentProcesses: [Device.RunningProcess] {
        let processes = appState.deviceVM.devices.flatMap(\.processes)
        var managedPIDs = Set(appState.hostedAgentVM.sessions.map(\.pid).filter { $0 > 0 })
        var foundChild = true
        while foundChild {
            foundChild = false
            for process in processes where managedPIDs.contains(process.ppid) && !managedPIDs.contains(process.pid) {
                managedPIDs.insert(process.pid)
                foundChild = true
            }
        }

        let candidates = processes
            .filter(\.isAgent)
            .filter { !managedPIDs.contains($0.pid) }
            .filter(hasUsableAgentWorkdir)
            .filter { process in
                !(process.name == "node" && processes.contains { $0.ppid == process.pid && $0.isAgent })
            }
            .sorted {
                let left = ($0.workingDir?.isEmpty == false ? 0 : 1, $0.name.lowercased(), $0.pid)
                let right = ($1.workingDir?.isEmpty == false ? 0 : 1, $1.name.lowercased(), $1.pid)
                return left < right
            }
        var seenKeys: Set<String> = []
        var unique: [Device.RunningProcess] = []
        for process in candidates {
            let key = externalAgentKey(for: process)
            guard !seenKeys.contains(key) else { continue }
            seenKeys.insert(key)
            unique.append(process)
        }
        return unique
    }

    private var selectedExternalAgentProcess: Device.RunningProcess? {
        guard let selectedExternalAgentPID else { return nil }
        return localAgentProcesses.first { $0.pid == selectedExternalAgentPID }
    }

    private var agentSessionCreateButton: some View {
        Button {
            appState.agentVM.startNewSession()
        } label: {
            if appState.isListCollapsed {
                Image(systemName: "square.and.pencil")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.primary)
                    .frame(width: 38, height: 38)
                    .background(Theme.primarySoft)
                    .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            } else {
                HStack(spacing: 8) {
                    Image(systemName: "square.and.pencil")
                        .font(.system(size: 12, weight: .semibold))
                    Text("新建会话")
                        .font(.system(size: 12, weight: .semibold))
                    Spacer()
                }
                .foregroundStyle(Theme.primary)
                .padding(.horizontal, 12)
                .frame(height: 38)
                .background(Theme.primarySoft)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            }
        }
        .buttonStyle(.plain)
        .padding(.horizontal, appState.isListCollapsed ? 0 : 8)
        .padding(.top, 8)
        .help("新建会话")
    }

    @ViewBuilder
    private var detailColumn: some View {
        MainDetailSurface {
            detailContent
        }
    }

    @ViewBuilder
    private var detailContent: some View {
        switch appState.currentPage {
        case .home:
            AgentHomeView(appState: appState)
        case .devices:
            if let device = appState.deviceVM.selectedDevice {
                DeviceDetailView(
                    device: device,
                    apiClient: appState.apiClient,
                    onHostAgentProcess: startHostedAgentSession
                )
            } else {
                EmptyStateView(
                    icon: "desktopcomputer",
                    title: "选择一个设备",
                    message: "在左侧选择设备后查看实时指标、运行中的应用和进程操作。"
                )
            }
        case .assets:
            AssetCenterView(viewModel: appState.assetVM, onRequestAddSource: presentAssetSourceForm)
        case .rules:
            if appState.ruleVM.isCreatingNew {
                RuleChatView(viewModel: appState.ruleVM)
                    .task {
                        await appState.workflowVM.loadWorkflows()
                    }
            } else {
                WorkflowCanvasView(
                    viewModel: appState.workflowVM,
                    onDeleteWorkflow: { workflow in
                        pendingWorkflowDeletion = workflow
                    },
                    onRunWorkflowActions: { actions in
                        appState.applyAgentActions(actions)
                    }
                )
                .task {
                    await appState.workflowVM.loadWorkflows()
                }
            }
        case .discussion:
            if appState.discussionVM.isCreatingDiscussion || (appState.discussionVM.discussions.isEmpty && appState.discussionVM.selectedDiscussion == nil) {
                NewDiscussionView(
                    viewModel: appState.discussionVM,
                    apiClient: appState.apiClient
                ) {
                    appState.currentPage = .settings
                    appState.selectedSettingsCategory = .api
                }
            } else if let discussion = appState.discussionVM.selectedDiscussion {
                DiscussionChatView(discussion: discussion, appState: appState)
            } else {
                EmptyStateView(
                    icon: "bubble.left.and.bubble.right",
                    title: "选择一个讨论",
                    message: "在左侧选择讨论后查看协作过程、共识进度和执行方案。",
                    actionTitle: "新建讨论"
                ) {
                    appState.discussionVM.startNewDiscussion()
                }
            }
        case .agents:
            HostedAgentSessionsView(
                viewModel: appState.hostedAgentVM,
                selectedLocalAgentProcess: selectedExternalAgentProcess,
                onHostAgentProcess: startHostedAgentSession,
                onCreateNewSession: {
                    selectedExternalAgentPID = nil
                    appState.hostedAgentVM.beginNewSession()
                },
                onRefreshLocalAgents: {
                    await appState.deviceVM.loadDevices()
                }
            )
        case .tasks:
            if let task = appState.taskVM.selectedTask {
                TaskDetailView(task: task) {
                    await appState.taskVM.deleteTask(id: task.id)
                }
            } else {
                EmptyStateView(
                    icon: "clock.arrow.circlepath",
                    title: "选择一个任务",
                    message: "在左侧选择任务后查看执行状态、来源和日志输出。"
                )
            }
        case .settings:
            SettingsView(
                section: appState.selectedSettingsCategory,
                apiClient: appState.apiClient,
                serverManager: appState.serverManager
            ) { message, level in
                Task { @MainActor in
                    appState.showToast(message, level: level)
                }
            }
        }
    }

    private func startHostedAgentSession(from process: Device.RunningProcess) {
        let executor = executorID(for: process)
        let workdir = process.workingDir ?? ""
        selectedExternalAgentPID = nil
        appState.currentPage = .agents
        Task { @MainActor in
            if let session = await appState.hostedAgentVM.startSession(executor: executor, workdir: workdir) {
                appState.addNotification(
                    title: "已启动托管会话",
                    message: session.workdir.isEmpty ? "\(executor) · PID \(session.pid)" : session.workdir,
                    level: .info,
                    page: .agents
                )
            } else {
                appState.addNotification(
                    title: "托管会话启动失败",
                    message: appState.hostedAgentVM.errorMessage ?? "无法启动 \(executor)",
                    level: .error,
                    page: .agents
                )
            }
        }
    }

    private func executorID(for process: Device.RunningProcess) -> String {
        let value = "\(process.name) \(process.command) \(process.args)".lowercased()
        if value.contains("claude") {
            return "claude-code"
        }
        if value.contains("opencode") {
            return "opencode"
        }
        return "codex"
    }

    private func hasUsableAgentWorkdir(_ process: Device.RunningProcess) -> Bool {
        guard let workdir = process.workingDir?.trimmingCharacters(in: .whitespacesAndNewlines) else { return false }
        return !workdir.isEmpty && workdir != "/"
    }

    private func externalAgentKey(for process: Device.RunningProcess) -> String {
        let executor = executorID(for: process)
        let workdir = process.workingDir ?? ""
        return "\(executor)|\(URL(fileURLWithPath: workdir).standardizedFileURL.path)"
    }
}

enum MainWindowPersistentChromeHitTesting {
    static let usesAlignedOverlayChrome = true
    static let disablesChromeContainerHitTesting = false
    static let backgroundLayerAllowsHitTesting = false
    static let interactiveContentAllowsHitTesting = true
    static let windowWidthProbeAllowsHitTesting = false
}

private struct MainWindowPassThroughFrame<Content: View>: View {
    let alignment: Alignment
    private let content: () -> Content

    init(alignment: Alignment, @ViewBuilder content: @escaping () -> Content) {
        self.alignment = alignment
        self.content = content
    }

    var body: some View {
        Color.clear
            .allowsHitTesting(MainWindowPersistentChromeHitTesting.backgroundLayerAllowsHitTesting)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: alignment)
            .overlay(alignment: alignment) {
                content()
                    .allowsHitTesting(MainWindowPersistentChromeHitTesting.interactiveContentAllowsHitTesting)
            }
    }
}

private struct MainDetailSurface<Content: View>: View {
    private let content: () -> Content

    init(@ViewBuilder content: @escaping () -> Content) {
        self.content = content
    }

    var body: some View {
        content()
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Theme.workspace)
            .clipShape(RoundedRectangle(cornerRadius: Theme.columnSurfaceRadius, style: .continuous))
            .contentShape(RoundedRectangle(cornerRadius: Theme.columnSurfaceRadius, style: .continuous))
    }
}

private struct WindowControlButton: View {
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

private struct NotificationRow: View {
    let item: AppNotificationItem
    let onDelete: () -> Void
    let onTap: () -> Void

    var body: some View {
        Button(action: onTap) {
            HStack(alignment: .top, spacing: 10) {
                Image(systemName: item.level.icon)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(item.level.color)
                    .frame(width: 26, height: 26)
                    .background(item.level.color.opacity(0.1))
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 6) {
                        Text(item.title)
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.textPrimary)
                            .lineLimit(1)
                        Spacer(minLength: 0)
                        Text(item.createdAt, style: .time)
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.textTertiary)
                    }
                    Text(item.message)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(2)
                        .multilineTextAlignment(.leading)
                }
                .frame(maxWidth: .infinity, alignment: .leading)

                Button {
                    onDelete()
                } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(Theme.textTertiary)
                        .frame(width: 20, height: 20)
                        .background(Color.clear)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help("删除通知")
                .accessibilityLabel("删除通知")
            }
            .padding(10)
            .background(item.isRead ? Theme.raisedBackground : Theme.primarySoft.opacity(0.7))
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        }
        .buttonStyle(.plain)
        .contextMenu {
            Button(role: .destructive, action: onDelete) {
                Label("删除", systemImage: "trash")
            }
        }
    }
}

private struct AppToastBanner: View {
    let message: AppToastMessage
    let onDismiss: () -> Void

    var body: some View {
        HStack(alignment: .center, spacing: 10) {
            Image(systemName: message.level.icon)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(message.level.color)
                .frame(width: 28, height: 28)
                .background(message.level.color.opacity(0.11))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            Text(message.message)
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(3)
                .frame(maxWidth: .infinity, alignment: .leading)

            Button(action: onDismiss) {
                Image(systemName: "xmark")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(width: 24, height: 24)
                    .background(Theme.hoverBackground)
                    .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            }
            .buttonStyle(.plain)
            .help("关闭")
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .frame(maxWidth: 460, alignment: .leading)
        .background(Theme.panelBackground.opacity(0.98))
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(message.level.color.opacity(0.18), lineWidth: Theme.hairline)
        }
        .shadow(color: Theme.shadowColor(0.10), radius: 18, x: 0, y: 10)
    }
}

private struct AgentSessionListItem: View {
    let session: AppAgentSession
    let isSelected: Bool
    let isCollapsed: Bool
    let canDelete: Bool
    let onRename: (String) -> Void
    let onDelete: () -> Void
    @State private var isRenaming = false
    @State private var draftTitle = ""

    var body: some View {
        if isCollapsed {
            Image(systemName: session.messages.isEmpty ? "message" : "message.fill")
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
                .frame(width: 38, height: 38)
                .background(isSelected ? Theme.selectedBackground : Theme.panelBackground)
                .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
                .overlay {
                    RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                        .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
                }
                .help(session.title)
        } else {
            HStack(spacing: 10) {
                Image(systemName: session.messages.isEmpty ? "message" : "message.fill")
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
                    .frame(width: 30, height: 30)
                    .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.7))
                    .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                VStack(alignment: .leading, spacing: 4) {
                    if isRenaming {
                        LTTextInput("会话名称", text: $draftTitle, height: 24, onSubmit: commitRename)
                            .font(Theme.rowTitleFont())
                    } else {
                        Text(session.title)
                            .font(Theme.rowTitleFont())
                            .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                            .lineLimit(1)
                    }
                    Text(session.messages.isEmpty ? "空会话" : "\(session.messages.count) 条消息")
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                Spacer(minLength: 0)
                if !isRenaming {
                    Button {
                        draftTitle = session.title
                        isRenaming = true
                    } label: {
                        Image(systemName: "pencil")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.textTertiary)
                            .frame(width: 26, height: 26)
                            .background(Theme.hoverBackground.opacity(0.8))
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .help("重命名")
                } else {
                    Button(action: commitRename) {
                        Image(systemName: "checkmark")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.primary)
                            .frame(width: 26, height: 26)
                            .background(Theme.primarySoft)
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .help("保存名称")
                }
                if canDelete {
                    Button(action: onDelete) {
                        Image(systemName: "trash")
                            .font(.system(size: 11, weight: .medium))
                            .foregroundStyle(Theme.textTertiary)
                            .frame(width: 26, height: 26)
                            .background(Theme.hoverBackground.opacity(0.8))
                            .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .help("删除会话")
                }
            }
            .padding(.horizontal, 10)
            .frame(height: 56)
            .background(isSelected ? Theme.selectedBackground : Theme.panelBackground)
            .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
            .overlay {
                RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                    .stroke(isSelected ? Theme.primary.opacity(0.22) : Theme.separator, lineWidth: Theme.hairline)
            }
        }
    }

    private func commitRename() {
        onRename(draftTitle)
        isRenaming = false
    }
}

private struct SettingsCategoryListItem: View {
    let category: SettingsCategory
    let isSelected: Bool
    let isCollapsed: Bool

    var body: some View {
        HStack(spacing: isCollapsed ? 0 : 10) {
            Image(systemName: category.icon)
                .font(.system(size: 14, weight: isSelected ? .semibold : .regular))
                .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
                .frame(width: 30, height: 30)
                .background(isSelected ? Theme.primarySoft : Theme.hoverBackground.opacity(0.7))
                .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

            if !isCollapsed {
                VStack(alignment: .leading, spacing: 2) {
                    Text(category.rawValue)
                        .font(Theme.rowTitleFont())
                        .foregroundStyle(isSelected ? Theme.primary : Theme.textPrimary)
                        .lineLimit(1)
                    Text(category.summary)
                        .font(Theme.metadataFont())
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                Spacer(minLength: 0)
            }
        }
        .padding(.horizontal, isCollapsed ? 0 : 10)
        .frame(height: isCollapsed ? 42 : 52)
        .frame(maxWidth: .infinity, alignment: isCollapsed ? .center : .leading)
        .background(isSelected ? Theme.selectedBackground : Theme.panelBackground)
        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(isSelected ? Theme.primary.opacity(0.16) : Theme.separator, lineWidth: Theme.hairline)
        }
        .help(isCollapsed ? category.rawValue : "")
    }
}

private struct ListColumnEmptyState: View {
    let icon: String
    let title: String
    let message: String

    var body: some View {
        VStack(spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 16, weight: .medium))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 34, height: 34)
                .background(Theme.hoverBackground.opacity(0.8))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            Text(title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.textSecondary)
            Text(message)
                .font(Theme.metadataFont())
                .foregroundStyle(Theme.textTertiary)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 18)
        .frame(maxWidth: .infinity)
        .background(Theme.panelBackground.opacity(0.74))
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
        .overlay {
            RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous)
                .stroke(Theme.separator, lineWidth: Theme.hairline)
        }
    }
}

private struct ErrorBanner: View {
    let message: String
    let onDismiss: () -> Void

    var body: some View {
        HStack(spacing: 8) {
            Image(systemName: "exclamationmark.triangle.fill")
                .foregroundStyle(.orange)
            Text(message)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(2)
            Spacer()
            Button(action: onDismiss) {
                Image(systemName: "xmark")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.textTertiary)
            }
            .buttonStyle(.plain)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(Color.orange.opacity(0.08))
        .overlay {
            Rectangle()
                .stroke(Color.orange.opacity(0.24), lineWidth: Theme.hairline)
        }
    }
}
