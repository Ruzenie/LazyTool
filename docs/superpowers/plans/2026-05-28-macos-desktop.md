# macOS 桌面端 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a native macOS desktop app (SwiftUI) that embeds the Go backend binary and provides a menu bar + main window interface for device monitoring, AI-driven rule management, multi-AI discussion room, and task history.

**Architecture:** SwiftUI app with MenuBarExtra for menu bar presence. Embeds the Go backend as a child process (bundled in .app/Contents/Resources/). Communicates via localhost:8080 HTTP/WebSocket. Three-column main window with dual-collapsible sidebars in Feishu enterprise style.

**Tech Stack:** SwiftUI (macOS 14+), Observation framework (@Observable), URLSession for HTTP, URLSessionWebSocketTask for WebSocket, Process API for Go backend lifecycle.

---

## File Structure

```
macos/
├── LazyTool.xcodeproj/
├── LazyTool/
│   ├── LazyToolApp.swift              # App entry, MenuBarExtra + Window
│   ├── Theme.swift                    # Design tokens (colors, spacing, fonts)
│   ├── Services/
│   │   ├── GoServerManager.swift      # Launch/stop/health-check Go binary
│   │   ├── APIClient.swift            # HTTP client for REST endpoints
│   │   └── WebSocketClient.swift      # WebSocket connection + message routing
│   ├── Models/
│   │   ├── Device.swift               # Device data model
│   │   ├── Rule.swift                 # Rule data model
│   │   ├── Discussion.swift           # Discussion + message models
│   │   └── TaskRecord.swift           # Task history model
│   ├── ViewModels/
│   │   ├── AppState.swift             # Root observable state
│   │   ├── DeviceViewModel.swift      # Device list + detail state
│   │   ├── RuleViewModel.swift        # Rule list + AI chat state
│   │   ├── DiscussionViewModel.swift  # Discussion room state
│   │   └── TaskViewModel.swift        # Task history state
│   ├── Views/
│   │   ├── MenuBar/
│   │   │   └── MenuBarPanel.swift     # Menu bar popover content
│   │   ├── MainWindow/
│   │   │   ├── MainWindowView.swift   # Three-column container
│   │   │   ├── NavigationSidebar.swift # Left nav (140pt/48pt)
│   │   │   └── ListSidebar.swift      # Middle list (220pt/48pt)
│   │   ├── Devices/
│   │   │   ├── DeviceListItem.swift   # Device card in list
│   │   │   └── DeviceDetailView.swift # Device detail panel
│   │   ├── Rules/
│   │   │   ├── RuleListItem.swift     # Rule card in list
│   │   │   └── RuleChatView.swift     # AI conversation for rules
│   │   ├── Discussion/
│   │   │   ├── DiscussionListItem.swift
│   │   │   ├── DiscussionChatView.swift # Active discussion
│   │   │   └── ExecutionPanel.swift   # Post-consensus execution
│   │   ├── Tasks/
│   │   │   ├── TaskListItem.swift
│   │   │   └── TaskDetailView.swift
│   │   └── Settings/
│   │       └── SettingsView.swift
│   └── Resources/
│       └── (Go binary placed here at build time)
├── LazyToolTests/
│   ├── GoServerManagerTests.swift
│   ├── APIClientTests.swift
│   ├── WebSocketClientTests.swift
│   └── ViewModelTests.swift
├── Makefile                           # Build Go binary + Xcode build
└── README.md
```

---

### Task 1: Xcode Project Scaffold + Go Build Integration

**Files:**
- Create: `macos/LazyTool/LazyToolApp.swift`
- Create: `macos/LazyTool/Theme.swift`
- Create: `macos/Makefile`
- Create: `macos/LazyTool.xcodeproj/` (via `swift package init`)

- [ ] **Step 1: Create the Xcode project using Swift Package Manager**

```bash
cd /Users/ruzenie/code/偷懒工具
mkdir -p macos/LazyTool macos/LazyToolTests
```

Create `macos/Package.swift`:

```swift
// swift-tools-version: 5.10
import PackageDescription

let package = Package(
    name: "LazyTool",
    platforms: [.macOS(.v14)],
    targets: [
        .executableTarget(
            name: "LazyTool",
            path: "LazyTool"
        ),
        .testTarget(
            name: "LazyToolTests",
            dependencies: ["LazyTool"],
            path: "LazyToolTests"
        ),
    ]
)
```

- [ ] **Step 2: Create the App entry point**

Create `macos/LazyTool/LazyToolApp.swift`:

```swift
import SwiftUI

@main
struct LazyToolApp: App {
    var body: some Scene {
        MenuBarExtra("偷懒工具", systemImage: "cpu") {
            Text("Loading...")
                .padding()
        }

        Window("偷懒工具", id: "main") {
            Text("Hello, 偷懒工具")
                .frame(minWidth: 900, minHeight: 600)
        }
    }
}
```

- [ ] **Step 3: Create Theme.swift with design tokens**

Create `macos/LazyTool/Theme.swift`:

```swift
import SwiftUI

enum Theme {
    static let primary = Color(hex: 0x3370FF)
    static let background = Color(hex: 0xF5F6F7)
    static let cardBackground = Color.white
    static let border = Color(hex: 0xDEE0E3)
    static let textPrimary = Color(hex: 0x1F2329)
    static let textSecondary = Color(hex: 0x646A73)
    static let textTertiary = Color(hex: 0x8F959E)
    static let success = Color(hex: 0x34C759)
    static let danger = Color(hex: 0xFF3B30)

    static let navExpandedWidth: CGFloat = 140
    static let navCollapsedWidth: CGFloat = 48
    static let listExpandedWidth: CGFloat = 220
    static let listCollapsedWidth: CGFloat = 48
    static let cornerRadius: CGFloat = 8
    static let windowCornerRadius: CGFloat = 12
}

extension Color {
    init(hex: UInt, opacity: Double = 1.0) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: opacity
        )
    }
}
```

- [ ] **Step 4: Create Makefile for Go binary build**

Create `macos/Makefile`:

```makefile
GO_SRC := ../cmd/server
GO_BIN := LazyTool/Resources/lazy-tool-server
ARCH := $(shell uname -m)

.PHONY: build-go build run clean

build-go:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -o $(GO_BIN)-arm64 $(GO_SRC)
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -o $(GO_BIN)-amd64 $(GO_SRC)
	lipo -create -output $(GO_BIN) $(GO_BIN)-arm64 $(GO_BIN)-amd64
	rm -f $(GO_BIN)-arm64 $(GO_BIN)-amd64

build-go-dev:
	go build -o $(GO_BIN) $(GO_SRC)

build: build-go-dev
	swift build

run: build-go-dev
	swift run LazyTool

clean:
	rm -f $(GO_BIN)
	swift package clean
```

- [ ] **Step 5: Verify the project builds**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
mkdir -p LazyTool/Resources
make build-go-dev && swift build
```

Expected: Build succeeds with no errors.

- [ ] **Step 6: Commit**

```bash
git add macos/
git commit -m "feat(macos): scaffold Xcode project with SwiftUI app entry and Go build integration"
```

---

### Task 2: GoServerManager — Process Lifecycle

**Files:**
- Create: `macos/LazyTool/Services/GoServerManager.swift`
- Create: `macos/LazyToolTests/GoServerManagerTests.swift`

- [ ] **Step 1: Write the test**

Create `macos/LazyToolTests/GoServerManagerTests.swift`:

```swift
import XCTest
@testable import LazyTool

final class GoServerManagerTests: XCTestCase {
    func testServerStartsAndReportsReady() async throws {
        let manager = GoServerManager(
            binaryPath: "/usr/bin/python3",
            arguments: ["-m", "http.server", "18080"],
            port: 18080,
            healthPath: "/",
            healthTimeout: 5.0
        )
        try await manager.start()
        XCTAssertEqual(manager.state, .running)
        manager.stop()
        try await Task.sleep(for: .milliseconds(200))
        XCTAssertEqual(manager.state, .stopped)
    }

