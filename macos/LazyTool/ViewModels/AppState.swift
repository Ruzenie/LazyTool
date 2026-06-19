import SwiftUI

public enum NavigationPage: String, CaseIterable {
    case home = "首页"
    case devices = "设备监控"
    case assets = "资产中心"
    case rules = "工作流"
    case discussion = "讨论室"
    case agents = "Agent 会话"
    case tasks = "任务历史"
    case settings = "设置"

    public var icon: String {
        switch self {
        case .home: return "sparkles"
        case .devices: return "desktopcomputer"
        case .assets: return "shippingbox"
        case .rules: return "point.3.connected.trianglepath.dotted"
        case .discussion: return "bubble.left.and.bubble.right"
        case .agents: return "terminal"
        case .tasks: return "clock.arrow.circlepath"
        case .settings: return "gearshape"
        }
    }
}

public enum SettingsCategory: String, CaseIterable, Identifiable {
    case general = "通用"
    case api = "AI 模型"
    case agentLibrary = "Agent 库"
    case backend = "后端"
    case notifications = "通知"
    case about = "关于"

    public var id: String { rawValue }

    public var icon: String {
        switch self {
        case .general: return "gear"
        case .api: return "cpu"
        case .agentLibrary: return "person.2.badge.gearshape"
        case .backend: return "server.rack"
        case .notifications: return "bell"
        case .about: return "info.circle"
        }
    }

    public var summary: String {
        switch self {
        case .general: return "启动与自动化"
        case .api: return "提供商配置与驱动模型"
        case .agentLibrary: return "启用、停用和自定义 Agent"
        case .backend: return "服务端口、日志与研究预算"
        case .notifications: return "系统、Telegram、Webhook"
        case .about: return "版本与运行信息"
        }
    }
}

public enum AppNotificationLevel {
    case info
    case success
    case warning
    case error

    public var icon: String {
        switch self {
        case .info: return "bell"
        case .success: return "checkmark.circle.fill"
        case .warning: return "exclamationmark.triangle.fill"
        case .error: return "xmark.octagon.fill"
        }
    }

    public var color: Color {
        switch self {
        case .info: return Theme.primary
        case .success: return Theme.success
        case .warning: return Theme.warning
        case .error: return Theme.danger
        }
    }

    public var notificationCategory: String {
        switch self {
        case .info: return "info"
        case .success: return "success"
        case .warning: return "warning"
        case .error: return "error"
        }
    }
}

public enum AppInitializationState: Equatable {
    case starting
    case backendError(String)
    case needsAPIConfiguration
    case loadingWorkspace
    case ready
}

public struct AppNotificationItem: Identifiable {
    public let id = UUID()
    public let title: String
    public let message: String
    public let createdAt: Date
    public let level: AppNotificationLevel
    public var isRead: Bool
    public let page: NavigationPage?
    public let action: (() -> Void)?

    public init(
        title: String,
        message: String,
        createdAt: Date = Date(),
        level: AppNotificationLevel,
        isRead: Bool = false,
        page: NavigationPage? = nil,
        action: (() -> Void)? = nil
    ) {
        self.title = title
        self.message = message
        self.createdAt = createdAt
        self.level = level
        self.isRead = isRead
        self.page = page
        self.action = action
    }
}

public struct AppToastMessage: Identifiable, Equatable {
    public let id = UUID()
    public let message: String
    public let createdAt: Date
    public let level: AppNotificationLevel
}

@Observable
public final class AppState {
    public var currentPage: NavigationPage = .home
    public var isNavCollapsed = false
    public var isListCollapsed = false
    /// The user's intended list-sidebar state, kept across automatic
    /// compact-width collapses so widening the window restores their choice.
    public var preferredListExpanded = true
    public var serverState: ServerState = .idle
    public var initializationState: AppInitializationState = .starting
    public var selectedSettingsCategory: SettingsCategory = .general
    public var notifications: [AppNotificationItem] = []
    public var toastMessages: [AppToastMessage] = []
    private var hasStartedBootstrap = false

