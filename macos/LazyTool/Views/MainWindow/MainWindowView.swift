import SwiftUI
import AppKit

public struct MainWindowView: View {
    @Bindable public var appState: AppState
    @State private var isNotificationPanelVisible = false

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        ZStack {
            HStack(spacing: 8) {
                NavigationSidebar(appState: appState)
                listColumn
                detailColumn
                    .padding(.top, Theme.titlebarInsetHeight)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            .padding(.leading, 14)
            .padding(.top, 14)
            .padding(.bottom, 14)
            customTrafficLights
            chromeButton
            if isNotificationPanelVisible {
                notificationPanel
                    .padding(.top, 52)
                    .padding(.trailing, 18)
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
        .background {
            Theme.workspace
                .ignoresSafeArea()
        }
    }

    private var customTrafficLights: some View {
        HStack(spacing: 9) {
            WindowControlButton(color: Color(hex: 0xFF5F57), action: closeWindow)
            WindowControlButton(color: Color(hex: 0xFFBD2E), action: minimizeWindow)
            WindowControlButton(color: Color(hex: 0x28C840), action: zoomWindow)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .padding(.top, 26)
        .padding(.leading, 30)
    }

    private var chromeButton: some View {
        Button {
            withAnimation(.easeInOut(duration: 0.16)) {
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
                    .background(Theme.panelBackground.opacity(0.72))
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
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
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topTrailing)
        .padding(.top, 22)
        .padding(.trailing, 18)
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
                StatusPill("\(appState.notifications.count)", color: Theme.textTertiary)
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
                    ForEach(appState.notifications.prefix(6)) { item in
                        NotificationRow(item: item)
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
        .shadow(color: Color.black.opacity(0.08), radius: 16, x: 0, y: 10)
    }

    @ViewBuilder
    private var listColumn: some View {
        ListSidebar(
            title: currentListTitle,
            count: currentListCount,
            isCollapsed: $appState.isListCollapsed,
            isSearchVisible: appState.currentPage != .settings
        ) {
            switch appState.currentPage {
            case .devices:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(appState.deviceVM.devices) { device in
                            DeviceListItem(
                                device: device,
                                isSelected: appState.deviceVM.selectedDeviceID == device.id,
                                isCollapsed: appState.isListCollapsed
                            )
                            .onTapGesture {
                                appState.deviceVM.selectedDeviceID = device.id
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
            case .rules:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(appState.ruleVM.rules) { rule in
                            RuleListItem(
                                rule: rule,
                                isSelected: appState.ruleVM.selectedRuleID == rule.id,
                                isCollapsed: appState.isListCollapsed
                            )
                            .onTapGesture {
                                appState.ruleVM.selectedRuleID = rule.id
                                appState.ruleVM.isCreatingNew = false
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
            case .discussion:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(appState.discussionVM.discussions) { discussion in
                            DiscussionListItem(
                                discussion: discussion,
                                isSelected: appState.discussionVM.selectedDiscussionID == discussion.id,
                                isCollapsed: appState.isListCollapsed
                            )
                            .onTapGesture {
                                appState.discussionVM.selectedDiscussionID = discussion.id
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
            case .tasks:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(appState.taskVM.filteredTasks) { task in
                            TaskListItem(
                                task: task,
                                isSelected: appState.taskVM.selectedTaskID == task.id,
                                isCollapsed: appState.isListCollapsed
                            )
                            .onTapGesture {
                                appState.taskVM.selectedTaskID = task.id
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
            case .settings:
                ScrollView {
                    LazyVStack(spacing: 8) {
                        ForEach(SettingsCategory.allCases) { category in
                            SettingsCategoryListItem(
                                category: category,
                                isSelected: appState.selectedSettingsCategory == category,
                                isCollapsed: appState.isListCollapsed
                            )
                            .onTapGesture {
                                appState.selectedSettingsCategory = category
                            }
                        }
                    }
                    .padding(.vertical, 10)
                }
            }
        }
    }

    private var currentListTitle: String {
        appState.currentPage.rawValue
    }

    private var currentListCount: Int {
        switch appState.currentPage {
        case .devices:
            appState.deviceVM.devices.count
        case .rules:
            appState.ruleVM.rules.count
        case .discussion:
            appState.discussionVM.discussions.count
        case .tasks:
            appState.taskVM.filteredTasks.count
        case .settings:
            SettingsCategory.allCases.count
        }
    }

    @ViewBuilder
    private var detailColumn: some View {
        switch appState.currentPage {
        case .devices:
            if let device = appState.deviceVM.selectedDevice {
                DeviceDetailView(device: device, apiClient: appState.apiClient)
            } else {
                EmptyStateView(
                    icon: "desktopcomputer",
                    title: "选择一个设备",
                    message: "在左侧选择设备后查看实时指标、运行中的应用和进程操作。"
                )
            }
        case .rules:
            if appState.ruleVM.isCreatingNew {
                RuleChatView(viewModel: appState.ruleVM)
            } else if appState.ruleVM.selectedRule != nil {
                RuleChatView(viewModel: appState.ruleVM)
            } else {
                EmptyStateView(
                    icon: "bolt.fill",
                    title: "还没有规则",
                    message: "用自然语言描述自动化任务，系统会帮你生成可确认的规则。",
                    actionTitle: "创建第一条规则"
                ) {
                    appState.ruleVM.startNewRule()
                }
            }
        case .discussion:
            if let discussion = appState.discussionVM.selectedDiscussion {
                if discussion.status == .consensus || discussion.status == .executed {
                    ExecutionPanel(discussion: discussion, appState: appState)
                } else {
                    DiscussionChatView(discussion: discussion)
                }
            } else {
                EmptyStateView(
                    icon: "bubble.left.and.bubble.right",
                    title: "选择一个讨论",
                    message: "在左侧选择讨论后查看协作过程、共识进度和执行方案。"
                )
            }
        case .tasks:
            if let task = appState.taskVM.selectedTask {
                TaskDetailView(task: task)
            } else {
                EmptyStateView(
                    icon: "clock.arrow.circlepath",
                    title: "选择一个任务",
                    message: "在左侧选择任务后查看执行状态、来源和日志输出。"
                )
            }
        case .settings:
            SettingsView(section: appState.selectedSettingsCategory, apiClient: appState.apiClient)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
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

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: item.level.icon)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(item.level.color)
                .frame(width: 26, height: 26)
                .background(item.level.color.opacity(0.1))
                .clipShape(RoundedRectangle(cornerRadius: 7, style: .continuous))
            VStack(alignment: .leading, spacing: 3) {
                Text(item.title)
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                    .lineLimit(1)
                Text(item.message)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
                    .lineLimit(2)
            }
            Spacer(minLength: 0)
        }
        .padding(10)
        .background(item.isRead ? Theme.raisedBackground : Theme.primarySoft.opacity(0.7))
        .clipShape(RoundedRectangle(cornerRadius: Theme.cardRadius, style: .continuous))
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
