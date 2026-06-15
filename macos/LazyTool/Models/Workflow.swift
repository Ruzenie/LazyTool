import Foundation
import SwiftUI

public enum WorkflowStatus: String, Codable, Equatable, CaseIterable {
    case draft
    case enabled
    case disabled
}

public enum WorkflowSource: String, Codable, Equatable {
    case agentDraft = "agent_draft"
    case manual
}

public enum WorkflowNodeType: String, Codable, Equatable, CaseIterable {
    case triggerManual = "trigger.manual"
    case conditionIf = "condition.if"
    case automationAction = "automation.action"
    case agentStep = "agent.step"
    case searchStep = "search.step"
    case humanConfirm = "human.confirm"
    case outputNotify = "output.notify"
    case httpRequest = "http.request"
    case switchMulti = "switch.multi"
    case dataSet = "data.set"
    case delay = "control.delay"
    case llmChat = "llm.chat"
    case workflowCall = "workflow.call"
    case forEach = "workflow.foreach"
}

public enum WorkflowNodeStatus: String, Codable, Equatable {
    case ready
    case needsConfig = "needs_config"
    case unsupported
}

public struct WorkflowPosition: Codable, Equatable {
    public var x: Double
    public var y: Double

    public init(x: Double, y: Double) {
        self.x = x
        self.y = y
    }
}

public enum WorkflowIOType: String, Codable, Equatable, CaseIterable {
    case text
    case report
    case json
    case image
    case file
    case folder
    case asset
    case assetList = "asset_list"
    case url
}

public struct WorkflowPort: Codable, Equatable, Identifiable {
    public var id: String
    public var name: String
    public var type: WorkflowIOType
    public var required: Bool
    public var description: String

    public init(
        id: String,
        name: String = "",
        type: WorkflowIOType,
        required: Bool = false,
        description: String = ""
    ) {
        self.id = id
        self.name = name
        self.type = type
        self.required = required
        self.description = description
    }

    private enum CodingKeys: String, CodingKey {
        case id, name, type, required, description
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        name = try container.decodeIfPresent(String.self, forKey: .name) ?? ""
        type = try container.decode(WorkflowIOType.self, forKey: .type)
        required = try container.decodeIfPresent(Bool.self, forKey: .required) ?? false
        description = try container.decodeIfPresent(String.self, forKey: .description) ?? ""
    }
}

public struct WorkflowNode: Codable, Equatable, Identifiable {
    public var id: String
    public var type: WorkflowNodeType
    public var title: String
    public var summary: String
    public var position: WorkflowPosition
    public var status: WorkflowNodeStatus
    public var config: [String: JSONValue]
    public var inputPorts: [WorkflowPort]
    public var outputPorts: [WorkflowPort]

    public init(
        id: String,
        type: WorkflowNodeType,
        title: String,
        summary: String = "",
        position: WorkflowPosition,
        status: WorkflowNodeStatus,
        config: [String: JSONValue] = [:],
        inputPorts: [WorkflowPort] = [],
        outputPorts: [WorkflowPort] = []
    ) {
        self.id = id
        self.type = type
        self.title = title
        self.summary = summary
        self.position = position
        self.status = status
        self.config = config
        self.inputPorts = inputPorts
        self.outputPorts = outputPorts
    }

    private enum CodingKeys: String, CodingKey {
        case id, type, title, summary, position, status, config
        case inputPorts = "input_ports"
        case outputPorts = "output_ports"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        type = try container.decode(WorkflowNodeType.self, forKey: .type)
        title = try container.decode(String.self, forKey: .title)
        summary = try container.decodeIfPresent(String.self, forKey: .summary) ?? ""
        position = try container.decode(WorkflowPosition.self, forKey: .position)
        status = try container.decode(WorkflowNodeStatus.self, forKey: .status)
        config = try container.decodeIfPresent([String: JSONValue].self, forKey: .config) ?? [:]
        inputPorts = try container.decodeIfPresent([WorkflowPort].self, forKey: .inputPorts) ?? []
        outputPorts = try container.decodeIfPresent([WorkflowPort].self, forKey: .outputPorts) ?? []
    }
}

