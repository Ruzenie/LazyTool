import Foundation

public struct WSMessage: Codable {
    public let type: String
    public let data: AnyCodable?
}

public struct AnyCodable: Codable {
    public let value: Any

    public init(_ value: Any) { self.value = value }

    public init(from decoder: Decoder) throws {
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

    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        if let str = value as? String { try container.encode(str) }
        else if let num = value as? Double { try container.encode(num) }
        else if let bool = value as? Bool { try container.encode(bool) }
        else { try container.encodeNil() }
    }
}

@Observable
public final class WebSocketClient {
    public private(set) var isConnected = false
    private var task: URLSessionWebSocketTask?
    private let url: URL
    public var onDeviceUpdate: ((Device) -> Void)?
    public var onTaskCompleted: ((TaskRecord) -> Void)?
    public var onAgentSessionEvent: ((HostedAgentSessionEvent) -> Void)?
    public var onWorkflowRunCompleted: ((WorkflowRun) -> Void)?
    public var onAutomationExecuted: ((AutomationExecutedEvent) -> Void)?
    public var onUIAction: ((UIActionEvent) -> Void)?

    public struct UIActionEvent: Codable {
        public let action: String
        public let target: String
        public let params: [String: String]?
    }

    public struct AutomationExecutedEvent: Codable {
        public let id: String
        public let action: String
        public let status: String
        public let summary: String
        public let target: String?

        enum CodingKeys: String, CodingKey {
            case id, action, status, summary, target
        }
    }

    public init(url: URL = URL(string: "ws://localhost:8080/ws")!) {
        self.url = url
    }

    public func connect() {
        let session = URLSession(configuration: .default)
        task = session.webSocketTask(with: url)
        task?.resume()
        isConnected = true
        receiveLoop()
    }

    public func disconnect() {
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
        case "workflow.run.completed":
            if let runData = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
               let run = try? decoder.decode(WorkflowRun.self, from: runData) {
                Task { @MainActor in self.onWorkflowRunCompleted?(run) }
            }
        case "automation.executed":
            if let data = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
               let event = try? decoder.decode(AutomationExecutedEvent.self, from: data) {
                Task { @MainActor in self.onAutomationExecuted?(event) }
            }
        case "ui.action":
            if let data = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
               let event = try? decoder.decode(UIActionEvent.self, from: data) {
                Task { @MainActor in self.onUIAction?(event) }
            }
        case "agent.started", "agent.output", "agent.input", "agent.waiting_input", "agent.message", "agent.completed", "agent.failed", "agent.cancelled":
            if let eventData = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
               let event = try? decoder.decode(HostedAgentSessionEvent.self, from: eventData) {
                Task { @MainActor in self.onAgentSessionEvent?(event) }
            }
        default:
            break
        }
    }
}