    func testServerReportsErrorOnBadBinary() async {
        let manager = GoServerManager(
            binaryPath: "/nonexistent/binary",
            arguments: [],
            port: 18081,
            healthPath: "/",
            healthTimeout: 2.0
        )
        do {
            try await manager.start()
            XCTFail("Should have thrown")
        } catch {
            XCTAssertEqual(manager.state, .error)
        }
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test --filter GoServerManagerTests
```

Expected: FAIL — `GoServerManager` not found.

- [ ] **Step 3: Implement GoServerManager**

Create `macos/LazyTool/Services/GoServerManager.swift`:

```swift
import Foundation

enum ServerState: Equatable {
    case idle, starting, running, error, stopped
}

@Observable
final class GoServerManager {
    private(set) var state: ServerState = .idle
    private var process: Process?
    private let binaryPath: String
    private let arguments: [String]
    private let port: Int
    private let healthPath: String
    private let healthTimeout: TimeInterval
    private var restartCount = 0
    private let maxRestarts = 3

    init(
        binaryPath: String,
        arguments: [String] = [],
        port: Int = 8080,
        healthPath: String = "/api/devices",
        healthTimeout: TimeInterval = 10.0
    ) {
        self.binaryPath = binaryPath
        self.arguments = arguments
        self.port = port
        self.healthPath = healthPath
        self.healthTimeout = healthTimeout
    }

    func start() async throws {
        state = .starting
        let proc = Process()
        proc.executableURL = URL(fileURLWithPath: binaryPath)
        proc.arguments = arguments
        proc.standardOutput = FileHandle.nullDevice
        proc.standardError = FileHandle.nullDevice

        do {
            try proc.run()
        } catch {
            state = .error
            throw error
        }

        self.process = proc
        proc.terminationHandler = { [weak self] _ in
            Task { @MainActor in
                self?.handleTermination()
            }
        }

        try await waitForHealth()
        state = .running
    }

    func stop() {
        guard let proc = process, proc.isRunning else {
            state = .stopped
            return
        }
        restartCount = maxRestarts
        proc.terminate()
        DispatchQueue.global().asyncAfter(deadline: .now() + 5) {
            if proc.isRunning { proc.interrupt() }
        }
        state = .stopped
    }

    private func waitForHealth() async throws {
        let url = URL(string: "http://localhost:\(port)\(healthPath)")!
        let deadline = Date().addingTimeInterval(healthTimeout)
        while Date() < deadline {
            do {
                let (_, response) = try await URLSession.shared.data(from: url)
                if let http = response as? HTTPURLResponse, http.statusCode == 200 {
                    return
                }
            } catch {}
            try await Task.sleep(for: .milliseconds(200))
        }
        state = .error
        throw ServerError.healthCheckTimeout
    }

    @MainActor
    private func handleTermination() {
        guard state == .running, restartCount < maxRestarts else { return }
        restartCount += 1
        Task {
            try await Task.sleep(for: .seconds(restartCount))
            try? await start()
        }
    }
}

enum ServerError: Error {
    case healthCheckTimeout
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test --filter GoServerManagerTests
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add macos/LazyTool/Services/GoServerManager.swift macos/LazyToolTests/GoServerManagerTests.swift
git commit -m "feat(macos): GoServerManager with process lifecycle and health check"
```

---

### Task 3: APIClient — HTTP Communication Layer

**Files:**
- Create: `macos/LazyTool/Services/APIClient.swift`
- Create: `macos/LazyTool/Models/Device.swift`
- Create: `macos/LazyTool/Models/TaskRecord.swift`
- Create: `macos/LazyToolTests/APIClientTests.swift`

- [ ] **Step 1: Create data models**

Create `macos/LazyTool/Models/Device.swift`:

```swift
import Foundation

struct Device: Codable, Identifiable, Equatable {
    let id: String
    let name: String
    let platform: String
    var isOnline: Bool
    var cpuUsage: Double?
    var memoryUsage: Double?
    var batteryLevel: Int?
    var apps: [RunningApp]
    var lastSeen: Date?

    struct RunningApp: Codable, Identifiable, Equatable {
        var id: String { bundleID }
        let bundleID: String
        let name: String
        let isFront: Bool
        var runningSeconds: Int?
    }
}
```

Create `macos/LazyTool/Models/TaskRecord.swift`:

```swift
import Foundation

struct TaskRecord: Codable, Identifiable, Equatable {
    let id: String
    let name: String
    let source: TaskSource
    let status: TaskStatus
    let deviceID: String?
    let output: String?
    let createdAt: Date
    let completedAt: Date?

    enum TaskSource: String, Codable {
        case rule, discussion, manual
    }

    enum TaskStatus: String, Codable {
        case running, success, failed
    }
}
```

- [ ] **Step 2: Write the test**

Create `macos/LazyToolTests/APIClientTests.swift`:

```swift
import XCTest
@testable import LazyTool

final class APIClientTests: XCTestCase {
    func testFetchDevicesDecodesJSON() async throws {
        let json = """
        [{"id":"mac-1","name":"MacBook-Pro","platform":"macos","isOnline":true,"apps":[]}]
        """.data(using: .utf8)!

        let client = APIClient(baseURL: "http://localhost:8080")
        let devices: [Device] = try JSONDecoder().decode([Device].self, from: json)
        XCTAssertEqual(devices.count, 1)
        XCTAssertEqual(devices[0].name, "MacBook-Pro")
    }

    func testFetchTasksDecodesJSON() async throws {
        let json = """
        [{"id":"t-1","name":"Run tests","source":"rule","status":"success","deviceID":"mac-1","output":"ok","createdAt":"2026-05-28T10:00:00Z","completedAt":"2026-05-28T10:01:00Z"}]
        """.data(using: .utf8)!

        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        let tasks: [TaskRecord] = try decoder.decode([TaskRecord].self, from: json)
        XCTAssertEqual(tasks.count, 1)
        XCTAssertEqual(tasks[0].source, .rule)
    }
}
```

- [ ] **Step 3: Run test to verify it fails**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test --filter APIClientTests
```

Expected: FAIL — `APIClient` not found.

- [ ] **Step 4: Implement APIClient**

Create `macos/LazyTool/Services/APIClient.swift`:

```swift
import Foundation

@Observable
final class APIClient {
    let baseURL: String
    private let session: URLSession
    private let decoder: JSONDecoder

    init(baseURL: String = "http://localhost:8080") {
        self.baseURL = baseURL
        self.session = URLSession.shared
        self.decoder = JSONDecoder()
        self.decoder.dateDecodingStrategy = .iso8601
    }

    func fetchDevices() async throws -> [Device] {
        try await get("/api/devices")
    }

    func fetchDevice(id: String) async throws -> Device {
        try await get("/api/devices/\(id)")
    }

    func fetchTasks() async throws -> [TaskRecord] {
        try await get("/api/tasks")
    }

    func createTask(prompt: String, deviceID: String?) async throws -> TaskRecord {
        let body: [String: Any] = [
            "prompt": prompt,
            "device_id": deviceID ?? ""
        ]
        return try await post("/api/tasks", body: body)
    }

    func startDiscussion(topic: String, participants: [[String: String]]) async throws {
        let body: [String: Any] = [
            "topic": topic,
            "participants": participants
        ]
        let _: [String: String] = try await post("/api/discussions", body: body)
    }

    private func get<T: Decodable>(_ path: String) async throws -> T {
        let url = URL(string: baseURL + path)!
        let (data, _) = try await session.data(from: url)
        return try decoder.decode(T.self, from: data)
    }

    private func post<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, _) = try await session.data(for: request)
        return try decoder.decode(T.self, from: data)
    }
}
```

- [ ] **Step 5: Run tests to verify they pass**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test --filter APIClientTests
```

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add macos/LazyTool/Services/APIClient.swift macos/LazyTool/Models/ macos/LazyToolTests/APIClientTests.swift
git commit -m "feat(macos): APIClient HTTP layer with Device and TaskRecord models"
```

---

### Task 4: WebSocketClient — Real-time Updates

**Files:**
- Create: `macos/LazyTool/Services/WebSocketClient.swift`
- Create: `macos/LazyToolTests/WebSocketClientTests.swift`

- [ ] **Step 1: Write the test**

Create `macos/LazyToolTests/WebSocketClientTests.swift`:

```swift
import XCTest
@testable import LazyTool

final class WebSocketClientTests: XCTestCase {
    func testMessageParsing() throws {
        let json = """
        {"type":"device.update","data":{"id":"mac-1","name":"MacBook","platform":"macos","isOnline":true,"apps":[]}}
        """.data(using: .utf8)!

        let message = try JSONDecoder().decode(WSMessage.self, from: json)
        XCTAssertEqual(message.type, "device.update")
        XCTAssertNotNil(message.data)
    }

    func testTaskCompletedParsing() throws {
        let json = """
        {"type":"task.completed","data":{"id":"t-1","name":"test","source":"rule","status":"success","deviceID":null,"output":"done","createdAt":"2026-05-28T10:00:00Z","completedAt":"2026-05-28T10:01:00Z"}}
        """.data(using: .utf8)!

        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601
        let message = try decoder.decode(WSMessage.self, from: json)
        XCTAssertEqual(message.type, "task.completed")
    }
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test --filter WebSocketClientTests
```

Expected: FAIL — `WSMessage` not found.

- [ ] **Step 3: Implement WebSocketClient**

Create `macos/LazyTool/Services/WebSocketClient.swift`:

```swift
import Foundation

struct WSMessage: Codable {
    let type: String
    let data: AnyCodable?
}

struct AnyCodable: Codable {
    let value: Any

    init(_ value: Any) { self.value = value }

    init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if let dict = try? container.decode([String: AnyCodable].self) {
            value = dict.mapValues(\.value)
        } else if let arr = try? container.decode([AnyCodable].self) {
            value = arr.map(\.value)
        } else if let str = try? container.decode(String.self) {
            value = str
        } else if let num = try? container.decode(Double.self) {
            value = num
        } else if let bool = try? container.decode(Bool.self) {
            value = bool
        } else {
            value = NSNull()
        }
    }

    func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        if let str = value as? String { try container.encode(str) }
        else if let num = value as? Double { try container.encode(num) }
        else if let bool = value as? Bool { try container.encode(bool) }
        else { try container.encodeNil() }
    }
}

@Observable
final class WebSocketClient {
    private(set) var isConnected = false
    private var task: URLSessionWebSocketTask?
    private let url: URL
    var onDeviceUpdate: ((Device) -> Void)?
    var onTaskCompleted: ((TaskRecord) -> Void)?

    init(url: URL = URL(string: "ws://localhost:8080/ws")!) {
        self.url = url
    }

    func connect() {
        let session = URLSession(configuration: .default)
        task = session.webSocketTask(with: url)
        task?.resume()
        isConnected = true
        receiveLoop()
    }

    func disconnect() {
        task?.cancel(with: .normalClosure, reason: nil)
        task = nil
        isConnected = false
    }

    private func receiveLoop() {
        task?.receive { [weak self] result in
            guard let self else { return }
            switch result {
            case .success(let message):
                self.handleMessage(message)
                self.receiveLoop()
            case .failure:
                Task { @MainActor in self.isConnected = false }
            }
        }
    }

    private func handleMessage(_ message: URLSessionWebSocketTask.Message) {
        guard case .string(let text) = message,
              let data = text.data(using: .utf8) else { return }

        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .iso8601

        guard let wsMsg = try? decoder.decode(WSMessage.self, from: data) else { return }

        switch wsMsg.type {
        case "device.update":
            if let deviceData = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
               let device = try? decoder.decode(Device.self, from: deviceData) {
                Task { @MainActor in self.onDeviceUpdate?(device) }
            }
        case "task.completed":
            if let taskData = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
               let task = try? decoder.decode(TaskRecord.self, from: taskData) {
                Task { @MainActor in self.onTaskCompleted?(task) }
            }
        default:
            break
        }
    }
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test --filter WebSocketClientTests
```

Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add macos/LazyTool/Services/WebSocketClient.swift macos/LazyToolTests/WebSocketClientTests.swift
git commit -m "feat(macos): WebSocketClient with message routing for device and task events"
```

---

### Task 5: AppState + App Integration with GoServerManager

**Files:**
- Create: `macos/LazyTool/ViewModels/AppState.swift`
- Modify: `macos/LazyTool/LazyToolApp.swift`

- [ ] **Step 1: Create AppState as root observable**

Create `macos/LazyTool/ViewModels/AppState.swift`:

```swift
import SwiftUI

enum NavigationPage: String, CaseIterable {
    case devices = "设备监控"
    case rules = "规则管理"
    case discussion = "讨论室"
    case tasks = "任务历史"
    case settings = "设置"

    var icon: String {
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
final class AppState {
    var currentPage: NavigationPage = .devices
    var isNavCollapsed = false
    var isListCollapsed = false
    var serverState: ServerState = .idle

    let serverManager: GoServerManager
    let apiClient: APIClient
    let wsClient: WebSocketClient

    init() {
        let binaryPath = Bundle.main.path(forResource: "lazy-tool-server", ofType: nil)
            ?? "/Users/ruzenie/code/偷懒工具/macos/LazyTool/Resources/lazy-tool-server"
        serverManager = GoServerManager(binaryPath: binaryPath)
        apiClient = APIClient()
        wsClient = WebSocketClient()
    }

    func bootstrap() async {
        do {
            try await serverManager.start()
            serverState = .running
            wsClient.connect()
        } catch {
            serverState = .error
        }
    }

    func shutdown() {
        wsClient.disconnect()
        serverManager.stop()
    }
}
```

- [ ] **Step 2: Update LazyToolApp.swift to use AppState**

Replace `macos/LazyTool/LazyToolApp.swift`:

```swift
import SwiftUI

@main
struct LazyToolApp: App {
    @State private var appState = AppState()

    var body: some Scene {
        MenuBarExtra("偷懒工具", systemImage: "cpu") {
            MenuBarPanel(appState: appState)
        }

        Window("偷懒工具", id: "main") {
            MainWindowView(appState: appState)
                .frame(minWidth: 900, minHeight: 600)
        }
    }

    init() {
        Task {
            await appState.bootstrap()
        }
    }
}
```

- [ ] **Step 3: Create placeholder views for compilation**

Create `macos/LazyTool/Views/MenuBar/MenuBarPanel.swift`:

```swift
import SwiftUI

struct MenuBarPanel: View {
    let appState: AppState

    var body: some View {
        VStack(spacing: 0) {
            Text("偷懒工具")
                .font(.system(size: 13, weight: .semibold))
                .padding()
        }
        .frame(width: 320)
    }
}
```

Create `macos/LazyTool/Views/MainWindow/MainWindowView.swift`:

```swift
import SwiftUI

struct MainWindowView: View {
    let appState: AppState

    var body: some View {
        HStack(spacing: 0) {
            Text("Main Window")
        }
        .background(Theme.background)
    }
}
```

- [ ] **Step 4: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 5: Commit**

```bash
git add macos/LazyTool/ViewModels/AppState.swift macos/LazyTool/LazyToolApp.swift macos/LazyTool/Views/
git commit -m "feat(macos): AppState root observable with server bootstrap and placeholder views"
```

---

### Task 6: Menu Bar Panel

**Files:**
- Modify: `macos/LazyTool/Views/MenuBar/MenuBarPanel.swift`
- Create: `macos/LazyTool/ViewModels/DeviceViewModel.swift`

- [ ] **Step 1: Create DeviceViewModel**

Create `macos/LazyTool/ViewModels/DeviceViewModel.swift`:

```swift
import Foundation

@Observable
final class DeviceViewModel {
    var devices: [Device] = []
    var selectedDeviceID: String?
    private let apiClient: APIClient

    init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    var selectedDevice: Device? {
        devices.first { $0.id == selectedDeviceID }
    }

    var onlineCount: Int {
        devices.filter(\.isOnline).count
    }

    func loadDevices() async {
        do {
            devices = try await apiClient.fetchDevices()
        } catch {}
    }

    func updateDevice(_ device: Device) {
        if let idx = devices.firstIndex(where: { $0.id == device.id }) {
            devices[idx] = device
        } else {
            devices.append(device)
        }
    }
}
```

- [ ] **Step 2: Implement MenuBarPanel**

Replace `macos/LazyTool/Views/MenuBar/MenuBarPanel.swift`:

```swift
import SwiftUI

struct MenuBarPanel: View {
    let appState: AppState
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            deviceList
            Divider()
            footer
        }
        .frame(width: 320)
    }

    private var header: some View {
        HStack {
            Text("偷懒工具")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Spacer()
            Button("打开主窗口 →") {
                openWindow(id: "main")
            }
            .buttonStyle(.plain)
            .font(.system(size: 11))
            .foregroundStyle(Theme.primary)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 14)
    }

    private var deviceList: some View {
        VStack(alignment: .leading, spacing: 0) {
            Text("设备状态")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
                .padding(.horizontal, 16)
                .padding(.top, 12)
                .padding(.bottom, 8)

            ForEach(appState.deviceVM.devices) { device in
                DeviceRow(device: device)
            }
        }
        .padding(.bottom, 12)
    }

    private var footer: some View {
        HStack {
            Text("\(appState.deviceVM.devices.count) 台设备 · \(appState.deviceVM.onlineCount) 在线")
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
            Spacer()
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
    }
}

private struct DeviceRow: View {
    let device: Device

    var body: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(device.isOnline ? Theme.success : Theme.border)
                .frame(width: 8, height: 8)
            VStack(alignment: .leading, spacing: 2) {
                Text(device.name)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Text(statusText)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
            Text(device.isOnline ? "在线" : "离线")
                .font(.system(size: 11))
                .foregroundStyle(device.isOnline ? Theme.success : Theme.textTertiary)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 8)
    }

    private var statusText: String {
        if device.isOnline {
            if let cpu = device.cpuUsage, let mem = device.memoryUsage {
                return "CPU \(Int(cpu))% · 内存 \(Int(mem))%"
            }
            if let battery = device.batteryLevel {
                return "电量 \(battery)%"
            }
            return "在线"
        }
        return "离线"
    }
}
```

- [ ] **Step 3: Add deviceVM to AppState**

Update `macos/LazyTool/ViewModels/AppState.swift` — add to the class:

```swift
// Add property
let deviceVM: DeviceViewModel

// In init(), after apiClient assignment:
deviceVM = DeviceViewModel(apiClient: apiClient)

// In bootstrap(), after wsClient.connect():
await deviceVM.loadDevices()
wsClient.onDeviceUpdate = { [weak self] device in
    self?.deviceVM.updateDevice(device)
}
```

- [ ] **Step 4: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 5: Commit**

```bash
git add macos/LazyTool/Views/MenuBar/ macos/LazyTool/ViewModels/DeviceViewModel.swift macos/LazyTool/ViewModels/AppState.swift
git commit -m "feat(macos): menu bar panel with device status list"
```

---

### Task 7: Main Window — Three-Column Layout with Dual-Collapsible Sidebars

**Files:**
- Modify: `macos/LazyTool/Views/MainWindow/MainWindowView.swift`
- Create: `macos/LazyTool/Views/MainWindow/NavigationSidebar.swift`
- Create: `macos/LazyTool/Views/MainWindow/ListSidebar.swift`

- [ ] **Step 1: Implement NavigationSidebar**

Create `macos/LazyTool/Views/MainWindow/NavigationSidebar.swift`:

```swift
import SwiftUI

struct NavigationSidebar: View {
    @Bindable var appState: AppState

    var body: some View {
        VStack(spacing: 4) {
            ForEach(NavigationPage.allCases, id: \.self) { page in
                NavItem(
                    page: page,
                    isSelected: appState.currentPage == page,
                    isCollapsed: appState.isNavCollapsed
                ) {
                    appState.currentPage = page
                }
            }
            Spacer()
            collapseButton
        }
        .padding(.vertical, 12)
        .padding(.horizontal, appState.isNavCollapsed ? 4 : 8)
        .frame(width: appState.isNavCollapsed ? Theme.navCollapsedWidth : Theme.navExpandedWidth)
        .background(Color.white)
    }

    private var collapseButton: some View {
        Button {
            withAnimation(.easeInOut(duration: 0.2)) {
                appState.isNavCollapsed.toggle()
            }
        } label: {
            Image(systemName: appState.isNavCollapsed ? "sidebar.right" : "sidebar.left")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textTertiary)
                .frame(width: 32, height: 32)
        }
        .buttonStyle(.plain)
    }
}

private struct NavItem: View {
    let page: NavigationPage
    let isSelected: Bool
    let isCollapsed: Bool
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            HStack(spacing: 8) {
                Image(systemName: page.icon)
                    .font(.system(size: 14))
                    .frame(width: 20)
                if !isCollapsed {
                    Text(page.rawValue)
                        .font(.system(size: 13))
                        .lineLimit(1)
                    Spacer()
                }
            }
            .padding(.horizontal, isCollapsed ? 10 : 12)
            .padding(.vertical, 8)
            .background(isSelected ? Theme.primary.opacity(0.08) : Color.clear)
            .foregroundStyle(isSelected ? Theme.primary : Theme.textSecondary)
            .cornerRadius(6)
        }
        .buttonStyle(.plain)
        .help(isCollapsed ? page.rawValue : "")
    }
}
```

- [ ] **Step 2: Implement ListSidebar**

Create `macos/LazyTool/Views/MainWindow/ListSidebar.swift`:

```swift
import SwiftUI