public struct WorkflowEdge: Codable, Equatable, Identifiable {
    public var id: String
    public var sourceNodeID: String
    public var targetNodeID: String
    public var label: String

    private enum CodingKeys: String, CodingKey {
        case id
        case sourceNodeID = "source_node_id"
        case targetNodeID = "target_node_id"
        case label
    }

    public init(id: String, sourceNodeID: String, targetNodeID: String, label: String = "") {
        self.id = id
        self.sourceNodeID = sourceNodeID
        self.targetNodeID = targetNodeID
        self.label = label
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        sourceNodeID = try container.decode(String.self, forKey: .sourceNodeID)
        targetNodeID = try container.decode(String.self, forKey: .targetNodeID)
        label = try container.decodeIfPresent(String.self, forKey: .label) ?? ""
    }
}

public struct Workflow: Codable, Equatable, Identifiable {
    public var id: String
    public var name: String
    public var description: String
    public var status: WorkflowStatus
    public var source: WorkflowSource
    public var nodes: [WorkflowNode]
    public var edges: [WorkflowEdge]
    public var createdAt: Date
    public var updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, name, description, status, source, nodes, edges
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }

    public init(
        id: String,
        name: String,
        description: String,
        status: WorkflowStatus,
        source: WorkflowSource,
        nodes: [WorkflowNode],
        edges: [WorkflowEdge],
        createdAt: Date,
        updatedAt: Date
    ) {
        self.id = id
        self.name = name
        self.description = description
        self.status = status
        self.source = source
        self.nodes = nodes
        self.edges = edges
        self.createdAt = createdAt
        self.updatedAt = updatedAt
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        name = try container.decode(String.self, forKey: .name)
        description = try container.decodeIfPresent(String.self, forKey: .description) ?? ""
        status = try container.decode(WorkflowStatus.self, forKey: .status)
        source = try container.decode(WorkflowSource.self, forKey: .source)
        nodes = try container.decodeIfPresent([WorkflowNode].self, forKey: .nodes) ?? []
        edges = try container.decodeIfPresent([WorkflowEdge].self, forKey: .edges) ?? []
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        updatedAt = try container.decode(Date.self, forKey: .updatedAt)
    }

    public var needsConfigCount: Int {
        nodes.filter { $0.status == .needsConfig }.count
    }

    public var previewableActionCount: Int {
        nodes.filter { $0.type == .automationAction && $0.status == .ready }.count
    }
}

public enum WorkflowRunStatus: String, Codable, Equatable {
    case queued
    case running
    case waiting
    case succeeded
    case failed
    case blocked
    case cancelled
}

public enum WorkflowRunNodeStatus: String, Codable, Equatable {
    case pending
    case running
    case waiting
    case succeeded
    case failed
    case blocked
    case skipped
    case cancelled
}

extension WorkflowRunStatus {
    public var label: String {
        switch self {
        case .queued: return "等待"
        case .running: return "运行中"
        case .waiting: return "待确认"
        case .succeeded: return "完成"
        case .failed: return "失败"
        case .blocked: return "阻塞"
        case .cancelled: return "取消"
        }
    }

    public var icon: String {
        switch self {
        case .queued: return "clock"
        case .running: return "play.fill"
        case .waiting: return "questionmark.circle.fill"
        case .succeeded: return "checkmark.circle.fill"
        case .failed: return "xmark.octagon.fill"
        case .blocked: return "exclamationmark.triangle.fill"
        case .cancelled: return "stop.circle.fill"
        }
    }

    public var color: Color {
        switch self {
        case .queued: return Theme.textTertiary
        case .running: return Theme.primary
        case .waiting: return Theme.warning
        case .succeeded: return Theme.success
        case .failed: return Theme.danger
        case .blocked: return Theme.warning
        case .cancelled: return Theme.textTertiary
        }
    }

    public var isCancelable: Bool {
        switch self {
        case .queued, .running, .waiting:
            return true
        case .succeeded, .failed, .blocked, .cancelled:
            return false
        }
    }
}

extension WorkflowRunNodeStatus {
    public var label: String {
        switch self {
        case .pending: return "等待"
        case .running: return "运行中"
        case .waiting: return "待确认"
        case .succeeded: return "完成"
        case .failed: return "失败"
        case .blocked: return "阻塞"
        case .skipped: return "跳过"
        case .cancelled: return "取消"
        }
    }