    public var unreadNotificationCount: Int {
        notifications.filter { !$0.isRead }.count
    }

    public let serverManager: GoServerManager
    public let apiClient: APIClient
    public let eventClient: BackendEventClient
    public let deviceVM: DeviceViewModel
    public let workflowVM: WorkflowViewModel
    public let discussionVM: DiscussionViewModel
    public let hostedAgentVM: HostedAgentSessionViewModel
    public let taskVM: TaskViewModel
    public let agentVM: AppAgentViewModel
    public let assetVM: AssetViewModel
    public let ruleVM: RuleViewModel

    public init() {
        let execURL = Bundle.main.executableURL!
        let contentsDir = execURL.deletingLastPathComponent().deletingLastPathComponent()
        let resourceDir = contentsDir.appendingPathComponent("Resources").path

        let binaryPath: String
        let serverPath = resourceDir + "/lazy-tool-server"
        if FileManager.default.fileExists(atPath: serverPath) {
            binaryPath = serverPath
        } else {
            binaryPath = "/Users/ruzenie/code/偷懒工具/macos/LazyTool/Resources/lazy-tool-server"
        }

        let bundledConfigPath = resourceDir + "/configs/server.yaml"
        let bundledRulesPath = resourceDir + "/configs/rules.yaml"
        let userConfigDir = Self.userConfigDirectory()
        let configPath = userConfigDir.appendingPathComponent("server.yaml").path
        let rulesPath = userConfigDir.appendingPathComponent("rules.yaml").path
        let dataDir = Self.userDataDirectory()
        Self.prepareUserConfig(
            bundledConfigPath: bundledConfigPath,
            bundledRulesPath: bundledRulesPath,
            configPath: configPath,
            rulesPath: rulesPath,
            dataDir: dataDir.path
        )

        var args: [String] = []
        if FileManager.default.fileExists(atPath: configPath) {
            args += ["--config", configPath, "--rules", rulesPath]
        }

        // Debug: write paths to temp file
        let debug = "exec: \(execURL.path)\nresource: \(resourceDir)\nbinary: \(binaryPath)\nexists: \(FileManager.default.fileExists(atPath: binaryPath))\nconfig: \(configPath)\nconfigExists: \(FileManager.default.fileExists(atPath: configPath))\nargs: \(args)\n"
        try? debug.write(toFile: "/tmp/lazytool-debug.txt", atomically: true, encoding: .utf8)

        let endpoint: BackendEndpoint
        do {
            endpoint = try BackendEndpoint.packagedIPC()
        } catch {
            fatalError("Unable to create LazyTool IPC endpoint: \(error.localizedDescription)")
        }

        let transport: BackendTransport
        if let socketPath = endpoint.socketPath {
            transport = UnixSocketBackendTransport(socketPath: socketPath)
        } else {
            transport = HTTPBackendTransport(baseURL: URL(string: endpoint.baseURL)!)
        }

        serverManager = GoServerManager(
            binaryPath: binaryPath,
            arguments: args,
            preferredWorkingDirectoryPath: dataDir.path,
            endpoint: endpoint
        )
        apiClient = APIClient(baseURL: endpoint.baseURL, transport: transport, authToken: endpoint.authToken)
        eventClient = BackendEventClient(transport: transport, authToken: endpoint.authToken)
        deviceVM = DeviceViewModel(apiClient: apiClient)
        workflowVM = WorkflowViewModel(apiClient: apiClient)
        discussionVM = DiscussionViewModel(apiClient: apiClient)
        hostedAgentVM = HostedAgentSessionViewModel(apiClient: apiClient)
        taskVM = TaskViewModel(apiClient: apiClient)
        agentVM = AppAgentViewModel(apiClient: apiClient)
        assetVM = AssetViewModel(apiClient: apiClient)
        ruleVM = RuleViewModel(apiClient: apiClient)
    }

    public func bootstrapIfNeeded() async {
        guard !hasStartedBootstrap else { return }
        hasStartedBootstrap = true
        await bootstrap()
    }