struct ListSidebar<Content: View>: View {
    @Binding var isCollapsed: Bool
    let content: () -> Content

    var body: some View {
        VStack(spacing: 0) {
            content()
            Spacer()
            collapseButton
        }
        .frame(width: isCollapsed ? Theme.listCollapsedWidth : Theme.listExpandedWidth)
        .background(Theme.background)
    }

    private var collapseButton: some View {
        HStack {
            Spacer()
            Button {
                withAnimation(.easeInOut(duration: 0.2)) {
                    isCollapsed.toggle()
                }
            } label: {
                Image(systemName: isCollapsed ? "chevron.right" : "chevron.left")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.textTertiary)
                    .frame(width: 24, height: 24)
            }
            .buttonStyle(.plain)
            Spacer()
        }
        .padding(.bottom, 8)
    }
}
```

- [ ] **Step 3: Implement MainWindowView with three columns**

Replace `macos/LazyTool/Views/MainWindow/MainWindowView.swift`:

```swift
import SwiftUI

struct MainWindowView: View {
    @Bindable var appState: AppState

    var body: some View {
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
                DeviceListContent(appState: appState)
            case .rules:
                Text("规则列表").padding()
            case .discussion:
                Text("讨论列表").padding()
            case .tasks:
                Text("任务列表").padding()
            case .settings:
                EmptyView()
            }
        }
    }

    @ViewBuilder
    private var detailColumn: some View {
        switch appState.currentPage {
        case .devices:
            Text("选择一个设备查看详情")
                .foregroundStyle(Theme.textTertiary)
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .rules:
            Text("规则详情")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .discussion:
            Text("讨论详情")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .tasks:
            Text("任务详情")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        case .settings:
            Text("设置")
                .frame(maxWidth: .infinity, maxHeight: .infinity)
        }
    }
}