    public var icon: String {
        switch self {
        case .pending: return "clock"
        case .running: return "play.fill"
        case .waiting: return "questionmark.circle.fill"
        case .succeeded: return "checkmark.circle.fill"
        case .failed: return "xmark.octagon.fill"
        case .blocked: return "exclamationmark.triangle.fill"
        case .skipped: return "forward.fill"
        case .cancelled: return "stop.circle.fill"
        }
    }

    public var color: Color {
        switch self {
        case .pending: return Theme.textTertiary
        case .running: return Theme.primary
        case .waiting: return Theme.warning
        case .succeeded: return Theme.success
        case .failed: return Theme.danger
        case .blocked: return Theme.warning
        case .skipped: return Theme.textTertiary
        case .cancelled: return Theme.textTertiary
        }
    }
}

public struct WorkflowRun: Codable, Equatable, Identifiable {
    public let id: String
    public let workflowID: String
    public let status: WorkflowRunStatus
    public let summary: String?
    public let error: String?
    public let trigger: String
    public let workflowSnapshot: Workflow
    public let nodes: [WorkflowRunNode]
    public let events: [WorkflowRunEvent]
    public let createdAt: Date
    public let startedAt: Date?
    public let completedAt: Date?

    private enum CodingKeys: String, CodingKey {
        case id, status, summary, error, trigger, nodes, events
        case workflowID = "workflow_id"
        case workflowSnapshot = "workflow_snapshot"
        case createdAt = "created_at"
        case startedAt = "started_at"
        case completedAt = "completed_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        workflowID = try container.decode(String.self, forKey: .workflowID)
        status = try container.decode(WorkflowRunStatus.self, forKey: .status)
        summary = try container.decodeIfPresent(String.self, forKey: .summary)
        error = try container.decodeIfPresent(String.self, forKey: .error)
        trigger = try container.decode(String.self, forKey: .trigger)
        workflowSnapshot = try container.decode(Workflow.self, forKey: .workflowSnapshot)
        nodes = try container.decodeIfPresent([WorkflowRunNode].self, forKey: .nodes) ?? []
        events = try container.decodeIfPresent([WorkflowRunEvent].self, forKey: .events) ?? []
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        startedAt = try container.decodeIfPresent(Date.self, forKey: .startedAt)
        completedAt = try container.decodeIfPresent(Date.self, forKey: .completedAt)
    }
}

public struct WorkflowRunNode: Codable, Equatable, Identifiable {
    public let runID: String
    public let nodeID: String
    public let title: String
    public let type: WorkflowNodeType
    public let status: WorkflowRunNodeStatus
    public let input: [String: JSONValue]
    public let output: [String: JSONValue]
    public let logs: [String]
    public let error: String?
    public let externalRef: [String: String]
    public let outputRefs: [WorkflowOutputRef]
    public let startedAt: Date?
    public let completedAt: Date?
    public let durationMS: Int64?

    public var id: String { nodeID }

    public var outputSummary: String {
        for key in ["answer", "result", "message"] {
            guard let text = output[key]?.displayText,
                  !text.isEmpty else { continue }
            return text
        }
        if output["delivered"] == .bool(true) {
            return "delivered"
        }
        return ""
    }

    private enum CodingKeys: String, CodingKey {
        case title, type, status, input, output, logs, error
        case runID = "run_id"
        case nodeID = "node_id"
        case externalRef = "external_ref"
        case outputRefs = "output_refs"
        case startedAt = "started_at"
        case completedAt = "completed_at"
        case durationMS = "duration_ms"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        runID = try container.decode(String.self, forKey: .runID)
        nodeID = try container.decode(String.self, forKey: .nodeID)
        title = try container.decode(String.self, forKey: .title)
        type = try container.decode(WorkflowNodeType.self, forKey: .type)
        status = try container.decode(WorkflowRunNodeStatus.self, forKey: .status)
        input = try container.decodeIfPresent([String: JSONValue].self, forKey: .input) ?? [:]
        output = try container.decodeIfPresent([String: JSONValue].self, forKey: .output) ?? [:]
        logs = try container.decodeIfPresent([String].self, forKey: .logs) ?? []
        error = try container.decodeIfPresent(String.self, forKey: .error)
        externalRef = try container.decodeIfPresent([String: String].self, forKey: .externalRef) ?? [:]
        outputRefs = try container.decodeIfPresent([WorkflowOutputRef].self, forKey: .outputRefs) ?? []
        startedAt = try container.decodeIfPresent(Date.self, forKey: .startedAt)
        completedAt = try container.decodeIfPresent(Date.self, forKey: .completedAt)
        durationMS = try container.decodeIfPresent(Int64.self, forKey: .durationMS)
    }
}