    public func bootstrap() async {
        initializationState = .starting
        NotificationManager.shared.requestPermission()
        NotificationManager.shared.onNotificationTapped = { [weak self] page in
            if let navPage = NavigationPage(rawValue: page) {
                self?.currentPage = navPage
            }
        }

        do {
            try await serverManager.start()
            serverState = .running
            addNotification(title: "后端已启动", message: "LazyTool 服务正在运行。", level: .success)
            eventClient.connect()
            eventClient.onDeviceUpdate = { [weak self] device in
                guard let self else { return }
                let change = self.deviceVM.updateDevice(device)
                switch change {
                case .cameOnline:
                    self.addNotification(
                        title: "设备上线",
                        message: device.name,
                        level: .success,
                        page: .devices
                    )
                case .wentOffline:
                    self.addNotification(
                        title: "设备离线",
                        message: device.name,
                        level: .warning,
                        page: .devices
                    )
                case .unchanged:
                    break
                }
            }
            eventClient.onTaskCompleted = { [weak self] task in
                guard let self else { return }
                self.taskVM.addTask(task)
                switch task.status {
                case .failed:
                    self.addNotification(
                        title: "任务执行失败",
                        message: task.name,
                        level: .error,
                        page: .tasks
                    )
                case .success:
                    self.addNotification(
                        title: "任务执行成功",
                        message: task.name,
                        level: .success,
                        page: .tasks
                    )
                default:
                    break
                }
            }
            eventClient.onWorkflowRunCompleted = { [weak self] run in
                guard let self else { return }
                let level: AppNotificationLevel = run.status == .succeeded ? .success : .error
                let title = run.status == .succeeded ? "工作流运行成功" : "工作流运行失败"
                self.addNotification(
                    title: title,
                    message: "\(run.trigger) · \(run.id)",
                    level: level,
                    page: .rules
                )
            }
            eventClient.onAutomationExecuted = { [weak self] event in
                guard let self else { return }
                let level: AppNotificationLevel = event.status == "success" ? .success : .error
                let title = event.status == "success" ? "自动化动作已执行" : "自动化动作执行失败"
                self.addNotification(
                    title: title,
                    message: event.summary,
                    level: level,
                    page: .home
                )
            }
            eventClient.onUIAction = { [weak self] event in
                Task { @MainActor in
                    guard let self else { return }
                    UIActionService().handle(event, appState: self)
                }
            }
            eventClient.onAgentSessionEvent = { [weak self] event in
                Task { @MainActor in
                    self?.hostedAgentVM.applyEvent(event)
                    if event.type == "agent.completed" {
                        self?.addNotification(
                            title: "托管会话已完成",
                            message: event.sessionID,
                            level: .success,
                            page: .agents
                        )
                    } else if event.type == "agent.failed" {
                        self?.addNotification(
                            title: "托管会话失败",
                            message: event.sessionID,
                            level: .error,
                            page: .agents
                        )
                    }
                }
            }
            try await refreshInitializationGate()
        } catch {
            serverState = .error
            initializationState = .backendError(error.localizedDescription)
            addNotification(title: "后端启动失败", message: error.localizedDescription, level: .error)
        }
    }

    @MainActor
    public func retryBootstrap() async {
        hasStartedBootstrap = false
        initializationState = .starting
        await bootstrapIfNeeded()
    }

    @MainActor
    public func refreshInitializationGate() async throws {
        guard serverState == .running else {
            initializationState = .backendError("后端服务未运行。")
            return
        }

        do {
            let providers = try await apiClient.fetchProviders()
            let hasUsableProvider = providers.contains { provider in
                provider.available && provider.apiKeyConfigured && !provider.defaultModel.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            }
            if !hasUsableProvider {
                initializationState = .needsAPIConfiguration
                return
            }
            initializationState = .loadingWorkspace
            await loadWorkspaceData()
            initializationState = .ready
        } catch {
            initializationState = .backendError(error.localizedDescription)
            throw error
        }
    }