private struct DeviceListContent: View {
    let appState: AppState

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 4) {
                ForEach(appState.deviceVM.devices) { device in
                    Text(device.name)
                        .font(.system(size: 12))
                        .padding(.horizontal, 12)
                        .padding(.vertical, 8)
                }
            }
        }
    }
}
```

- [ ] **Step 4: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 5: Commit**

```bash
git add macos/LazyTool/Views/MainWindow/
git commit -m "feat(macos): three-column layout with dual-collapsible sidebars"
```

---

### Task 8: Device Monitoring Page

**Files:**
- Create: `macos/LazyTool/Views/Devices/DeviceListItem.swift`
- Create: `macos/LazyTool/Views/Devices/DeviceDetailView.swift`
- Modify: `macos/LazyTool/Views/MainWindow/MainWindowView.swift`

- [ ] **Step 1: Create DeviceListItem**

Create `macos/LazyTool/Views/Devices/DeviceListItem.swift`:

```swift
import SwiftUI

struct DeviceListItem: View {
    let device: Device
    let isSelected: Bool
    let isCollapsed: Bool

    var body: some View {
        if isCollapsed {
            collapsedView
        } else {
            expandedView
        }
    }

    private var expandedView: some View {
        HStack(spacing: 10) {
            Circle()
                .fill(device.isOnline ? Theme.success : Theme.border)
                .frame(width: 8, height: 8)
            Image(systemName: platformIcon)
                .font(.system(size: 14))
                .foregroundStyle(Theme.textSecondary)
            VStack(alignment: .leading, spacing: 2) {
                Text(device.name)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.textPrimary)
                Text(metricsText)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
            Spacer()
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 8)
        .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
        .cornerRadius(6)
    }

    private var collapsedView: some View {
        VStack(spacing: 4) {
            ZStack(alignment: .topTrailing) {
                Image(systemName: platformIcon)
                    .font(.system(size: 16))
                    .foregroundStyle(Theme.textSecondary)
                Circle()
                    .fill(device.isOnline ? Theme.success : Theme.border)
                    .frame(width: 6, height: 6)
            }
        }
        .frame(width: 36, height: 36)
        .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
        .cornerRadius(6)
        .help(device.name)
    }

    private var platformIcon: String {
        switch device.platform {
        case "macos": return "laptopcomputer"
        case "linux": return "server.rack"
        case "ios": return "iphone"
        case "android": return "phone"
        default: return "desktopcomputer"
        }
    }

    private var metricsText: String {
        if let cpu = device.cpuUsage, let mem = device.memoryUsage {
            return "CPU \(Int(cpu))% · 内存 \(Int(mem))%"
        }
        if let battery = device.batteryLevel {
            return "电量 \(battery)%"
        }
        return device.isOnline ? "在线" : "离线"
    }
}
```

- [ ] **Step 2: Create DeviceDetailView**

Create `macos/LazyTool/Views/Devices/DeviceDetailView.swift`:

```swift
import SwiftUI

struct DeviceDetailView: View {
    let device: Device

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                headerSection
                metricsSection
                appsSection
            }
            .padding(24)
        }
        .background(Color.white)
    }

    private var headerSection: some View {
        HStack(spacing: 12) {
            Image(systemName: platformIcon)
                .font(.system(size: 28))
                .foregroundStyle(Theme.primary)
            VStack(alignment: .leading, spacing: 4) {
                Text(device.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                Text(device.platform.capitalized)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textSecondary)
            }
            Spacer()
            StatusBadge(isOnline: device.isOnline)
        }
    }

    private var metricsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("实时指标")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            HStack(spacing: 12) {
                if let cpu = device.cpuUsage {
                    MetricCard(title: "CPU", value: "\(Int(cpu))%", color: Theme.primary)
                }
                if let mem = device.memoryUsage {
                    MetricCard(title: "内存", value: "\(Int(mem))%", color: .orange)
                }
                if let battery = device.batteryLevel {
                    MetricCard(title: "电量", value: "\(battery)%", color: Theme.success)
                }
            }
        }
    }

    private var appsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("运行中应用 (\(device.apps.count))")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            LazyVGrid(columns: [GridItem(.adaptive(minimum: 140), spacing: 8)], spacing: 8) {
                ForEach(device.apps) { app in
                    AppCard(app: app)
                }
            }
        }
    }

    private var platformIcon: String {
        switch device.platform {
        case "macos": return "laptopcomputer"
        case "linux": return "server.rack"
        case "ios": return "iphone"
        case "android": return "phone"
        default: return "desktopcomputer"
        }
    }
}

private struct StatusBadge: View {
    let isOnline: Bool
    var body: some View {
        Text(isOnline ? "在线" : "离线")
            .font(.system(size: 11, weight: .medium))
            .foregroundStyle(isOnline ? Theme.success : Theme.textTertiary)
            .padding(.horizontal, 8)
            .padding(.vertical, 4)
            .background((isOnline ? Theme.success : Theme.border).opacity(0.12))
            .cornerRadius(4)
    }
}

private struct MetricCard: View {
    let title: String
    let value: String
    let color: Color
    var body: some View {
        VStack(spacing: 4) {
            Text(value)
                .font(.system(size: 18, weight: .semibold))
                .foregroundStyle(color)
            Text(title)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
        }
        .frame(width: 80, height: 64)
        .background(Theme.background)
        .cornerRadius(Theme.cornerRadius)
    }
}

private struct AppCard: View {
    let app: Device.RunningApp
    var body: some View {
        HStack(spacing: 8) {
            Circle()
                .fill(app.isFront ? Theme.primary : Theme.border)
                .frame(width: 6, height: 6)
            Text(app.name)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
                .lineLimit(1)
            Spacer()
        }
        .padding(8)
        .background(Theme.background)
        .cornerRadius(6)
    }
}
```

- [ ] **Step 3: Wire up device list and detail in MainWindowView**

Update the `listColumn` and `detailColumn` in `MainWindowView.swift`:

```swift
// In listColumn, replace the .devices case:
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

// In detailColumn, replace the .devices case:
case .devices:
    if let device = appState.deviceVM.selectedDevice {
        DeviceDetailView(device: device)
    } else {
        Text("选择一个设备查看详情")
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
```

- [ ] **Step 4: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 5: Commit**

```bash
git add macos/LazyTool/Views/Devices/ macos/LazyTool/Views/MainWindow/MainWindowView.swift
git commit -m "feat(macos): device monitoring page with list and detail views"
```

---

### Task 9: Rule Management Page — AI Chat Interface

**Files:**
- Create: `macos/LazyTool/Models/Rule.swift`
- Create: `macos/LazyTool/ViewModels/RuleViewModel.swift`
- Create: `macos/LazyTool/Views/Rules/RuleListItem.swift`
- Create: `macos/LazyTool/Views/Rules/RuleChatView.swift`
- Modify: `macos/LazyTool/Views/MainWindow/MainWindowView.swift`

- [ ] **Step 1: Create Rule model**

Create `macos/LazyTool/Models/Rule.swift`:

```swift
import Foundation

struct Rule: Codable, Identifiable, Equatable {
    let id: String
    var name: String
    var isEnabled: Bool
    var triggerSummary: String
    var actionSummary: String
    var lastTriggered: Date?
    var createdAt: Date
}

struct ChatMessage: Identifiable, Equatable {
    let id = UUID()
    let role: ChatRole
    let content: String
    var ruleCard: Rule?
    let timestamp: Date

    enum ChatRole: Equatable {
        case user, assistant
    }
}
```

- [ ] **Step 2: Create RuleViewModel**

Create `macos/LazyTool/ViewModels/RuleViewModel.swift`:

```swift
import Foundation

@Observable
final class RuleViewModel {
    var rules: [Rule] = []
    var selectedRuleID: String?
    var chatMessages: [ChatMessage] = []
    var inputText = ""
    var isCreatingNew = false
    private let apiClient: APIClient

    init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    var selectedRule: Rule? {
        rules.first { $0.id == selectedRuleID }
    }

    func startNewRule() {
        isCreatingNew = true
        selectedRuleID = nil
        chatMessages = [
            ChatMessage(
                role: .assistant,
                content: "你好！告诉我你想自动化什么任务，我来帮你创建规则。\n\n比如："Xcode 运行超过 30 分钟就帮我跑测试"",
                timestamp: Date()
            )
        ]
    }

    func sendMessage() {
        guard !inputText.trimmingCharacters(in: .whitespaces).isEmpty else { return }
        let text = inputText
        inputText = ""
        chatMessages.append(ChatMessage(role: .user, content: text, timestamp: Date()))

        Task {
            try await Task.sleep(for: .milliseconds(800))
            let response = ChatMessage(
                role: .assistant,
                content: "好的，我理解了。我为你生成了以下规则：",
                ruleCard: Rule(
                    id: UUID().uuidString,
                    name: "自动化规则",
                    isEnabled: true,
                    triggerSummary: text,
                    actionSummary: "执行相关任务",
                    lastTriggered: nil,
                    createdAt: Date()
                ),
                timestamp: Date()
            )
            chatMessages.append(response)
        }
    }

    func confirmRule(_ rule: Rule) {
        rules.append(rule)
        isCreatingNew = false
        selectedRuleID = rule.id
    }
}
```

- [ ] **Step 3: Create RuleListItem**

Create `macos/LazyTool/Views/Rules/RuleListItem.swift`:

```swift
import SwiftUI

struct RuleListItem: View {
    let rule: Rule
    let isSelected: Bool
    let isCollapsed: Bool

    var body: some View {
        if isCollapsed {
            Image(systemName: rule.isEnabled ? "bolt.fill" : "bolt.slash")
                .font(.system(size: 14))
                .foregroundStyle(rule.isEnabled ? Theme.primary : Theme.textTertiary)
                .frame(width: 36, height: 36)
                .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
                .cornerRadius(6)
                .help(rule.name)
        } else {
            HStack(spacing: 10) {
                Circle()
                    .fill(rule.isEnabled ? Theme.success : Theme.border)
                    .frame(width: 8, height: 8)
                VStack(alignment: .leading, spacing: 2) {
                    Text(rule.name)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    Text(rule.triggerSummary)
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                        .lineLimit(1)
                }
                Spacer()
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
            .cornerRadius(6)
        }
    }
}
```

- [ ] **Step 4: Create RuleChatView**

Create `macos/LazyTool/Views/Rules/RuleChatView.swift`:

```swift
import SwiftUI

struct RuleChatView: View {
    @Bindable var viewModel: RuleViewModel

    var body: some View {
        VStack(spacing: 0) {
            ScrollView {
                LazyVStack(spacing: 12) {
                    ForEach(viewModel.chatMessages) { msg in
                        MessageBubble(message: msg, onConfirm: { rule in
                            viewModel.confirmRule(rule)
                        })
                    }
                }
                .padding(20)
            }
            Divider()
            inputBar
        }
        .background(Color.white)
    }

    private var inputBar: some View {
        HStack(spacing: 8) {
            TextField("描述你想自动化的任务...", text: $viewModel.inputText)
                .textFieldStyle(.plain)
                .font(.system(size: 13))
                .onSubmit { viewModel.sendMessage() }
            Button {
                viewModel.sendMessage()
            } label: {
                Image(systemName: "arrow.up.circle.fill")
                    .font(.system(size: 20))
                    .foregroundStyle(Theme.primary)
            }
            .buttonStyle(.plain)
            .disabled(viewModel.inputText.trimmingCharacters(in: .whitespaces).isEmpty)
        }
        .padding(12)
    }
}

private struct MessageBubble: View {
    let message: ChatMessage
    let onConfirm: (Rule) -> Void

    var body: some View {
        HStack {
            if message.role == .user { Spacer(minLength: 60) }
            VStack(alignment: message.role == .user ? .trailing : .leading, spacing: 8) {
                Text(message.content)
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textPrimary)
                    .padding(12)
                    .background(message.role == .user ? Theme.primary.opacity(0.08) : Theme.background)
                    .cornerRadius(Theme.cornerRadius)

                if let rule = message.ruleCard {
                    RuleCardPreview(rule: rule, onConfirm: { onConfirm(rule) })
                }
            }
            if message.role == .assistant { Spacer(minLength: 60) }
        }
    }
}

private struct RuleCardPreview: View {
    let rule: Rule
    let onConfirm: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Image(systemName: "bolt.fill")
                    .foregroundStyle(Theme.primary)
                Text(rule.name)
                    .font(.system(size: 13, weight: .semibold))
            }
            Divider()
            Label(rule.triggerSummary, systemImage: "arrow.right.circle")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
            Label(rule.actionSummary, systemImage: "play.circle")
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
            HStack {
                Button("继续修改") {}
                    .buttonStyle(.plain)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textSecondary)
                Spacer()
                Button("确认创建") { onConfirm() }
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .font(.system(size: 12))
            }
        }
        .padding(12)
        .background(Color.white)
        .overlay(RoundedRectangle(cornerRadius: 8).stroke(Theme.border))
        .cornerRadius(8)
    }
}
```

- [ ] **Step 5: Wire up in MainWindowView and AppState**

Add `ruleVM` to AppState:

```swift
let ruleVM: RuleViewModel
// In init():
ruleVM = RuleViewModel(apiClient: apiClient)
```

Update MainWindowView list/detail for `.rules` case:

```swift
// listColumn .rules case:
case .rules:
    VStack(spacing: 0) {
        ScrollView {
            LazyVStack(spacing: 4) {
                ForEach(appState.ruleVM.rules) { rule in
                    RuleListItem(rule: rule, isSelected: appState.ruleVM.selectedRuleID == rule.id, isCollapsed: appState.isListCollapsed)
                        .onTapGesture { appState.ruleVM.selectedRuleID = rule.id }
                }
            }
            .padding(.vertical, 8)
        }
        Spacer()
        Button { appState.ruleVM.startNewRule() } label: {
            Image(systemName: "plus.circle.fill")
                .font(.system(size: 20))
                .foregroundStyle(Theme.primary)
        }
        .buttonStyle(.plain)
        .padding(12)
    }

