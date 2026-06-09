import Foundation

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

public struct WorkflowNode: Codable, Equatable, Identifiable {
    public var id: String
    public var type: WorkflowNodeType
    public var title: String
    public var summary: String
    public var position: WorkflowPosition
    public var status: WorkflowNodeStatus
    public var config: [String: JSONValue]

    public init(
        id: String,
        type: WorkflowNodeType,
        title: String,
        summary: String = "",
        position: WorkflowPosition,
        status: WorkflowNodeStatus,
        config: [String: JSONValue] = [:]
    ) {
        self.id = id
        self.type = type
        self.title = title
        self.summary = summary
        self.position = position
        self.status = status
        self.config = config
    }

    private enum CodingKeys: String, CodingKey {
        case id, type, title, summary, position, status, config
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