    @MainActor
    private func loadWorkspaceData() async {
        await deviceVM.loadDevices()
        await taskVM.loadTasks()
        await workflowVM.loadWorkflows()
        await discussionVM.loadSessions()
        await hostedAgentVM.loadSessions()
    }

    public func addNotification(
        title: String,
        message: String,
        level: AppNotificationLevel = .info,
        page: NavigationPage? = nil,
        action: (() -> Void)? = nil,
        sendSystemNotification: Bool = true
    ) {
        notifications.insert(
            AppNotificationItem(
                title: title,
                message: message,
                createdAt: Date(),
                level: level,
                isRead: false,
                page: page,
                action: action
            ),
            at: 0
        )
        if notifications.count > 50 {
            notifications.removeLast(notifications.count - 50)
        }
        if sendSystemNotification {
            var userInfo: [String: String] = [:]
            if let page {
                userInfo["page"] = page.rawValue
            }
            NotificationManager.shared.sendNotification(
                title: title,
                body: message,
                category: level.notificationCategory,
                userInfo: userInfo
            )
        }
    }

    public func markNotificationsRead() {
        for index in notifications.indices {
            notifications[index].isRead = true
        }
    }

    public func removeNotification(id: UUID) {
        notifications.removeAll { $0.id == id }
    }

    public func clearNotifications() {
        notifications.removeAll()
    }

    @MainActor
    public func showToast(
        _ message: String,
        level: AppNotificationLevel = .info,
        autoDismissAfter seconds: Double = 4.0
    ) {
        let toast = AppToastMessage(message: message, createdAt: Date(), level: level)
        toastMessages.insert(toast, at: 0)
        if toastMessages.count > 3 {
            toastMessages.removeLast(toastMessages.count - 3)
        }

        Task { [weak self, id = toast.id] in
            try? await Task.sleep(for: .seconds(seconds))
            await MainActor.run {
                self?.dismissToast(id)
            }
        }
    }

    @MainActor
    public func dismissToast(_ id: UUID) {
        toastMessages.removeAll { $0.id == id }
    }

    @MainActor
    public func addProvider(name: String, apiKey: String, baseURL: String, defaultModel: String, kind: ProviderKind = .text) async {
        do {
            _ = try await apiClient.createProvider(ProviderConfigPayload(
                name: name,
                kind: kind,
                apiKey: apiKey,
                baseURL: baseURL,
                defaultModel: defaultModel,
                protocol: kind.rawValue,
                models: [defaultModel],
                setAsAgentDefault: false
            ))
            addNotification(
                title: "Provider 已添加",
                message: name,
                level: .success,
                page: .settings,
                sendSystemNotification: false
            )
        } catch {
            addNotification(
                title: "添加 Provider 失败",
                message: error.localizedDescription,
                level: .error,
                page: .settings,
                sendSystemNotification: false
            )
        }
    }