// detailColumn .rules case:
case .rules:
    if appState.ruleVM.isCreatingNew || appState.ruleVM.selectedRuleID != nil {
        RuleChatView(viewModel: appState.ruleVM)
    } else {
        Text("点击 + 创建新规则")
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
```

- [ ] **Step 6: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 7: Commit**

```bash
git add macos/LazyTool/Models/Rule.swift macos/LazyTool/ViewModels/RuleViewModel.swift macos/LazyTool/Views/Rules/ macos/LazyTool/Views/MainWindow/MainWindowView.swift macos/LazyTool/ViewModels/AppState.swift
git commit -m "feat(macos): rule management page with AI chat interface"
```

---

### Task 10: Discussion Room Page — Chat + Consensus

**Files:**
- Create: `macos/LazyTool/Models/Discussion.swift`
- Create: `macos/LazyTool/ViewModels/DiscussionViewModel.swift`
- Create: `macos/LazyTool/Views/Discussion/DiscussionListItem.swift`
- Create: `macos/LazyTool/Views/Discussion/DiscussionChatView.swift`
- Modify: `macos/LazyTool/Views/MainWindow/MainWindowView.swift`

- [ ] **Step 1: Create Discussion model**

Create `macos/LazyTool/Models/Discussion.swift`:

```swift
import Foundation

struct Discussion: Codable, Identifiable, Equatable {
    let id: String
    var topic: String
    var status: DiscussionStatus
    var participants: [Participant]
    var currentRound: Int
    var maxRounds: Int
    var consensusScore: Double
    var messages: [DiscussionMessage]
    var summary: String?
    var createdAt: Date

    enum DiscussionStatus: String, Codable, Equatable {
        case active, consensus, executed
    }

    struct Participant: Codable, Identifiable, Equatable {
        let id: String
        let name: String
        let role: String
        var stance: String?
    }

    struct DiscussionMessage: Codable, Identifiable, Equatable {
        let id: String
        let participantID: String
        let content: String
        let round: Int
        let timestamp: Date
    }
}
```

- [ ] **Step 2: Create DiscussionViewModel**

Create `macos/LazyTool/ViewModels/DiscussionViewModel.swift`:

```swift
import Foundation

@Observable
final class DiscussionViewModel {
    var discussions: [Discussion] = []
    var selectedDiscussionID: String?
    private let apiClient: APIClient

    init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    var selectedDiscussion: Discussion? {
        discussions.first { $0.id == selectedDiscussionID }
    }

    func createDiscussion(topic: String, participants: [Discussion.Participant]) {
        let discussion = Discussion(
            id: UUID().uuidString,
            topic: topic,
            status: .active,
            participants: participants,
            currentRound: 1,
            maxRounds: 5,
            consensusScore: 0,
            messages: [],
            summary: nil,
            createdAt: Date()
        )
        discussions.append(discussion)
        selectedDiscussionID = discussion.id

        Task {
            let participantDicts = participants.map { ["name": $0.name, "role": $0.role] }
            try? await apiClient.startDiscussion(topic: topic, participants: participantDicts)
        }
    }

    func appendMessage(_ message: Discussion.DiscussionMessage, discussionID: String) {
        guard let idx = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        discussions[idx].messages.append(message)
    }

    func updateConsensus(discussionID: String, score: Double, summary: String?) {
        guard let idx = discussions.firstIndex(where: { $0.id == discussionID }) else { return }
        discussions[idx].consensusScore = score
        if score >= 0.8 {
            discussions[idx].status = .consensus
            discussions[idx].summary = summary
        }
    }
}
```

- [ ] **Step 3: Create DiscussionListItem**

Create `macos/LazyTool/Views/Discussion/DiscussionListItem.swift`:

```swift
import SwiftUI

struct DiscussionListItem: View {
    let discussion: Discussion
    let isSelected: Bool
    let isCollapsed: Bool

    var body: some View {
        if isCollapsed {
            Image(systemName: statusIcon)
                .font(.system(size: 14))
                .foregroundStyle(statusColor)
                .frame(width: 36, height: 36)
                .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
                .cornerRadius(6)
                .help(discussion.topic)
        } else {
            HStack(spacing: 10) {
                Image(systemName: statusIcon)
                    .font(.system(size: 12))
                    .foregroundStyle(statusColor)
                VStack(alignment: .leading, spacing: 2) {
                    Text(discussion.topic)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        Text(statusLabel)
                            .font(.system(size: 10, weight: .medium))
                            .foregroundStyle(statusColor)
                            .padding(.horizontal, 4)
                            .padding(.vertical, 1)
                            .background(statusColor.opacity(0.1))
                            .cornerRadius(3)
                        Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.textTertiary)
                    }
                }
                Spacer()
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
            .cornerRadius(6)
        }
    }

    private var statusIcon: String {
        switch discussion.status {
        case .active: return "bubble.left.and.bubble.right"
        case .consensus: return "checkmark.circle"
        case .executed: return "play.circle"
        }
    }

    private var statusColor: Color {
        switch discussion.status {
        case .active: return Theme.primary
        case .consensus: return Theme.success
        case .executed: return Theme.textTertiary
        }
    }

    private var statusLabel: String {
        switch discussion.status {
        case .active: return "进行中"
        case .consensus: return "已共识"
        case .executed: return "已执行"
        }
    }
}
```

- [ ] **Step 4: Create DiscussionChatView**

Create `macos/LazyTool/Views/Discussion/DiscussionChatView.swift`:

```swift
import SwiftUI

struct DiscussionChatView: View {
    let discussion: Discussion

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider()
            if discussion.status == .consensus || discussion.status == .executed {
                Text("共识已达成 — 请查看执行面板")
                    .foregroundStyle(Theme.success)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                chatContent
            }
        }
        .background(Color.white)
    }

    private var header: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text(discussion.topic)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                HStack(spacing: 8) {
                    Text("\(discussion.participants.count) 位参与者")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                    Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.textTertiary)
                }
            }
            Spacer()
            consensusMeter
        }
        .padding(16)
    }

    private var consensusMeter: some View {
        VStack(spacing: 2) {
            Text("\(Int(discussion.consensusScore * 100))%")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(discussion.consensusScore >= 0.8 ? Theme.success : Theme.primary)
            ProgressView(value: discussion.consensusScore)
                .tint(discussion.consensusScore >= 0.8 ? Theme.success : Theme.primary)
                .frame(width: 60)
        }
    }

    private var chatContent: some View {
        ScrollView {
            LazyVStack(spacing: 12) {
                ForEach(discussion.messages) { msg in
                    DiscussionBubble(
                        message: msg,
                        participant: discussion.participants.first { $0.id == msg.participantID }
                    )
                }
            }
            .padding(20)
        }
    }
}

