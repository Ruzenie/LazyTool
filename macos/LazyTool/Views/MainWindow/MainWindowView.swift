import SwiftUI

public struct MainWindowView: View {
    @Bindable public var appState: AppState

    public init(appState: AppState) {
        self.appState = appState
    }

    public var body: some View {
        HStack(spacing: 0) {
            NavigationSidebar(appState: appState)
            Divider()
            listColumn
            Divider()
            detailColumn
        }
        .background(Theme.background)
    }

    @ViewBuilder
    private var listColumn: some View {
        ListSidebar(isCollapsed: $appState.isListCollapsed) {
            switch appState.currentPage {
            case .devices:
                ScrollView {
                    LazyVStack(spacing: 4) {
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
                    .padding(.vertical, 8)
                }
            case .rules:
                ScrollView {
                    LazyVStack(spacing: 4) {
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
                    .padding(.vertical, 8)
                }
            case .discussion:
                ScrollView {
                    LazyVStack(spacing: 4) {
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
                    .padding(.vertical, 8)
                }
            case .tasks:
                ScrollView {
                    LazyVStack(spacing: 4) {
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
                    .padding(.vertical, 8)
                }
            case .settings:
                EmptyView()
            }
        }
    }

    @ViewBuilder
    private var detailColumn: some View {
        switch appState.currentPage {
        case .devices:
            if let device = appState.deviceVM.selectedDevice {
                DeviceDetailView(device: device)
            } else {
                Text("选择一个设备查看详情")
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        case .rules:
            if appState.ruleVM.isCreatingNew {
                RuleChatView(viewModel: appState.ruleVM)
            } else if appState.ruleVM.selectedRule != nil {
                RuleChatView(viewModel: appState.ruleVM)
            } else {
                VStack(spacing: 16) {
                    Text("还没有规则").foregroundStyle(Theme.textTertiary)
                    Button("创建第一条规则") { appState.ruleVM.startNewRule() }
                        .buttonStyle(.borderedProminent).tint(Theme.primary)
                }
                .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        case .discussion:
            if let discussion = appState.discussionVM.selectedDiscussion {
                if discussion.status == .consensus || discussion.status == .executed {
                    ExecutionPanel(discussion: discussion, appState: appState)
                } else {
                    DiscussionChatView(discussion: discussion)
                }
            } else {
                Text("选择或创建一个讨论")
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        case .tasks:
            if let task = appState.taskVM.selectedTask {
                TaskDetailView(task: task)
            } else {
                Text("选择一个任务查看详情")
                    .foregroundStyle(Theme.textTertiary)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            }
        case .settings:
            SettingsView()
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}
