import SwiftUI

public enum NavigationPage: String, CaseIterable {
    case devices = "设备监控"
    case rules = "规则管理"
    case discussion = "讨论室"
    case tasks = "任务历史"
    case settings = "设置"

    public var icon: String {
        switch self {
        case .devices: return "desktopcomputer"
        case .rules: return "list.bullet.rectangle"
        case .discussion: return "bubble.left.and.bubble.right"
        case .tasks: return "clock.arrow.circlepath"
        case .settings: return "gearshape"
        }
    }
}

public enum SettingsCategory: String, CaseIterable, Identifiable {
    case general = "通用设置"
    case api = "API 设置"
    case backend = "后端服务"
    case notifications = "通知设置"
    case about = "关于"

    public var id: String { rawValue }

    public var icon: String {
        switch self {
        case .general: return "slider.horizontal.3"
        case .api: return "network"
        case .backend: return "server.rack"
        case .notifications: return "bell"
        case .about: return "info.circle"
        }
    }

    public var summary: String {
        switch self {
        case .general: return "启动与界面偏好"
        case .api: return "模型提供商与可用模型"
        case .backend: return "服务端口与日志"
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
}

public struct AppNotificationItem: Identifiable {
    public let id = UUID()
    public let title: String
    public let message: String
    public let createdAt: Date
    public let level: AppNotificationLevel
    public var isRead: Bool
}

@Observable
public final class AppState {
    public var currentPage: NavigationPage = .devices
    public var isNavCollapsed = false
    public var isListCollapsed = false
    public var serverState: ServerState = .idle
    public var selectedSettingsCategory: SettingsCategory = .general
    public var notifications: [AppNotificationItem] = []
    private var hasStartedBootstrap = false

    public var unreadNotificationCount: Int {
        notifications.filter { !$0.isRead }.count
    }

    public let serverManager: GoServerManager
    public let apiClient: APIClient
    public let wsClient: WebSocketClient
    public let deviceVM: DeviceViewModel
    public let ruleVM: RuleViewModel
    public let discussionVM: DiscussionViewModel
    public let taskVM: TaskViewModel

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

        let configPath = resourceDir + "/configs/server.yaml"
        let rulesPath = resourceDir + "/configs/rules.yaml"

        var args: [String] = []
        if FileManager.default.fileExists(atPath: configPath) {
            args += ["--config", configPath, "--rules", rulesPath]
        }

        // Debug: write paths to temp file
        let debug = "exec: \(execURL.path)\nresource: \(resourceDir)\nbinary: \(binaryPath)\nexists: \(FileManager.default.fileExists(atPath: binaryPath))\nconfig: \(configPath)\nconfigExists: \(FileManager.default.fileExists(atPath: configPath))\nargs: \(args)\n"
        try? debug.write(toFile: "/tmp/lazytool-debug.txt", atomically: true, encoding: .utf8)

        serverManager = GoServerManager(binaryPath: binaryPath, arguments: args)
        apiClient = APIClient()
        wsClient = WebSocketClient()
        deviceVM = DeviceViewModel(apiClient: apiClient)
        ruleVM = RuleViewModel(apiClient: apiClient)
        discussionVM = DiscussionViewModel(apiClient: apiClient)
        taskVM = TaskViewModel(apiClient: apiClient)
    }

    public func bootstrapIfNeeded() async {
        guard !hasStartedBootstrap else { return }
        hasStartedBootstrap = true
        await bootstrap()
    }

    public func bootstrap() async {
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
            wsClient.connect()
            await deviceVM.loadDevices()
            wsClient.onDeviceUpdate = { [weak self] device in
                self?.deviceVM.updateDevice(device)
            }
            await taskVM.loadTasks()
            wsClient.onTaskCompleted = { [weak self] task in
                self?.taskVM.addTask(task)
                if task.status == .failed {
                    self?.addNotification(title: "任务执行失败", message: task.name, level: .error)
                    NotificationManager.shared.sendNotification(
                        title: "任务执行失败",
                        body: task.name,
                        userInfo: ["page": "任务历史"]
                    )
                }
            }
        } catch {
            serverState = .error
            addNotification(title: "后端启动失败", message: error.localizedDescription, level: .error)
        }
    }

    public func addNotification(title: String, message: String, level: AppNotificationLevel = .info) {
        notifications.insert(
            AppNotificationItem(
                title: title,
                message: message,
                createdAt: Date(),
                level: level,
                isRead: false
            ),
            at: 0
        )
        if notifications.count > 50 {
            notifications.removeLast(notifications.count - 50)
        }
    }

    public func markNotificationsRead() {
        for index in notifications.indices {
            notifications[index].isRead = true
        }
    }

    public func shutdown() {
        wsClient.disconnect()
        serverManager.stop()
    }

    deinit {
        shutdown()
    }
}