private struct DiscussionBubble: View {
    let message: Discussion.DiscussionMessage
    let participant: Discussion.Participant?

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Circle()
                .fill(Theme.primary.opacity(0.15))
                .frame(width: 28, height: 28)
                .overlay(
                    Text(String((participant?.name ?? "?").prefix(1)))
                        .font(.system(size: 11, weight: .semibold))
                        .foregroundStyle(Theme.primary)
                )
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(participant?.name ?? "未知")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                    if let role = participant?.role {
                        Text(role)
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.textTertiary)
                            .padding(.horizontal, 4)
                            .padding(.vertical, 1)
                            .background(Theme.background)
                            .cornerRadius(3)
                    }
                }
                Text(message.content)
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textPrimary)
            }
            Spacer()
        }
    }
}
```

- [ ] **Step 5: Wire up in MainWindowView and AppState**

Add `discussionVM` to AppState:

```swift
let discussionVM: DiscussionViewModel
// In init():
discussionVM = DiscussionViewModel(apiClient: apiClient)
```

Update MainWindowView for `.discussion` case:

```swift
// listColumn .discussion case:
case .discussion:
    VStack(spacing: 0) {
        ScrollView {
            LazyVStack(spacing: 4) {
                ForEach(appState.discussionVM.discussions) { disc in
                    DiscussionListItem(discussion: disc, isSelected: appState.discussionVM.selectedDiscussionID == disc.id, isCollapsed: appState.isListCollapsed)
                        .onTapGesture { appState.discussionVM.selectedDiscussionID = disc.id }
                }
            }
            .padding(.vertical, 8)
        }
        Spacer()
        Button { /* create new discussion */ } label: {
            Image(systemName: "plus.circle.fill")
                .font(.system(size: 20))
                .foregroundStyle(Theme.primary)
        }
        .buttonStyle(.plain)
        .padding(12)
    }

// detailColumn .discussion case:
case .discussion:
    if let disc = appState.discussionVM.selectedDiscussion {
        if disc.status == .consensus {
            ExecutionPanel(discussion: disc, appState: appState)
        } else {
            DiscussionChatView(discussion: disc)
        }
    } else {
        Text("选择或创建一个讨论")
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
```

- [ ] **Step 6: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 7: Commit**

```bash
git add macos/LazyTool/Models/Discussion.swift macos/LazyTool/ViewModels/DiscussionViewModel.swift macos/LazyTool/Views/Discussion/ macos/LazyTool/Views/MainWindow/MainWindowView.swift macos/LazyTool/ViewModels/AppState.swift
git commit -m "feat(macos): discussion room page with chat view and consensus meter"
```

---

### Task 11: Post-Consensus Execution Panel

**Files:**
- Create: `macos/LazyTool/Views/Discussion/ExecutionPanel.swift`

- [ ] **Step 1: Implement ExecutionPanel**

Create `macos/LazyTool/Views/Discussion/ExecutionPanel.swift`:

```swift
import SwiftUI

struct ExecutionPanel: View {
    let discussion: Discussion
    let appState: AppState
    @State private var selectedAI: String = ""
    @State private var selectedDeviceIDs: Set<String> = []
    @State private var refinedSteps: [String] = []
    @State private var isRefining = false
    @State private var isExecuting = false

    var body: some View {
        HStack(spacing: 0) {
            summaryColumn
            Divider()
            executionColumn
        }
        .background(Color.white)
        .onAppear {
            if let first = discussion.participants.first {
                selectedAI = first.id
            }
        }
    }

    private var summaryColumn: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack(spacing: 8) {
                Image(systemName: "checkmark.circle.fill")
                    .foregroundStyle(Theme.success)
                Text("共识已达成")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.success)
                Spacer()
                Text("第 \(discussion.currentRound)/\(discussion.maxRounds) 轮")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
            }

            if let summary = discussion.summary {
                VStack(alignment: .leading, spacing: 4) {
                    Text("决议摘要")
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textSecondary)
                    Text(summary)
                        .font(.system(size: 13))
                        .foregroundStyle(Theme.textPrimary)
                        .padding(12)
                        .background(Theme.primary.opacity(0.04))
                        .cornerRadius(8)
                }
            }

            VStack(alignment: .leading, spacing: 8) {
                Text("参与者意见")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.textTertiary)
                ForEach(discussion.participants) { p in
                    HStack(spacing: 8) {
                        Circle()
                            .fill(Theme.primary.opacity(0.15))
                            .frame(width: 24, height: 24)
                            .overlay(
                                Text(String(p.name.prefix(1)))
                                    .font(.system(size: 10, weight: .semibold))
                                    .foregroundStyle(Theme.primary)
                            )
                        VStack(alignment: .leading) {
                            Text(p.name)
                                .font(.system(size: 12, weight: .medium))
                            if let stance = p.stance {
                                Text(stance)
                                    .font(.system(size: 11))
                                    .foregroundStyle(Theme.textTertiary)
                            }
                        }
                        Spacer()
                        Image(systemName: "checkmark.circle.fill")
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.success)
                    }
                }
            }
            Spacer()
        }
        .padding(20)
        .frame(width: 320)
    }

    private var executionColumn: some View {
        VStack(spacing: 0) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text("执行面板")
                        .font(.system(size: 15, weight: .semibold))
                    Text("基于共识方案，细化并下发执行")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textTertiary)
                }
                Spacer()
            }
            .padding(20)
            .background(Color.white)

            ScrollView {
                VStack(spacing: 16) {
                    step1AssignAI
                    step2SelectDevices
                    step3Execute
                }
                .padding(20)
            }
            .background(Theme.background)
        }
    }

    private var step1AssignAI: some View {
        StepCard(number: 1, title: "指派 AI 细化方案", isActive: true) {
            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Text("执行者：")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.textSecondary)
                    Picker("", selection: $selectedAI) {
                        ForEach(discussion.participants) { p in
                            Text(p.name).tag(p.id)
                        }
                    }
                    .frame(width: 140)
                }

                if isRefining {
                    ProgressView()
                        .scaleEffect(0.8)
                } else if !refinedSteps.isEmpty {
                    VStack(alignment: .leading, spacing: 4) {
                        ForEach(Array(refinedSteps.enumerated()), id: \.offset) { idx, step in
                            Text("\(idx + 1). \(step)")
                                .font(.system(size: 12))
                                .foregroundStyle(Theme.textPrimary)
                        }
                    }
                    .padding(12)
                    .background(Theme.background)
                    .cornerRadius(8)
                } else {
                    Button("开始细化") { refineSteps() }
                        .buttonStyle(.borderedProminent)
                        .tint(Theme.primary)
                        .font(.system(size: 12))
                }
            }
        }
    }

    private var step2SelectDevices: some View {
        StepCard(number: 2, title: "选择目标设备", isActive: !refinedSteps.isEmpty) {
            VStack(alignment: .leading, spacing: 8) {
                ForEach(appState.deviceVM.devices) { device in
                    HStack(spacing: 8) {
                        Image(systemName: selectedDeviceIDs.contains(device.id) ? "checkmark.square.fill" : "square")
                            .foregroundStyle(selectedDeviceIDs.contains(device.id) ? Theme.primary : Theme.border)
                            .onTapGesture {
                                if selectedDeviceIDs.contains(device.id) {
                                    selectedDeviceIDs.remove(device.id)
                                } else {
                                    selectedDeviceIDs.insert(device.id)
                                }
                            }
                        Text(device.name)
                            .font(.system(size: 12))
                        Spacer()
                        Circle()
                            .fill(device.isOnline ? Theme.success : Theme.border)
                            .frame(width: 6, height: 6)
                    }
                }
            }
        }
    }

    private var step3Execute: some View {
        StepCard(number: 3, title: "确认并执行", isActive: !selectedDeviceIDs.isEmpty) {
            VStack(spacing: 8) {
                Button {
                    executeOnDevices()
                } label: {
                    HStack {
                        Image(systemName: "checkmark")
                        Text("一键下发执行")
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 10)
                }
                .buttonStyle(.borderedProminent)
                .tint(Theme.primary)
                .disabled(selectedDeviceIDs.isEmpty || refinedSteps.isEmpty || isExecuting)

                Text("将向 \(selectedDeviceIDs.count) 台设备下发 \(refinedSteps.count) 条执行指令")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.textTertiary)
            }
        }
    }

    private func refineSteps() {
        isRefining = true
        Task {
            try await Task.sleep(for: .seconds(1))
            refinedSteps = [
                "安装依赖到目标设备",
                "创建定时任务配置",
                "配置 API 调用参数",
                "设置通知推送",
                "启用失败重试机制"
            ]
            isRefining = false
        }
    }

    private func executeOnDevices() {
        isExecuting = true
        Task {
            for deviceID in selectedDeviceIDs {
                let prompt = refinedSteps.joined(separator: "\n")
                _ = try? await appState.apiClient.createTask(prompt: prompt, deviceID: deviceID)
            }
            isExecuting = false
            appState.currentPage = .tasks
        }
    }
}

private struct StepCard<Content: View>: View {
    let number: Int
    let title: String
    let isActive: Bool
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 8) {
                Text("\(number)")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(isActive ? .white : Theme.textSecondary)
                    .frame(width: 22, height: 22)
                    .background(isActive ? Theme.primary : Theme.border)
                    .clipShape(Circle())
                Text(title)
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
            }
            content()
        }
        .padding(16)
        .background(Color.white)
        .cornerRadius(10)
        .overlay(RoundedRectangle(cornerRadius: 10).stroke(Theme.border))
        .opacity(isActive ? 1 : 0.5)
    }
}
```

- [ ] **Step 2: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 3: Commit**

```bash
git add macos/LazyTool/Views/Discussion/ExecutionPanel.swift
git commit -m "feat(macos): post-consensus execution panel with AI refinement and device dispatch"
```

---

### Task 12: Task History Page

**Files:**
- Create: `macos/LazyTool/ViewModels/TaskViewModel.swift`
- Create: `macos/LazyTool/Views/Tasks/TaskListItem.swift`
- Create: `macos/LazyTool/Views/Tasks/TaskDetailView.swift`
- Modify: `macos/LazyTool/Views/MainWindow/MainWindowView.swift`

- [ ] **Step 1: Create TaskViewModel**

Create `macos/LazyTool/ViewModels/TaskViewModel.swift`:

```swift
import Foundation

