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

@Observable
public final class AppState {
    public var currentPage: NavigationPage = .devices
    public var isNavCollapsed = false
    public var isListCollapsed = false
    public var serverState: ServerState = .idle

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
            wsClient.connect()
            await deviceVM.loadDevices()
            wsClient.onDeviceUpdate = { [weak self] device in
                self?.deviceVM.updateDevice(device)
            }
            await taskVM.loadTasks()
            wsClient.onTaskCompleted = { [weak self] task in
                self?.taskVM.addTask(task)
                if task.status == .failed {
                    NotificationManager.shared.sendNotification(
                        title: "任务执行失败",
                        body: task.name,
                        userInfo: ["page": "任务历史"]
                    )
                }
            }
        } catch {
            serverState = .error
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