    @MainActor
    public func applyAgentActions(_ actions: [AppAgentAction]) {
        guard !actions.isEmpty else { return }
        var executed: [String] = []
        for action in actions {
            switch action.type {
            case "navigate":
                if let page = navigationPage(from: action.target) {
                    currentPage = page
                    executed.append("打开\(page.rawValue)")
                }
            case "open_settings":
                currentPage = .settings
                if let category = settingsCategory(from: action.target) {
                    selectedSettingsCategory = category
                    executed.append("打开\(category.rawValue)")
                }
            case "start_rule":
                currentPage = .rules
                Task { await workflowVM.loadWorkflows() }
                executed.append("进入工作流")
            case "edit_workflow_draft":
                if let workflow = Self.decodeWorkflowDraft(action.payload["workflow_json"]) {
                    currentPage = .rules
                    Task {
                        await workflowVM.createWorkflow(from: workflow)
                    }
                    executed.append("打开工作流草案")
                }
            case "start_discussion":
                currentPage = .discussion
                let topic = action.payload["topic"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                if topic.isEmpty {
                    discussionVM.startNewDiscussion()
                    executed.append("进入新建讨论")
                } else {
                    let maxRounds = Self.agentActionInt(action.payload["max_rounds"], defaultValue: 3, min: 2, max: 8)
                    Task {
                        await discussionVM.createDefaultDiscussion(topic: topic, maxRounds: maxRounds)
                    }
                    executed.append("创建讨论")
                }
            case "open_discussion_session":
                currentPage = .discussion
                if let sessionID = action.payload["session_id"]?.trimmingCharacters(in: .whitespacesAndNewlines),
                   !sessionID.isEmpty {
                    Task {
                        await discussionVM.revealDiscussionSession(id: sessionID)
                    }
                    executed.append("打开讨论")
                }
            case "kill_process":
                if let pidText = action.payload["pid"], let pid = Int(pidText) {
                    let force = action.payload["force"] == "true"
                    Task {
                        do {
                            try await apiClient.killProcess(pid: pid, force: force)
                            await deviceVM.loadDevices()
                            addNotification(
                                title: "已发送进程终止",
                                message: "PID \(pid)",
                                level: .warning,
                                page: .devices
                            )
                        } catch {
                            addNotification(
                                title: "进程终止失败",
                                message: error.localizedDescription,
                                level: .error,
                                page: .devices
                            )
                        }
                    }
                    executed.append("终止 PID \(pid)")
                }
            case "run_executor":
                let executor = action.payload["executor"] ?? "codex"
                let prompt = action.payload["prompt"] ?? ""
                let workdir = action.payload["workdir"] ?? ""
                let mode = action.payload["mode"] ?? "terminal"
                if !prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    Task {
                        do {
                            let session = try await apiClient.startAgentSession(
                                executor: executor,
                                workdir: workdir,
                                prompt: prompt,
                                mode: mode
                            )
                            hostedAgentVM.select(session)
                            currentPage = .agents
                            addNotification(
                                title: "已启动 \(executor)",
                                message: session.workdir.isEmpty ? "托管会话 \(session.id)" : session.workdir,
                                level: .info,
                                page: .agents
                            )
                        } catch {
                            addNotification(
                                title: "\(executor) 启动失败",
                                message: error.localizedDescription,
                                level: .error,
                                page: .agents
                            )
                        }
                    }
                    executed.append("启动 \(executor) 托管会话")
                }
            case "notify":
                let rawTitle = action.payload["title"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let rawMessage = action.payload["message"]?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                let title = rawTitle.isEmpty ? "工作流通知" : rawTitle
                if !rawMessage.isEmpty {
                    addNotification(
                        title: title,
                        message: rawMessage,
                        level: Self.notificationLevel(from: action.payload["level"]),
                        page: currentPage
                    )
                    executed.append(title)
                }
            case "refresh":
                refreshAgentTarget(action.target)
                if let target = action.target {
                    executed.append("刷新\(target)")
                }
            case "automation_request":
                executed.append("准备外部动作")
            default:
                break
            }
        }
        if !executed.isEmpty {
            addNotification(
                title: "应用驱动 AI 已执行",
                message: executed.joined(separator: "、"),
                level: .info,
                page: currentPage
            )
        }
    }

    @MainActor
    public func confirmStartDiscussion(messageID: UUID, action: AppAgentAction) async {
        guard action.type == "start_discussion" else { return }
        if let response = await agentVM.confirmDiscussionStart(messageID: messageID, action: action) {
            applyAgentActions(response.actions.filter { $0.type == "open_discussion_session" })
        }
    }

    @MainActor
    public func prepareAutomationPreview(messageID: UUID, action: AppAgentAction) async {
        if let current = agentVM.automationState(messageID: messageID, action: action) {
            let canRetryPreview = current.status == .failed && current.preview == nil && current.receipt == nil
            guard canRetryPreview || current.status == .cancelled else { return }
        }
        if let preview = action.automationPreview {
            agentVM.setAutomationState(
                AppAgentAutomationState(
                    status: .ready,
                    preview: preview,
                    receipt: nil,
                    error: nil,
                    rememberForLowRisk: false
                ),
                messageID: messageID,
                action: action
            )
            return
        }
        agentVM.setAutomationState(
            AppAgentAutomationState(
                status: .previewing,
                preview: nil,
                receipt: nil,
                error: nil,
                rememberForLowRisk: false
            ),
            messageID: messageID,
            action: action
        )
        do {
            let preview = try await apiClient.createAutomationPreview(from: action)
            agentVM.setAutomationState(
                AppAgentAutomationState(
                    status: .ready,
                    preview: preview,
                    receipt: nil,
                    error: nil,
                    rememberForLowRisk: false
                ),
                messageID: messageID,
                action: action
            )
        } catch {
            agentVM.setAutomationState(
                AppAgentAutomationState(
                    status: .failed,
                    preview: nil,
                    receipt: nil,
                    error: error.localizedDescription,
                    rememberForLowRisk: false
                ),
                messageID: messageID,
                action: action
            )
        }
    }

    @MainActor
    public func executeAutomation(messageID: UUID, action: AppAgentAction, rememberForLowRisk: Bool) async {
        guard let current = agentVM.automationState(messageID: messageID, action: action),
              current.status == .ready,
              let preview = current.preview else { return }
        agentVM.setAutomationState(
            AppAgentAutomationState(
                status: .executing,
                preview: preview,
                receipt: nil,
                error: nil,
                rememberForLowRisk: rememberForLowRisk
            ),
            messageID: messageID,
            action: action
        )
        do {
            let receipt = try await apiClient.executeAutomation(
                previewID: preview.id,
                rememberForLowRisk: rememberForLowRisk
            )
            updateAutomationExecutionState(
                messageID: messageID,
                action: action,
                preview: preview,
                receipt: receipt,
                error: receipt.error,
                rememberForLowRisk: rememberForLowRisk
            )
        } catch let APIClientError.automationReceipt(receipt, message) {
            updateAutomationExecutionState(
                messageID: messageID,
                action: action,
                preview: preview,
                receipt: receipt,
                error: message.isEmpty ? receipt.error : message,
                rememberForLowRisk: rememberForLowRisk
            )
        } catch {
            agentVM.setAutomationState(
                AppAgentAutomationState(
                    status: .failed,
                    preview: preview,
                    receipt: nil,
                    error: error.localizedDescription,
                    rememberForLowRisk: rememberForLowRisk
                ),
                messageID: messageID,
                action: action
            )
        }
    }

    @MainActor
    private func updateAutomationExecutionState(
        messageID: UUID,
        action: AppAgentAction,
        preview: AutomationPreview,
        receipt: AutomationReceipt,
        error: String?,
        rememberForLowRisk: Bool
    ) {
        let succeeded = receipt.status == "success"
        agentVM.setAutomationState(
            AppAgentAutomationState(
                status: succeeded ? .success : .failed,
                preview: preview,
                receipt: receipt,
                error: error,
                rememberForLowRisk: rememberForLowRisk
            ),
            messageID: messageID,
            action: action
        )
        addNotification(
            title: succeeded ? "外部动作已执行" : "外部动作执行失败",
            message: receipt.summary,
            level: succeeded ? .success : .error
        )
    }

    private func navigationPage(from target: String?) -> NavigationPage? {
        switch target?.lowercased() {
        case .some("home"): return .home
        case .some("devices"): return .devices
        case .some("assets"), .some("asset-center"), .some("asset_library"), .some("asset-library"): return .assets
        case .some("rules"), .some("workflows"), .some("workflow"): return .rules
        case .some("discussion"): return .discussion
        case .some("agents"), .some("agent-sessions"): return .agents
        case .some("tasks"): return .tasks
        case .some("settings"): return .settings
        default: return nil
        }
    }

    private func settingsCategory(from target: String?) -> SettingsCategory? {
        switch target?.lowercased() {
        case .some("general"): return .general
        case .some("api"): return .api
        case .some("agent-library"), .some("agent_library"), .some("agents-library"), .some("agents_library"), .some("agentlib"): return .agentLibrary
        case .some("backend"): return .backend
        case .some("notifications"): return .notifications
        case .some("about"): return .about
        default: return nil
        }
    }

    private func refreshAgentTarget(_ target: String?) {
        switch target?.lowercased() {
        case .some("devices"):
            Task { await deviceVM.loadDevices() }
        case .some("tasks"):
            Task { await taskVM.loadTasks() }
        case .some("agents"), .some("agent-sessions"):
            Task { await hostedAgentVM.loadSessions() }
        default:
            break
        }
    }

    private static func agentActionInt(_ value: String?, defaultValue: Int, min: Int, max: Int) -> Int {
        guard let value, let parsed = Int(value.trimmingCharacters(in: .whitespacesAndNewlines)) else {
            return defaultValue
        }
        return Swift.max(min, Swift.min(max, parsed))
    }

    private static func notificationLevel(from value: String?) -> AppNotificationLevel {
        switch value?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case .some("success"): return .success
        case .some("warning"), .some("warn"): return .warning
        case .some("error"), .some("danger"): return .error
        default: return .info
        }
    }