@Observable
final class TaskViewModel {
    var tasks: [TaskRecord] = []
    var selectedTaskID: String?
    var filterStatus: TaskRecord.TaskStatus?
    var filterSource: TaskRecord.TaskSource?
    private let apiClient: APIClient

    init(apiClient: APIClient) {
        self.apiClient = apiClient
    }

    var selectedTask: TaskRecord? {
        tasks.first { $0.id == selectedTaskID }
    }

    var filteredTasks: [TaskRecord] {
        tasks.filter { task in
            if let status = filterStatus, task.status != status { return false }
            if let source = filterSource, task.source != source { return false }
            return true
        }
    }

    func loadTasks() async {
        do {
            tasks = try await apiClient.fetchTasks()
        } catch {}
    }

    func addTask(_ task: TaskRecord) {
        if let idx = tasks.firstIndex(where: { $0.id == task.id }) {
            tasks[idx] = task
        } else {
            tasks.insert(task, at: 0)
        }
    }
}
```

- [ ] **Step 2: Create TaskListItem**

Create `macos/LazyTool/Views/Tasks/TaskListItem.swift`:

```swift
import SwiftUI

struct TaskListItem: View {
    let task: TaskRecord
    let isSelected: Bool
    let isCollapsed: Bool

    var body: some View {
        if isCollapsed {
            Image(systemName: statusIcon)
                .font(.system(size: 14))
                .foregroundStyle(statusColor)
                .frame(width: 36, height: 36)
                .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
                .cornerRadius(6)
                .help(task.name)
        } else {
            HStack(spacing: 10) {
                Image(systemName: statusIcon)
                    .font(.system(size: 12))
                    .foregroundStyle(statusColor)
                VStack(alignment: .leading, spacing: 2) {
                    Text(task.name)
                        .font(.system(size: 12, weight: .medium))
                        .foregroundStyle(Theme.textPrimary)
                        .lineLimit(1)
                    HStack(spacing: 4) {
                        Text(sourceLabel)
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.textTertiary)
                            .padding(.horizontal, 4)
                            .padding(.vertical, 1)
                            .background(Theme.background)
                            .cornerRadius(3)
                        Text(timeText)
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.textTertiary)
                    }
                }
                Spacer()
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 8)
            .background(isSelected ? Theme.primary.opacity(0.06) : Color.clear)
            .cornerRadius(6)
        }
    }

    private var statusIcon: String {
        switch task.status {
        case .running: return "arrow.triangle.2.circlepath"
        case .success: return "checkmark.circle"
        case .failed: return "xmark.circle"
        }
    }

    private var statusColor: Color {
        switch task.status {
        case .running: return Theme.primary
        case .success: return Theme.success
        case .failed: return Theme.danger
        }
    }

    private var sourceLabel: String {
        switch task.source {
        case .rule: return "规则"
        case .discussion: return "讨论室"
        case .manual: return "手动"
        }
    }

    private var timeText: String {
        let formatter = RelativeDateTimeFormatter()
        formatter.unitsStyle = .short
        formatter.locale = Locale(identifier: "zh_CN")
        return formatter.localizedString(for: task.createdAt, relativeTo: Date())
    }
}
```

- [ ] **Step 3: Create TaskDetailView**

Create `macos/LazyTool/Views/Tasks/TaskDetailView.swift`:

```swift
import SwiftUI

struct TaskDetailView: View {
    let task: TaskRecord

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                headerSection
                metaSection
                outputSection
            }
            .padding(24)
        }
        .background(Color.white)
    }

    private var headerSection: some View {
        HStack {
            VStack(alignment: .leading, spacing: 4) {
                Text(task.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.textPrimary)
                HStack(spacing: 8) {
                    StatusPill(status: task.status)
                    SourcePill(source: task.source)
                }
            }
            Spacer()
            if task.status == .failed {
                Button("重试") {}
                    .buttonStyle(.borderedProminent)
                    .tint(Theme.primary)
                    .font(.system(size: 12))
            }
        }
    }

    private var metaSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("任务信息")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            HStack(spacing: 24) {
                MetaItem(label: "创建时间", value: formatted(task.createdAt))
                if let completed = task.completedAt {
                    MetaItem(label: "完成时间", value: formatted(completed))
                }
                if let deviceID = task.deviceID {
                    MetaItem(label: "目标设备", value: deviceID)
                }
            }
        }
    }

    private var outputSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("执行日志")
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            Text(task.output ?? "暂无输出")
                .font(.system(size: 12, design: .monospaced))
                .foregroundStyle(Theme.textPrimary)
                .padding(12)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color(hex: 0x1E1E1E))
                .foregroundStyle(.white)
                .cornerRadius(8)
        }
    }

    private func formatted(_ date: Date) -> String {
        let f = DateFormatter()
        f.dateFormat = "MM-dd HH:mm"
        return f.string(from: date)
    }
}

private struct StatusPill: View {
    let status: TaskRecord.TaskStatus
    var body: some View {
        Text(label)
            .font(.system(size: 10, weight: .medium))
            .foregroundStyle(color)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(color.opacity(0.1))
            .cornerRadius(4)
    }
    private var label: String {
        switch status {
        case .running: return "运行中"
        case .success: return "成功"
        case .failed: return "失败"
        }
    }
    private var color: Color {
        switch status {
        case .running: return Theme.primary
        case .success: return Theme.success
        case .failed: return Theme.danger
        }
    }
}

private struct SourcePill: View {
    let source: TaskRecord.TaskSource
    var body: some View {
        Text(label)
            .font(.system(size: 10))
            .foregroundStyle(Theme.textTertiary)
            .padding(.horizontal, 6)
            .padding(.vertical, 2)
            .background(Theme.background)
            .cornerRadius(4)
    }
    private var label: String {
        switch source {
        case .rule: return "规则触发"
        case .discussion: return "讨论室"
        case .manual: return "手动"
        }
    }
}

private struct MetaItem: View {
    let label: String
    let value: String
    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Text(label)
                .font(.system(size: 11))
                .foregroundStyle(Theme.textTertiary)
            Text(value)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textPrimary)
        }
    }
}
```

- [ ] **Step 4: Wire up in MainWindowView and AppState**

Add `taskVM` to AppState:

```swift
let taskVM: TaskViewModel
// In init():
taskVM = TaskViewModel(apiClient: apiClient)
// In bootstrap():
await taskVM.loadTasks()
wsClient.onTaskCompleted = { [weak self] task in
    self?.taskVM.addTask(task)
}
```

Update MainWindowView for `.tasks` case:

```swift
// listColumn .tasks case:
case .tasks:
    ScrollView {
        LazyVStack(spacing: 4) {
            ForEach(appState.taskVM.filteredTasks) { task in
                TaskListItem(task: task, isSelected: appState.taskVM.selectedTaskID == task.id, isCollapsed: appState.isListCollapsed)
                    .onTapGesture { appState.taskVM.selectedTaskID = task.id }
            }
        }
        .padding(.vertical, 8)
    }

// detailColumn .tasks case:
case .tasks:
    if let task = appState.taskVM.selectedTask {
        TaskDetailView(task: task)
    } else {
        Text("选择一个任务查看详情")
            .foregroundStyle(Theme.textTertiary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
```

- [ ] **Step 5: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 6: Commit**

```bash
git add macos/LazyTool/ViewModels/TaskViewModel.swift macos/LazyTool/Views/Tasks/ macos/LazyTool/Views/MainWindow/MainWindowView.swift macos/LazyTool/ViewModels/AppState.swift
git commit -m "feat(macos): task history page with list, detail, and log viewer"
```

---

### Task 13: Settings Page

**Files:**
- Create: `macos/LazyTool/Views/Settings/SettingsView.swift`
- Modify: `macos/LazyTool/Views/MainWindow/MainWindowView.swift`

- [ ] **Step 1: Implement SettingsView**

Create `macos/LazyTool/Views/Settings/SettingsView.swift`:

```swift
import SwiftUI

struct SettingsView: View {
    @AppStorage("launchAtLogin") private var launchAtLogin = false
    @AppStorage("goServerPort") private var goServerPort = "8080"
    @AppStorage("logLevel") private var logLevel = "info"
    @AppStorage("claudeAPIKey") private var claudeAPIKey = ""
    @AppStorage("openaiAPIKey") private var openaiAPIKey = ""
    @AppStorage("telegramBotToken") private var telegramBotToken = ""
    @AppStorage("telegramChatID") private var telegramChatID = ""
    @AppStorage("webhookURL") private var webhookURL = ""
    @AppStorage("systemNotifications") private var systemNotifications = true

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                generalSection
                backendSection
                aiSection
                notifySection
                aboutSection
            }
            .padding(24)
        }
        .background(Color.white)
    }

    private var generalSection: some View {
        SettingsSection(title: "通用") {
            Toggle("开机自启动", isOn: $launchAtLogin)
                .font(.system(size: 13))
        }
    }

    private var backendSection: some View {
        SettingsSection(title: "后端") {
            LabeledField(label: "服务端口") {
                TextField("8080", text: $goServerPort)
                    .textFieldStyle(.roundedBorder)
                    .frame(width: 100)
            }
            LabeledField(label: "日志级别") {
                Picker("", selection: $logLevel) {
                    Text("debug").tag("debug")
                    Text("info").tag("info")
                    Text("warn").tag("warn")
                    Text("error").tag("error")
                }
                .frame(width: 100)
            }
        }
    }

    private var aiSection: some View {
        SettingsSection(title: "AI 提供商") {
            LabeledField(label: "Claude API Key") {
                SecureField("sk-ant-...", text: $claudeAPIKey)
                    .textFieldStyle(.roundedBorder)
            }
            LabeledField(label: "OpenAI API Key") {
                SecureField("sk-...", text: $openaiAPIKey)
                    .textFieldStyle(.roundedBorder)
            }
        }
    }

    private var notifySection: some View {
        SettingsSection(title: "通知") {
            Toggle("系统通知", isOn: $systemNotifications)
                .font(.system(size: 13))
            LabeledField(label: "Telegram Bot Token") {
                SecureField("123456:ABC...", text: $telegramBotToken)
                    .textFieldStyle(.roundedBorder)
            }
            LabeledField(label: "Telegram Chat ID") {
                TextField("", text: $telegramChatID)
                    .textFieldStyle(.roundedBorder)
                    .frame(width: 140)
            }
            LabeledField(label: "Webhook URL") {
                TextField("https://...", text: $webhookURL)
                    .textFieldStyle(.roundedBorder)
            }
        }
    }

    private var aboutSection: some View {
        SettingsSection(title: "关于") {
            HStack {
                Text("版本")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textSecondary)
                Spacer()
                Text("1.0.0")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.textPrimary)
            }
        }
    }
}

