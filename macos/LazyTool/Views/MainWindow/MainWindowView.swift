import SwiftUI

public struct MainWindowView: View {
    @Bindable public var appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        HStack(spacing: 0) {
            NavigationSidebar(appState: appState)
            Rectangle()
                .fill(Theme.separator)
                .frame(width: Theme.hairline)
            listColumn
            Rectangle()
                .fill(Theme.separator)
                .frame(width: Theme.hairline)
            detailColumn
        }
        .background(Theme.workspace)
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
                EmptyView()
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
            0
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
            SettingsView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}