public enum WorkflowOutputCaptureStatus: String, Codable, Equatable {
    case stored
    case skipped
    case failed
}

public struct WorkflowOutputRef: Codable, Equatable, Identifiable {
    public let portID: String
    public let type: WorkflowIOType
    public let status: WorkflowOutputCaptureStatus
    public let assetID: String?
    public let resultID: String?
    public let uri: String?
    public let error: String?

    public var id: String { portID.isEmpty ? "\(type.rawValue)-\(assetID ?? resultID ?? uri ?? status.rawValue)" : portID }

    private enum CodingKeys: String, CodingKey {
        case portID = "port_id"
        case type, status
        case assetID = "asset_id"
        case resultID = "result_id"
        case uri
        case error
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        portID = try container.decodeIfPresent(String.self, forKey: .portID) ?? ""
        type = try container.decode(WorkflowIOType.self, forKey: .type)
        status = try container.decode(WorkflowOutputCaptureStatus.self, forKey: .status)
        assetID = try container.decodeIfPresent(String.self, forKey: .assetID)
        resultID = try container.decodeIfPresent(String.self, forKey: .resultID)
        uri = try container.decodeIfPresent(String.self, forKey: .uri)
        error = try container.decodeIfPresent(String.self, forKey: .error)
    }
}

public struct WorkflowRunEvent: Codable, Equatable, Identifiable {
    public let runID: String
    public let sequence: UInt64
    public let type: String
    public let nodeID: String?
    public let payload: [String: JSONValue]
    public let createdAt: Date

    public var id: String { "\(runID)-\(sequence)" }

    private enum CodingKeys: String, CodingKey {
        case sequence, type, payload
        case runID = "run_id"
        case nodeID = "node_id"
        case createdAt = "created_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        runID = try container.decode(String.self, forKey: .runID)
        sequence = try container.decode(UInt64.self, forKey: .sequence)
        type = try container.decode(String.self, forKey: .type)
        nodeID = try container.decodeIfPresent(String.self, forKey: .nodeID)
        payload = try container.decodeIfPresent([String: JSONValue].self, forKey: .payload) ?? [:]
        createdAt = try container.decode(Date.self, forKey: .createdAt)
    }
}

public struct WorkflowPreviewPlan: Decodable, Equatable {
    public let nodes: [WorkflowPreviewNode]
    public let blocked: [WorkflowBlockedNode]
}

public struct WorkflowPreviewNode: Decodable, Equatable, Identifiable {
    public let nodeID: String
    public let title: String
    public let action: AppAgentAction

    public var id: String { nodeID }

    private enum CodingKeys: String, CodingKey {
        case nodeID = "node_id"
        case title
        case action
    }
}

public extension JSONValue {
    var displayText: String {
        switch self {
        case let .string(value):
            return value
        case let .number(value):
            if value.isFinite,
               value.rounded(.towardZero) == value,
               value >= Double(Int64.min),
               value <= Double(Int64.max) {
                return String(Int64(value))
            }
            return String(value)
        case let .bool(value):
            return value ? "true" : "false"
        case let .object(values):
            return values.isEmpty ? "{}" : "\(values.count) fields"
        case let .array(values):
            return values.isEmpty ? "[]" : "\(values.count) items"
        case .null:
            return ""
        }
    }
}

public struct WorkflowBlockedNode: Decodable, Equatable, Identifiable {
    public let nodeID: String
    public let title: String
    public let reason: String

    public var id: String { nodeID }

    private enum CodingKeys: String, CodingKey {
        case nodeID = "node_id"
        case title
        case reason
    }
}