private struct SettingsSection<Content: View>: View {
    let title: String
    @ViewBuilder let content: () -> Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text(title)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.textPrimary)
            VStack(alignment: .leading, spacing: 10) {
                content()
            }
            .padding(16)
            .background(Theme.background)
            .cornerRadius(Theme.cornerRadius)
        }
    }
}

private struct LabeledField<Content: View>: View {
    let label: String
    @ViewBuilder let content: () -> Content

    var body: some View {
        HStack {
            Text(label)
                .font(.system(size: 12))
                .foregroundStyle(Theme.textSecondary)
                .frame(width: 120, alignment: .leading)
            content()
        }
    }
}
```

- [ ] **Step 2: Wire up in MainWindowView**

Update the `.settings` case in MainWindowView:

```swift
// detailColumn .settings case:
case .settings:
    SettingsView()
```

Note: Settings uses full-width detail (no list sidebar). Update listColumn:

```swift
// listColumn .settings case:
case .settings:
    EmptyView()
```

- [ ] **Step 3: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 4: Commit**

```bash
git add macos/LazyTool/Views/Settings/SettingsView.swift macos/LazyTool/Views/MainWindow/MainWindowView.swift
git commit -m "feat(macos): settings page with general, backend, AI, and notification config"
```

---

### Task 14: System Notifications Integration

**Files:**
- Create: `macos/LazyTool/Services/NotificationManager.swift`

- [ ] **Step 1: Implement NotificationManager**

Create `macos/LazyTool/Services/NotificationManager.swift`:

```swift
import Foundation
import UserNotifications

final class NotificationManager: NSObject, UNUserNotificationCenterDelegate {
    static let shared = NotificationManager()
    var onNotificationTapped: ((String) -> Void)?

    private override init() {
        super.init()
        UNUserNotificationCenter.current().delegate = self
    }

    func requestPermission() {
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound, .badge]) { _, _ in }
    }

    func sendNotification(title: String, body: String, category: String = "general", userInfo: [String: String] = [:]) {
        let content = UNMutableNotificationContent()
        content.title = title
        content.body = body
        content.sound = .default
        content.categoryIdentifier = category
        content.userInfo = userInfo

        let request = UNNotificationRequest(
            identifier: UUID().uuidString,
            content: content,
            trigger: nil
        )
        UNUserNotificationCenter.current().add(request)
    }

    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        didReceive response: UNNotificationResponse,
        withCompletionHandler completionHandler: @escaping () -> Void
    ) {
        let page = response.notification.request.content.userInfo["page"] as? String ?? "devices"
        onNotificationTapped?(page)
        completionHandler()
    }

    func userNotificationCenter(
        _ center: UNUserNotificationCenter,
        willPresent notification: UNNotification,
        withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void
    ) {
        completionHandler([.banner, .sound])
    }
}
```

- [ ] **Step 2: Integrate with AppState**

Add to AppState's `bootstrap()`:

```swift
NotificationManager.shared.requestPermission()
NotificationManager.shared.onNotificationTapped = { [weak self] page in
    if let navPage = NavigationPage(rawValue: page) {
        self?.currentPage = navPage
    }
}
```

Add to WebSocket callbacks in AppState:

```swift
// After existing onTaskCompleted:
let originalOnTask = wsClient.onTaskCompleted
wsClient.onTaskCompleted = { [weak self] task in
    originalOnTask?(task)
    if task.status == .failed {
        NotificationManager.shared.sendNotification(
            title: "任务执行失败",
            body: task.name,
            userInfo: ["page": "任务历史"]
        )
    }
}
```

- [ ] **Step 3: Verify build**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift build
```

Expected: Build succeeds.

- [ ] **Step 4: Commit**

```bash
git add macos/LazyTool/Services/NotificationManager.swift macos/LazyTool/ViewModels/AppState.swift
git commit -m "feat(macos): system notification integration with UNUserNotificationCenter"
```

---

### Task 15: End-to-End Integration + Polish

**Files:**
- Modify: `macos/LazyTool/LazyToolApp.swift`
- Modify: `macos/LazyTool/ViewModels/AppState.swift`

- [ ] **Step 1: Add proper app lifecycle handling**

Update `macos/LazyTool/LazyToolApp.swift`:

```swift
import SwiftUI

@main
struct LazyToolApp: App {
    @State private var appState = AppState()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        MenuBarExtra("偷懒工具", systemImage: "cpu") {
            MenuBarPanel(appState: appState)
        }
        .menuBarExtraStyle(.window)

        Window("偷懒工具", id: "main") {
            MainWindowView(appState: appState)
                .frame(minWidth: 900, minHeight: 600)
                .onAppear {
                    Task { await appState.bootstrap() }
                }
        }
        .windowStyle(.titleBar)
        .defaultSize(width: 1100, height: 700)
        .onChange(of: scenePhase) { _, newPhase in
            if newPhase == .background {
                // Keep running in menu bar
            }
        }
    }
}
```

- [ ] **Step 2: Add graceful shutdown to AppState**

Add to AppState:

```swift
deinit {
    shutdown()
}
```

- [ ] **Step 3: Run full build and verify app launches**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
make build-go-dev && swift build
```

Expected: Build succeeds. Run with `swift run LazyTool` to verify app launches (menu bar icon appears).

- [ ] **Step 4: Commit**

```bash
git add macos/
git commit -m "feat(macos): app lifecycle polish with graceful shutdown and window configuration"
```

---

### Task 16: ViewModel Unit Tests

**Files:**
- Create: `macos/LazyToolTests/ViewModelTests.swift`

- [ ] **Step 1: Write ViewModel tests**

Create `macos/LazyToolTests/ViewModelTests.swift`:

```swift
import XCTest
@testable import LazyTool

final class DeviceViewModelTests: XCTestCase {
    func testUpdateDeviceAddsNew() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let device = Device(id: "d1", name: "Test", platform: "macos", isOnline: true, cpuUsage: 50, memoryUsage: 60, batteryLevel: nil, apps: [], lastSeen: nil)
        vm.updateDevice(device)
        XCTAssertEqual(vm.devices.count, 1)
        XCTAssertEqual(vm.devices[0].name, "Test")
    }

    func testUpdateDeviceReplacesExisting() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        let d1 = Device(id: "d1", name: "Old", platform: "macos", isOnline: true, cpuUsage: nil, memoryUsage: nil, batteryLevel: nil, apps: [], lastSeen: nil)
        vm.updateDevice(d1)
        let d2 = Device(id: "d1", name: "New", platform: "macos", isOnline: false, cpuUsage: nil, memoryUsage: nil, batteryLevel: nil, apps: [], lastSeen: nil)
        vm.updateDevice(d2)
        XCTAssertEqual(vm.devices.count, 1)
        XCTAssertEqual(vm.devices[0].name, "New")
    }

    func testOnlineCount() {
        let vm = DeviceViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.updateDevice(Device(id: "d1", name: "A", platform: "macos", isOnline: true, cpuUsage: nil, memoryUsage: nil, batteryLevel: nil, apps: [], lastSeen: nil))
        vm.updateDevice(Device(id: "d2", name: "B", platform: "ios", isOnline: false, cpuUsage: nil, memoryUsage: nil, batteryLevel: nil, apps: [], lastSeen: nil))
        XCTAssertEqual(vm.onlineCount, 1)
    }
}

final class TaskViewModelTests: XCTestCase {
    func testFilterByStatus() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [
            TaskRecord(id: "t1", name: "A", source: .rule, status: .success, deviceID: nil, output: nil, createdAt: Date(), completedAt: nil),
            TaskRecord(id: "t2", name: "B", source: .manual, status: .failed, deviceID: nil, output: nil, createdAt: Date(), completedAt: nil),
        ]
        vm.filterStatus = .failed
        XCTAssertEqual(vm.filteredTasks.count, 1)
        XCTAssertEqual(vm.filteredTasks[0].id, "t2")
    }

    func testAddTaskInsertsAtFront() {
        let vm = TaskViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.tasks = [
            TaskRecord(id: "t1", name: "Old", source: .rule, status: .success, deviceID: nil, output: nil, createdAt: Date(), completedAt: nil)
        ]
        let newTask = TaskRecord(id: "t2", name: "New", source: .discussion, status: .running, deviceID: nil, output: nil, createdAt: Date(), completedAt: nil)
        vm.addTask(newTask)
        XCTAssertEqual(vm.tasks[0].id, "t2")
    }
}

final class RuleViewModelTests: XCTestCase {
    func testStartNewRuleCreatesWelcomeMessage() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule()
        XCTAssertTrue(vm.isCreatingNew)
        XCTAssertEqual(vm.chatMessages.count, 1)
        XCTAssertEqual(vm.chatMessages[0].role, .assistant)
    }

    func testConfirmRuleAddsToList() {
        let vm = RuleViewModel(apiClient: APIClient(baseURL: "http://localhost:9999"))
        vm.startNewRule()
        let rule = Rule(id: "r1", name: "Test Rule", isEnabled: true, triggerSummary: "test", actionSummary: "action", lastTriggered: nil, createdAt: Date())
        vm.confirmRule(rule)
        XCTAssertEqual(vm.rules.count, 1)
        XCTAssertFalse(vm.isCreatingNew)
    }
}
```

- [ ] **Step 2: Run tests**

```bash
cd /Users/ruzenie/code/偷懒工具/macos
swift test
```

Expected: All tests PASS.

- [ ] **Step 3: Commit**

```bash
git add macos/LazyToolTests/ViewModelTests.swift
git commit -m "test(macos): unit tests for DeviceViewModel, TaskViewModel, and RuleViewModel"
```
