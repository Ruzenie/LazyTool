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

    public init() {
        let binaryPath = Bundle.main.path(forResource: "lazy-tool-server", ofType: nil)
            ?? "/Users/ruzenie/code/偷懒工具/macos/LazyTool/Resources/lazy-tool-server"
        serverManager = GoServerManager(binaryPath: binaryPath)
        apiClient = APIClient()
        wsClient = WebSocketClient()
        deviceVM = DeviceViewModel(apiClient: apiClient)
    }

    public func bootstrap() async {
        do {
            try await serverManager.start()
            serverState = .running
            wsClient.connect()
            await deviceVM.loadDevices()
            wsClient.onDeviceUpdate = { [weak self] device in
                self?.deviceVM.updateDevice(device)
            }
        } catch {
            serverState = .error
        }
    }

    public func shutdown() {
        wsClient.disconnect()
        serverManager.stop()
    }
}