    private static func decodeWorkflowDraft(_ json: String?) -> Workflow? {
        guard let json, let data = json.data(using: .utf8) else { return nil }
        return try? JSONDecoder.lazyTool.decode(Workflow.self, from: data)
    }

    public func shutdown() {
        eventClient.disconnect()
        serverManager.stop()
    }

    deinit {
        shutdown()
    }

    private static func userConfigDirectory() -> URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return base.appendingPathComponent("LazyTool/configs", isDirectory: true)
    }

    private static func userDataDirectory() -> URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? FileManager.default.temporaryDirectory
        return base.appendingPathComponent("LazyTool/data", isDirectory: true)
    }

    private static func prepareUserConfig(
        bundledConfigPath: String,
        bundledRulesPath: String,
        configPath: String,
        rulesPath: String,
        dataDir: String
    ) {
        let fileManager = FileManager.default
        let configURL = URL(fileURLWithPath: configPath)
        try? fileManager.createDirectory(at: configURL.deletingLastPathComponent(), withIntermediateDirectories: true)
        try? fileManager.createDirectory(at: URL(fileURLWithPath: dataDir), withIntermediateDirectories: true)
        if !fileManager.fileExists(atPath: configPath),
           fileManager.fileExists(atPath: bundledConfigPath) {
            try? fileManager.copyItem(atPath: bundledConfigPath, toPath: configPath)
        }
        Self.ensureUserConfigDataDir(configPath: configPath, dataDir: dataDir)
        if !fileManager.fileExists(atPath: rulesPath),
           fileManager.fileExists(atPath: bundledRulesPath) {
            try? fileManager.copyItem(atPath: bundledRulesPath, toPath: rulesPath)
        }
    }

    private static func ensureUserConfigDataDir(configPath: String, dataDir: String) {
        guard var content = try? String(contentsOfFile: configPath, encoding: .utf8) else {
            return
        }
        let escapedDataDir = dataDir.replacingOccurrences(of: "\"", with: "\\\"")
        let dataDirLine = "\(serverChildIndent(in: content))data_dir: \"\(escapedDataDir)\""
        if let range = content.range(of: #"(?m)^([ \t]*data_dir:\s*).*$"#, options: .regularExpression) {
            content.replaceSubrange(range, with: dataDirLine)
        } else if let serverRange = content.range(of: #"(?m)^server:\s*$"#, options: .regularExpression) {
            content.insert(contentsOf: "\n\(dataDirLine)", at: serverRange.upperBound)
        } else {
            content = "server:\n\(dataDirLine)\n" + content
        }
        try? content.write(toFile: configPath, atomically: true, encoding: .utf8)
    }

    private static func serverChildIndent(in content: String) -> String {
        guard let serverRange = content.range(of: #"(?m)^server:\s*$"#, options: .regularExpression) else {
            return "    "
        }
        let tail = content[serverRange.upperBound...]
        if let childRange = tail.range(of: #"(?m)^[ \t]+\S+:"#,
                                       options: .regularExpression) {
            let line = String(tail[childRange])
            return String(line.prefix { $0 == " " || $0 == "\t" })
        }
        return "    "
    }
}
