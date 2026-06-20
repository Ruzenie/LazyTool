import Foundation

@Observable
public final class BackendEventClient {
    public private(set) var isConnected = false
    private let transport: BackendTransport
    private let authToken: String
    private var task: Task<Void, Never>?

    public var onDeviceUpdate: ((Device) -> Void)?
    public var onTaskCompleted: ((TaskRecord) -> Void)?
    public var onAgentSessionEvent: ((HostedAgentSessionEvent) -> Void)?
    public var onWorkflowRunCompleted: ((WorkflowRun) -> Void)?
    public var onAutomationExecuted: ((WebSocketClient.AutomationExecutedEvent) -> Void)?
    public var onUIAction: ((WebSocketClient.UIActionEvent) -> Void)?

    public init(transport: BackendTransport, authToken: String) {
        self.transport = transport
        self.authToken = authToken
    }

    public func connect() {
        disconnect()
        isConnected = true
        task = Task { [weak self] in
            guard let self else { return }
            do {
                let stream = try await transport.stream(BackendRequest(
                    method: "GET",
                    path: "/api/events",
                    headers: ["Accept": "application/x-ndjson"],
                    authToken: authToken
                ))
                for try await line in stream {
                    self.handleEventData(line)
                }
            } catch {
                await MainActor.run { self.isConnected = false }
            }
        }
    }

    public func disconnect() {
        task?.cancel()
        task = nil
        isConnected = false
    }

    public static func decodeEvent(from data: Data) throws -> WSMessage {
        try JSONDecoder().decode(WSMessage.self, from: data)
    }

    private func handleEventData(_ data: Data) {
        let decoder = JSONDecoder.lazyTool
        guard let wsMsg = try? Self.decodeEvent(from: data) else { return }
        switch wsMsg.type {
        case "device.update":
            decodePayload(Device.self, wsMsg: wsMsg, decoder: decoder, callback: onDeviceUpdate)
        case "task.completed":
            decodePayload(TaskRecord.self, wsMsg: wsMsg, decoder: decoder, callback: onTaskCompleted)
        case "workflow.run.completed":
            decodePayload(WorkflowRun.self, wsMsg: wsMsg, decoder: decoder, callback: onWorkflowRunCompleted)
        case "automation.executed":
            decodePayload(WebSocketClient.AutomationExecutedEvent.self, wsMsg: wsMsg, decoder: decoder, callback: onAutomationExecuted)
        case "ui.action":
            decodePayload(WebSocketClient.UIActionEvent.self, wsMsg: wsMsg, decoder: decoder, callback: onUIAction)
        case "agent.started", "agent.output", "agent.input", "agent.waiting_input", "agent.message", "agent.completed", "agent.failed", "agent.cancelled":
            decodePayload(HostedAgentSessionEvent.self, wsMsg: wsMsg, decoder: decoder, callback: onAgentSessionEvent)
        default:
            break
        }
    }

    private func decodePayload<T: Decodable>(
        _ type: T.Type,
        wsMsg: WSMessage,
        decoder: JSONDecoder,
        callback: ((T) -> Void)?
    ) {
        guard let data = try? JSONSerialization.data(withJSONObject: wsMsg.data?.value ?? [:]),
              let value = try? decoder.decode(type, from: data) else { return }
        Task { @MainActor in callback?(value) }
    }
}
