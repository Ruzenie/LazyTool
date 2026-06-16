import Foundation

public enum APIClientError: Error, LocalizedError {
    case invalidResponse
    case httpStatus(Int, String)
    case automationReceipt(AutomationReceipt, String)
    case decoding(String)

    public var errorDescription: String? {
        switch self {
        case .invalidResponse:
            return "Invalid server response"
        case let .httpStatus(status, message):
            if message.isEmpty {
                return "HTTP \(status)"
            }
            return message
        case let .automationReceipt(receipt, message):
            if message.isEmpty {
                return receipt.error ?? "Automation failed"
            }
            return message
        case let .decoding(message):
            return message
        }
    }
}

public struct LLMProviderInfo: Identifiable, Decodable, Equatable {
    public let name: String
    public let kind: ProviderKind
    public let apiKeyConfigured: Bool
    public let baseURL: String
    public let defaultModel: String
    public let `protocol`: String
    public let models: [String]
    public let available: Bool
    public let multimodal: Bool

    public var id: String { name }

    private enum CodingKeys: String, CodingKey {
        case name
        case kind
        case apiKeyConfigured = "api_key_configured"
        case baseURL = "base_url"
        case defaultModel = "default_model"
        case `protocol`
        case models
        case available
        case multimodal
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        name = try container.decode(String.self, forKey: .name)
        kind = try container.decodeIfPresent(ProviderKind.self, forKey: .kind) ?? .text
        apiKeyConfigured = try container.decode(Bool.self, forKey: .apiKeyConfigured)
        baseURL = try container.decode(String.self, forKey: .baseURL)
        defaultModel = try container.decode(String.self, forKey: .defaultModel)
        `protocol` = try container.decode(String.self, forKey: .protocol)
        models = try container.decode([String].self, forKey: .models)
        available = try container.decode(Bool.self, forKey: .available)
        multimodal = try container.decodeIfPresent(Bool.self, forKey: .multimodal) ?? false
    }
}

public struct ProviderProtocolInfo: Identifiable, Decodable, Equatable {
    public let id: String
    public let label: String
    public let description: String
}

public struct ProviderConfigPayload {
    public let name: String
    public let kind: ProviderKind
    public let apiKey: String?
    public let clearAPIKey: Bool
    public let baseURL: String
    public let defaultModel: String
    public let `protocol`: String
    public let models: [String]
    public let setAsAgentDefault: Bool

    public init(
        name: String,
        kind: ProviderKind = .text,
        apiKey: String?,
        clearAPIKey: Bool = false,
        baseURL: String,
        defaultModel: String,
        protocol: String,
        models: [String],
        setAsAgentDefault: Bool = false
    ) {
        self.name = name
        self.kind = kind
        self.apiKey = apiKey
        self.clearAPIKey = clearAPIKey
        self.baseURL = baseURL
        self.defaultModel = defaultModel
        self.protocol = `protocol`
        self.models = models
        self.setAsAgentDefault = setAsAgentDefault
    }

    var body: [String: Any] {
        var body: [String: Any] = [
            "name": name,
            "kind": kind.rawValue,
            "clear_api_key": clearAPIKey,
            "base_url": baseURL,
            "default_model": defaultModel,
            "protocol": `protocol`,
            "models": models,
            "set_as_agent_default": setAsAgentDefault
        ]
        if let apiKey {
            body["api_key"] = apiKey
        }
        return body
    }
}

public struct ProviderModelProbePayload {
    public let apiKey: String
    public let baseURL: String
    public let kind: ProviderKind
    public let `protocol`: String

    public init(apiKey: String, baseURL: String, kind: ProviderKind = .text, protocol: String) {
        self.apiKey = apiKey
        self.baseURL = baseURL
        self.kind = kind
        self.protocol = `protocol`
    }

    var body: [String: Any] {
        [
            "api_key": apiKey,
            "base_url": baseURL,
            "kind": kind.rawValue,
            "protocol": `protocol`
        ]
    }
}

public struct MediaModelConfig: Codable, Equatable {
    public let provider: String
    public let model: String

    public init(provider: String, model: String) {
        self.provider = provider
        self.model = model
    }
}

public struct MediaConfigPayload: Codable, Equatable {
    public let outputDir: String
    public let taskTTLHours: Int
    public let image: MediaModelConfig?
    public let video: MediaModelConfig?

    public init(
        outputDir: String = "",
        taskTTLHours: Int = 168,
        image: MediaModelConfig? = nil,
        video: MediaModelConfig? = nil
    ) {
        self.outputDir = outputDir
        self.taskTTLHours = taskTTLHours
        self.image = image
        self.video = video
    }

    private enum CodingKeys: String, CodingKey {
        case outputDir = "output_dir"
        case taskTTLHours = "task_ttl_hours"
        case image
        case video
    }

    public var body: [String: Any] {
        var body: [String: Any] = [
            "output_dir": outputDir,
            "task_ttl_hours": taskTTLHours
        ]
        if let image {
            body["image"] = [
                "provider": image.provider,
                "model": image.model
            ]
        }
        if let video {
            body["video"] = [
                "provider": video.provider,
                "model": video.model
            ]
        }
        return body
    }
}

private struct ProviderModelsResponse: Decodable {
    let provider: String
    let models: [String]
}

public struct DiscussionRoundMessageResponse: Decodable, Equatable {
    public let participant: String
    public let content: String
    public let round: Int
}

public struct DiscussionRunResponse: Decodable, Equatable {
    public let id: String
    public let consensusReached: Bool
    public let consensusScore: Double
    public let roundsUsed: Int
    public let finalPlan: String
    public let history: [DiscussionRoundMessageResponse]

    private enum CodingKeys: String, CodingKey {
        case id
        case consensusReached = "consensus_reached"
        case consensusScore = "consensus_score"
        case roundsUsed = "rounds_used"
        case finalPlan = "final_plan"
        case history
    }
}

public struct DiscussionStreamEvent: Decodable, Equatable {
    public let type: String
    public let id: String?
    public let runID: String?
    public let stage: String?
    public let status: String?
    public let participant: String?
    public let content: String?
    public let round: Int?
    public let consensusReached: Bool?
    public let consensusScore: Double?
    public let roundsUsed: Int?
    public let finalPlan: String?
    public let message: String?
    public let sessionMessage: DiscussionSessionMessage?
    public let artifact: DiscussionSessionArtifact?
    public let classification: String?
    public let suggestedAction: String?
    public let messageText: String?

    private enum CodingKeys: String, CodingKey {
        case type
        case id
        case runID = "run_id"
        case stage
        case status
        case participant
        case content
        case round
        case consensusReached = "consensus_reached"
        case consensusScore = "consensus_score"
        case roundsUsed = "rounds_used"
        case finalPlan = "final_plan"
        case message
        case artifact
        case classification
        case suggestedAction = "suggested_action"
        case messageText = "message_text"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        type = try container.decode(String.self, forKey: .type)
        id = try container.decodeIfPresent(String.self, forKey: .id)
        runID = try container.decodeIfPresent(String.self, forKey: .runID)
        stage = try container.decodeIfPresent(String.self, forKey: .stage)
        status = try container.decodeIfPresent(String.self, forKey: .status)
        participant = try container.decodeIfPresent(String.self, forKey: .participant)
        content = try container.decodeIfPresent(String.self, forKey: .content)
        round = try container.decodeIfPresent(Int.self, forKey: .round)
        consensusReached = try container.decodeIfPresent(Bool.self, forKey: .consensusReached)
        consensusScore = try container.decodeIfPresent(Double.self, forKey: .consensusScore)
        roundsUsed = try container.decodeIfPresent(Int.self, forKey: .roundsUsed)
        finalPlan = try container.decodeIfPresent(String.self, forKey: .finalPlan)
        artifact = try container.decodeIfPresent(DiscussionSessionArtifact.self, forKey: .artifact)
        classification = try container.decodeIfPresent(String.self, forKey: .classification)
        suggestedAction = try container.decodeIfPresent(String.self, forKey: .suggestedAction)
        messageText = try container.decodeIfPresent(String.self, forKey: .messageText)
        if let text = try? container.decodeIfPresent(String.self, forKey: .message) {
            message = text
            sessionMessage = nil
        } else {
            message = nil
            sessionMessage = try container.decodeIfPresent(DiscussionSessionMessage.self, forKey: .message)
        }
    }
}

public struct DiscussionSessionResponse: Decodable, Equatable {
    public let id: String
    public let topic: String
    public let presetID: String?
    public let stage: String
    public let status: String
    public let participants: [DiscussionSessionParticipant]
    public let messages: [DiscussionSessionMessage]
    public let artifacts: [DiscussionSessionArtifact]
    public let suggestedNextAction: String?
    public let activeRunID: String?
    public let streamURL: String?
    public let maxRounds: Int?
    public let consensusScore: Double?
    public let consensusReached: Bool?
    public let createdAt: Date
    public let updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, topic, stage, status, participants, messages, artifacts
        case presetID = "preset_id"
        case suggestedNextAction = "suggested_next_action"
        case activeRunID = "active_run_id"
        case streamURL = "stream_url"
        case maxRounds = "max_rounds"
        case consensusScore = "consensus_score"
        case consensusReached = "consensus_reached"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }
}

public struct DiscussionSessionParticipant: Decodable, Equatable, Identifiable {
    public let id: String?
    public let name: String
    public let role: String
    public let provider: String?
    public let model: String?
    public let system: String?
    public let avatarSymbol: String?
    public let avatarAccent: String?
    public let avatarBackground: String?
    public let avatarImage: String?

    private enum CodingKeys: String, CodingKey {
        case id, name, role, provider, model, system
        case avatarSymbol = "avatar_symbol"
        case avatarAccent = "avatar_accent"
        case avatarBackground = "avatar_background"
        case avatarImage = "avatar_image"
    }
}

public struct DiscussionSessionMessage: Decodable, Equatable, Identifiable {
    public let id: String
    public let senderType: String
    public let senderID: String
    public let content: String
    public let round: Int
    public let stage: String
    public let createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, content, round, stage
        case senderType = "sender_type"
        case senderID = "sender_id"
        case createdAt = "created_at"
    }
}

public struct DiscussionSessionArtifact: Decodable, Equatable, Identifiable {
    public let id: String
    public let type: String
    public let stage: String
    public let status: String
    public let version: Int
    public let content: String
    public let contentJSON: JSONValue?
    public let sourceMessageIDs: [String]
    public let error: String?
    public let updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, type, stage, status, version, content, error
        case contentJSON = "content_json"
        case sourceMessageIDs = "source_message_ids"
        case updatedAt = "updated_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        type = try container.decode(String.self, forKey: .type)
        stage = try container.decode(String.self, forKey: .stage)
        status = try container.decode(String.self, forKey: .status)
        version = try container.decode(Int.self, forKey: .version)
        content = try container.decode(String.self, forKey: .content)
        contentJSON = try container.decodeIfPresent(JSONValue.self, forKey: .contentJSON)
        sourceMessageIDs = try container.decodeIfPresent([String].self, forKey: .sourceMessageIDs) ?? []
        error = try container.decodeIfPresent(String.self, forKey: .error)
        updatedAt = try container.decode(Date.self, forKey: .updatedAt)
    }
}

public struct DiscussionMessagePostResponse: Decodable, Equatable {
    public let sessionID: String
    public let messageID: String
    public let classification: String
    public let confidence: Double?
    public let targetAgentIDs: [String]
    public let suggestedAction: String
    public let reason: String?

    private enum CodingKeys: String, CodingKey {
        case sessionID = "session_id"
        case messageID = "message_id"
        case classification
        case confidence
        case targetAgentIDs = "target_agent_ids"
        case suggestedAction = "suggested_action"
        case reason
    }
}

public enum JSONValue: Codable, Equatable {
    case string(String)
    case number(Double)
    case bool(Bool)
    case object([String: JSONValue])
    case array([JSONValue])
    case null

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if container.decodeNil() {
            self = .null
        } else if let value = try? container.decode(String.self) {
            self = .string(value)
        } else if let value = try? container.decode(Double.self) {
            self = .number(value)
        } else if let value = try? container.decode(Bool.self) {
            self = .bool(value)
        } else if let value = try? container.decode([String: JSONValue].self) {
            self = .object(value)
        } else if let value = try? container.decode([JSONValue].self) {
            self = .array(value)
        } else {
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Unsupported JSON value")
        }
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        switch self {
        case let .string(value):
            try container.encode(value)
        case let .number(value):
            try container.encode(value)
        case let .bool(value):
            try container.encode(value)
        case let .object(value):
            try container.encode(value)
        case let .array(value):
            try container.encode(value)
        case .null:
            try container.encodeNil()
        }
    }
}

public struct DiscussionStageActionResponse: Decodable, Equatable {
    public let sessionID: String
    public let runID: String
    public let stage: String
    public let status: String
    public let streamURL: String

    private enum CodingKeys: String, CodingKey {
        case sessionID = "session_id"
        case runID = "run_id"
        case stage, status
        case streamURL = "stream_url"
    }
}

public enum DiscussionArtifactType: String, Codable, Equatable, CaseIterable, Sendable {
    case solution
    case plan
    case dispatch
}

public struct DiscussionArtifactResponse: Decodable, Equatable {
    public let artifactType: DiscussionArtifactType
    public let content: String
    public let agentID: String
    public let agentName: String

    private enum CodingKeys: String, CodingKey {
        case content
        case artifactType = "artifact_type"
        case agentID = "agent_id"
        case agentName = "agent_name"
    }
}

public struct SystemAgent: Decodable, Equatable, Identifiable {
    public let id: String
    public let name: String
    public let category: String
    public let role: String
    public let capabilities: [String]
    public let defaultProvider: String?
    public let defaultModel: String?
    public let systemPrompt: String
    public let styleRules: [String]
    public let outputContract: String
    public let availableIn: [String]
    public let avatarSymbol: String?
    public let avatarAccent: String?
    public let avatarBackground: String?
    public let avatarImage: String?

    public init(
        id: String,
        name: String,
        category: String,
        role: String,
        capabilities: [String],
        defaultProvider: String?,
        defaultModel: String?,
        systemPrompt: String,
        styleRules: [String],
        outputContract: String,
        availableIn: [String],
        avatarSymbol: String? = nil,
        avatarAccent: String? = nil,
        avatarBackground: String? = nil,
        avatarImage: String? = nil
    ) {
        self.id = id
        self.name = name
        self.category = category
        self.role = role
        self.capabilities = capabilities
        self.defaultProvider = defaultProvider
        self.defaultModel = defaultModel
        self.systemPrompt = systemPrompt
        self.styleRules = styleRules
        self.outputContract = outputContract
        self.availableIn = availableIn
        self.avatarSymbol = avatarSymbol
        self.avatarAccent = avatarAccent
        self.avatarBackground = avatarBackground
        self.avatarImage = avatarImage
    }

    private enum CodingKeys: String, CodingKey {
        case id, name, category, role, capabilities
        case defaultProvider = "default_provider"
        case defaultModel = "default_model"
        case systemPrompt = "system_prompt"
        case styleRules = "style_rules"
        case outputContract = "output_contract"
        case availableIn = "available_in"
        case avatarSymbol = "avatar_symbol"
        case avatarAccent = "avatar_accent"
        case avatarBackground = "avatar_background"
        case avatarImage = "avatar_image"
    }
}

public struct AgentCatalogItem: Decodable, Equatable, Identifiable {
    public let id: String
    public let source: String
    public let editable: Bool
    public let enabled: Bool
    public let name: String
    public let category: String
    public let role: String
    public let capabilities: [String]
    public let defaultProvider: String?
    public let defaultModel: String?
    public let systemPrompt: String
    public let styleRules: [String]
    public let outputContract: String
    public let availableIn: [String]
    public let avatarSymbol: String?
    public let avatarAccent: String?
    public let avatarBackground: String?
    public let avatarImage: String?

    public var isSystem: Bool { source == "system" }
    public var isCustom: Bool { source == "custom" }

    private enum CodingKeys: String, CodingKey {
        case id, source, editable, enabled, name, category, role, capabilities
        case defaultProvider = "default_provider"
        case defaultModel = "default_model"
        case systemPrompt = "system_prompt"
        case styleRules = "style_rules"
        case outputContract = "output_contract"
        case availableIn = "available_in"
        case avatarSymbol = "avatar_symbol"
        case avatarAccent = "avatar_accent"
        case avatarBackground = "avatar_background"
        case avatarImage = "avatar_image"
    }
}

public struct CustomAgentPayload {
    public let name: String
    public let category: String
    public let role: String
    public let capabilities: [String]
    public let defaultProvider: String
    public let defaultModel: String
    public let systemPrompt: String
    public let styleRules: [String]
    public let outputContract: String
    public let availableIn: [String]
    public let avatarSymbol: String
    public let avatarAccent: String
    public let avatarBackground: String
    public let avatarImage: String

    public init(
        name: String,
        category: String,
        role: String,
        capabilities: [String],
        defaultProvider: String,
        defaultModel: String,
        systemPrompt: String,
        styleRules: [String],
        outputContract: String,
        availableIn: [String],
        avatarSymbol: String,
        avatarAccent: String,
        avatarBackground: String,
        avatarImage: String
    ) {
        self.name = name
        self.category = category
        self.role = role
        self.capabilities = capabilities
        self.defaultProvider = defaultProvider
        self.defaultModel = defaultModel
        self.systemPrompt = systemPrompt
        self.styleRules = styleRules
        self.outputContract = outputContract
        self.availableIn = availableIn
        self.avatarSymbol = avatarSymbol
        self.avatarAccent = avatarAccent
        self.avatarBackground = avatarBackground
        self.avatarImage = avatarImage
    }

    var body: [String: Any] {
        [
            "name": name,
            "category": category,
            "role": role,
            "capabilities": capabilities,
            "default_provider": defaultProvider,
            "default_model": defaultModel,
            "system_prompt": systemPrompt,
            "style_rules": styleRules,
            "output_contract": outputContract,
            "available_in": availableIn,
            "avatar_symbol": avatarSymbol,
            "avatar_accent": avatarAccent,
            "avatar_background": avatarBackground,
            "avatar_image": avatarImage
        ]
    }
}

public extension AgentCatalogItem {
    var asSystemAgent: SystemAgent {
        SystemAgent(
            id: id,
            name: name,
            category: category,
            role: role,
            capabilities: capabilities,
            defaultProvider: defaultProvider,
            defaultModel: defaultModel,
            systemPrompt: systemPrompt,
            styleRules: styleRules,
            outputContract: outputContract,
            availableIn: availableIn,
            avatarSymbol: avatarSymbol,
            avatarAccent: avatarAccent,
            avatarBackground: avatarBackground,
            avatarImage: avatarImage
        )
    }
}

public struct DiscussionPreset: Decodable, Equatable, Identifiable {
    public let id: String
    public let name: String
    public let purpose: String
    public let stages: [String]
    public let agentIDs: [String]
    public let recommendedRounds: Int
    public let artifactTypes: [String]

    private enum CodingKeys: String, CodingKey {
        case id, name, purpose, stages
        case agentIDs = "agent_ids"
        case recommendedRounds = "recommended_rounds"
        case artifactTypes = "artifact_types"
    }
}

public struct TaskCreationResponse: Decodable, Equatable {
    public let taskID: String
    public let status: String

    private enum CodingKeys: String, CodingKey {
        case taskID = "task_id"
        case status
    }
}

public struct AgentSessionBulkResponse: Decodable, Equatable {
    public let count: Int
}

public struct AgentCommandSuggestion: Decodable, Equatable, Identifiable {
    public let command: String
    public let insertText: String
    public let title: String
    public let description: String
    public let source: String
    public let executor: String

    public var id: String { "\(executor):\(command):\(source)" }

    private enum CodingKeys: String, CodingKey {
        case command
        case insertText = "insert_text"
        case title, description, source, executor
    }
}

public struct AppAgentHistoryItem {
    public let role: String
    public let content: String
    public let images: [String]

    public init(role: String, content: String, images: [String] = []) {
        self.role = role
        self.content = content
        self.images = images
    }

    var body: [String: Any] {
        var dict: [String: Any] = [
            "role": role,
            "content": content
        ]
        if !images.isEmpty {
            dict["images"] = images
        }
        return dict
    }
}

public struct AppAgentAction: Codable, Equatable, Identifiable {
    public let type: String
    public let target: String?
    public let payload: [String: String]

    public var id: String {
        "\(type):\(target ?? ""):\(payload.sorted { $0.key < $1.key }.map { "\($0.key)=\($0.value)" }.joined(separator: ","))"
    }

    private enum CodingKeys: String, CodingKey {
        case type
        case target
        case payload
    }

    public init(type: String, target: String? = nil, payload: [String: String] = [:]) {
        self.type = type
        self.target = target
        self.payload = payload
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        type = try container.decode(String.self, forKey: .type)
        target = try container.decodeIfPresent(String.self, forKey: .target)
        payload = try container.decodeIfPresent([String: String].self, forKey: .payload) ?? [:]
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        try container.encode(type, forKey: .type)
        try container.encodeIfPresent(target, forKey: .target)
        try container.encode(payload, forKey: .payload)
    }
}

public struct AppAgentKnowledgeItem: Decodable, Equatable, Identifiable {
    public let title: String
    public let content: String
    public let uri: String?
    public let sourceTitle: String?
    public let sourceType: String?
    public let relativePath: String?
    public let parentPath: String?

    public var id: String { title }

    public init(
        title: String,
        content: String,
        uri: String? = nil,
        sourceTitle: String? = nil,
        sourceType: String? = nil,
        relativePath: String? = nil,
        parentPath: String? = nil
    ) {
        self.title = title
        self.content = content
        self.uri = uri
        self.sourceTitle = sourceTitle
        self.sourceType = sourceType
        self.relativePath = relativePath
        self.parentPath = parentPath
    }

    private enum CodingKeys: String, CodingKey {
        case title
        case content
        case uri
        case sourceTitle = "source_title"
        case sourceType = "source_type"
        case relativePath = "relative_path"
        case parentPath = "parent_path"
    }
}

public struct AppAgentMemory: Codable, Equatable {
    public var lastIntent: String?
    public var lastPipeline: String?
    public var lastSearchQuery: String?
    public var lastResolvedTargets: [AppAgentMemoryTarget]
    public var lastSearchChoices: [SearchChoice]
    public var lastSelectedTarget: AppAgentMemoryTarget?
    public var activeTask: AppAgentMemoryTask?
    public var updatedAt: String?

    public init(
        lastIntent: String? = nil,
        lastPipeline: String? = nil,
        lastSearchQuery: String? = nil,
        lastResolvedTargets: [AppAgentMemoryTarget] = [],
        lastSearchChoices: [SearchChoice] = [],
        lastSelectedTarget: AppAgentMemoryTarget? = nil,
        activeTask: AppAgentMemoryTask? = nil,
        updatedAt: String? = nil
    ) {
        self.lastIntent = lastIntent
        self.lastPipeline = lastPipeline
        self.lastSearchQuery = lastSearchQuery
        self.lastResolvedTargets = lastResolvedTargets
        self.lastSearchChoices = lastSearchChoices
        self.lastSelectedTarget = lastSelectedTarget
        self.activeTask = activeTask
        self.updatedAt = updatedAt
    }

    private enum CodingKeys: String, CodingKey {
        case lastIntent = "last_intent"
        case lastPipeline = "last_pipeline"
        case lastSearchQuery = "last_search_query"
        case lastResolvedTargets = "last_resolved_targets"
        case lastSearchChoices = "last_search_choices"
        case lastSelectedTarget = "last_selected_target"
        case activeTask = "active_task"
        case updatedAt = "updated_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        lastIntent = try container.decodeIfPresent(String.self, forKey: .lastIntent)
        lastPipeline = try container.decodeIfPresent(String.self, forKey: .lastPipeline)
        lastSearchQuery = try container.decodeIfPresent(String.self, forKey: .lastSearchQuery)
        lastResolvedTargets = try container.decodeIfPresent([AppAgentMemoryTarget].self, forKey: .lastResolvedTargets) ?? []
        lastSearchChoices = try container.decodeIfPresent([SearchChoice].self, forKey: .lastSearchChoices) ?? []
        lastSelectedTarget = try container.decodeIfPresent(AppAgentMemoryTarget.self, forKey: .lastSelectedTarget)
        activeTask = try container.decodeIfPresent(AppAgentMemoryTask.self, forKey: .activeTask)
        updatedAt = try container.decodeIfPresent(String.self, forKey: .updatedAt)
    }
}

public struct AppAgentMemoryTarget: Codable, Equatable {
    public var type: String
    public var title: String
    public var uri: String?
    public var path: String?
    public var sourceTitle: String?
    public var summary: String?

    public init(
        type: String = "",
        title: String = "",
        uri: String? = nil,
        path: String? = nil,
        sourceTitle: String? = nil,
        summary: String? = nil
    ) {
        self.type = type
        self.title = title
        self.uri = uri
        self.path = path
        self.sourceTitle = sourceTitle
        self.summary = summary
    }

    private enum CodingKeys: String, CodingKey {
        case type
        case title
        case uri
        case path
        case sourceTitle = "source_title"
        case summary
    }
}

public struct AppAgentMemoryTask: Codable, Equatable {
    public var topic: String?
    public var status: String?

    public init(topic: String? = nil, status: String? = nil) {
        self.topic = topic
        self.status = status
    }
}

public struct AppAgentConfig: Decodable, Equatable {
    public let provider: String
    public let model: String
    public let ready: Bool
}

public struct AppAgentConfigPayload {
    public let provider: String
    public let model: String

    public init(provider: String, model: String) {
        self.provider = provider
        self.model = model
    }

    var body: [String: Any] {
        [
            "provider": provider,
            "model": model
        ]
    }
}

public struct AppAgentResponse: Decodable, Equatable {
    public let message: String
    public let actions: [AppAgentAction]
    public let knowledge: [AppAgentKnowledgeItem]
    public let provider: String?
    public let searchPerformed: Bool
    public let researchRunID: String?
    public let needsSelection: Bool
    public let searchChoices: [SearchChoice]
    public let media: [SearchMediaResult]
    public let pipeline: String?
    public let searchSteps: [AppAgentBackendSearchStep]
    public let memory: AppAgentMemory

    private enum CodingKeys: String, CodingKey {
        case message
        case actions
        case knowledge
        case provider
        case searchPerformed = "search_performed"
        case researchRunID = "research_run_id"
        case needsSelection = "needs_selection"
        case searchChoices = "search_choices"
        case media
        case pipeline
        case searchSteps = "search_steps"
        case memory
    }

    public init(
        message: String,
        actions: [AppAgentAction],
        knowledge: [AppAgentKnowledgeItem],
        provider: String?,
        searchPerformed: Bool,
        researchRunID: String? = nil,
        needsSelection: Bool = false,
        searchChoices: [SearchChoice] = [],
        media: [SearchMediaResult] = [],
        pipeline: String? = nil,
        searchSteps: [AppAgentBackendSearchStep] = [],
        memory: AppAgentMemory = AppAgentMemory()
    ) {
        self.message = message
        self.actions = actions
        self.knowledge = knowledge
        self.provider = provider
        self.searchPerformed = searchPerformed
        self.researchRunID = researchRunID
        self.needsSelection = needsSelection
        self.searchChoices = searchChoices
        self.media = media
        self.pipeline = pipeline
        self.searchSteps = searchSteps
        self.memory = memory
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        message = try container.decode(String.self, forKey: .message)
        actions = try container.decodeIfPresent([AppAgentAction].self, forKey: .actions) ?? []
        knowledge = try container.decodeIfPresent([AppAgentKnowledgeItem].self, forKey: .knowledge) ?? []
        provider = try container.decodeIfPresent(String.self, forKey: .provider)
        searchPerformed = try container.decodeIfPresent(Bool.self, forKey: .searchPerformed) ?? false
        researchRunID = try container.decodeIfPresent(String.self, forKey: .researchRunID)
        needsSelection = try container.decodeIfPresent(Bool.self, forKey: .needsSelection) ?? false
        searchChoices = try container.decodeIfPresent([SearchChoice].self, forKey: .searchChoices) ?? []
        media = try container.decodeIfPresent([SearchMediaResult].self, forKey: .media) ?? []
        pipeline = try container.decodeIfPresent(String.self, forKey: .pipeline)
        searchSteps = try container.decodeIfPresent([AppAgentBackendSearchStep].self, forKey: .searchSteps) ?? []
        memory = try container.decodeIfPresent(AppAgentMemory.self, forKey: .memory) ?? AppAgentMemory()
    }
}

public struct AppAgentBackendSearchStep: Decodable, Equatable {
    public let kind: String
    public let tool: String?
    public let input: String?
    public let summary: String
    public let ok: Bool

    private enum CodingKeys: String, CodingKey {
        case kind, tool, input, summary, ok
    }

    public init(kind: String, tool: String? = nil, input: String? = nil, summary: String, ok: Bool = true) {
        self.kind = kind
        self.tool = tool
        self.input = input
        self.summary = summary
        self.ok = ok
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        kind = try container.decodeIfPresent(String.self, forKey: .kind) ?? "thought"
        tool = try container.decodeIfPresent(String.self, forKey: .tool)
        input = try container.decodeIfPresent(String.self, forKey: .input)
        summary = try container.decodeIfPresent(String.self, forKey: .summary) ?? ""
        ok = try container.decodeIfPresent(Bool.self, forKey: .ok) ?? true
    }
}

public extension AppAgentResponse {
    func withSearchSteps(_ steps: [AppAgentBackendSearchStep]) -> AppAgentResponse {
        AppAgentResponse(
            message: message,
            actions: actions,
            knowledge: knowledge,
            provider: provider,
            searchPerformed: searchPerformed,
            researchRunID: researchRunID,
            needsSelection: needsSelection,
            searchChoices: searchChoices,
            media: media,
            pipeline: pipeline,
            searchSteps: steps,
            memory: memory
        )
    }
}

public extension AppAgentBackendSearchStep {
    init?(turnSearchPayload raw: [String: JSONValue]) {
        if let decoded = raw["step"]?.decoded(AppAgentBackendSearchStep.self) {
            self = decoded
            return
        }

        let phase = raw.stringValue(for: "phase") ?? ""
        guard !phase.isEmpty else { return nil }
        let query = raw.stringValue(for: "query")
        let provider = raw.stringValue(for: "provider")
        let resultCount = raw.intValue(for: "result_count")
        let scoped = raw.boolValue(for: "scoped") ?? false

        switch phase {
        case "selected":
            self.init(kind: "result", tool: "local_search", input: query, summary: "已使用选中的本机结果", ok: true)
        case "started":
            let scopeText = scoped ? "限定范围" : "本机"
            self.init(kind: "tool", tool: provider ?? "local_search", input: query, summary: "正在搜索\(scopeText)内容", ok: true)
        case "completed":
            let count = resultCount ?? 0
            self.init(kind: "result", tool: provider ?? "local_search", input: query, summary: "找到 \(count) 条本机候选", ok: true)
        default:
            self.init(kind: "thought", tool: provider, input: query, summary: phase, ok: true)
        }
    }
}

public struct AgentSearchStreamEvent: Decodable, Equatable {
    public let type: String
    public let query: String?
    public let step: AppAgentBackendSearchStep?
    public let response: AppAgentResponse?
}

public struct ResearchRunEvent: Decodable, Equatable, Identifiable {
    public let id: String
    public let runID: String
    public let type: String
    public let createdAt: Date
    public let sequence: Int
    public let payload: ResearchEventPayload?

    private enum CodingKeys: String, CodingKey {
        case id
        case runID = "run_id"
        case type
        case createdAt = "created_at"
        case sequence
        case payload
    }
}

public struct ResearchRunCreateResponse: Decodable, Equatable {
    public let runID: String
    public let status: String

    private enum CodingKeys: String, CodingKey {
        case runID = "run_id"
        case status
    }
}

public struct ResearchSynthesisRetryResponse: Decodable, Equatable {
    public let runID: String
    public let status: String
    public let events: [ResearchRunEvent]

    private enum CodingKeys: String, CodingKey {
        case runID = "run_id"
        case status
        case events
    }
}

public struct ResearchEventPayload: Decodable, Equatable {
    public let query: String?
    public let queryID: String?
    public let resultCount: Int?
    public let queryCount: Int?
    public let maxQueries: Int?
    public let maxSearchResults: Int?
    public let maxFetches: Int?
    public let maxConcurrency: Int?
    public let maxRunSeconds: Int?
    public let maxTokens: Int?
    public let providerQuota: Int?
    public let deepSearchEnabled: Bool?
    public let searchMode: String?
    public let evidenceCount: Int?
    public let supportedClaims: Int?
    public let weaklySupportedClaims: Int?
    public let unsupported: Int?
    public let agreementCount: Int?
    public let conflictCount: Int?
    public let weakCount: Int?
    public let sourceCount: Int?
    public let domainCount: Int?
    public let sourceTypes: [String]?
    public let conflictingClaims: [String]?
    public let citationCount: Int?
    public let coverageRatio: Double?
    public let citationCoverageRatio: Double?
    public let invalidCitations: [Int]?
    public let unusedCitations: [Int]?
    public let note: String?
    public let notes: [String]?
    public let unsupportedClaimTexts: [String]?
    public let weakClaimTexts: [String]?
    public let status: String?
    public let statusCode: Int?
    public let contentType: String?
    public let language: String?
    public let rendered: Bool?
    public let contentLength: Int?
    public let matchedQueryTerms: Int?
    public let acceptedDomainCount: Int?
    public let url: String?
    public let title: String?
    public let reason: String?
    public let error: String?
    public let text: String?
    public let answer: String?
    public let summary: String?
    public let evidence: [ResearchEvidence]?
    public let evidenceItem: ResearchEvidence?
    public let domain: String?
    public let sourceType: String?
    public let sourceWeight: Double?
    public let score: Double?
    public let searchRelevance: Double?
    public let searchProviders: [String]?
    public let stats: ResearchRunStats?
    public let retry: Bool?

    private enum CodingKeys: String, CodingKey {
        case query
        case queryID = "query_id"
        case resultCount = "result_count"
        case queryCount = "query_count"
        case maxQueries = "max_queries"
        case maxSearchResults = "max_search_results"
        case maxFetches = "max_fetches"
        case maxConcurrency = "max_concurrency"
        case maxRunSeconds = "max_run_seconds"
        case maxTokens = "max_tokens"
        case providerQuota = "provider_quota"
        case deepSearchEnabled = "deep_search_enabled"
        case searchMode = "search_mode"
        case evidenceCount = "evidence_count"
        case supportedClaims = "supported_claims"
        case weaklySupportedClaims = "weakly_supported_claims"
        case unsupported
        case agreementCount = "agreement_count"
        case conflictCount = "conflict_count"
        case weakCount = "weak_count"
        case sourceCount = "source_count"
        case domainCount = "domain_count"
        case sourceTypes = "source_types"
        case conflictingClaims = "conflicting_claims"
        case citationCount = "citation_count"
        case coverageRatio = "coverage_ratio"
        case citationCoverageRatio = "citation_coverage_ratio"
        case invalidCitations = "invalid_citations"
        case unusedCitations = "unused_citations"
        case note
        case notes
        case unsupportedClaimTexts = "unsupported_claim_texts"
        case weakClaimTexts = "weak_claim_texts"
        case status
        case statusCode = "status_code"
        case contentType = "content_type"
        case language
        case rendered
        case contentLength = "content_length"
        case matchedQueryTerms = "matched_query_terms"
        case acceptedDomainCount = "accepted_domain_count"
        case url
        case title
        case reason
        case error
        case text
        case answer
        case summary
        case evidence
        case evidenceItem = "evidence_item"
        case domain
        case sourceType = "source_type"
        case sourceWeight = "source_weight"
        case score
        case searchRelevance = "search_relevance"
        case searchProviders = "search_providers"
        case stats
        case retry
    }
}

public struct ResearchEvidence: Decodable, Equatable, Identifiable {
    public let id: String
    public let url: String
    public let canonicalURL: String?
    public let title: String
    public let domain: String
    public let sourceType: String
    public let sourceWeight: Double?
    public let language: String?
    public let status: String
    public let reason: String?
    public let snippet: String?
    public let searchProviders: [String]?
    public let score: Double
    public let citationID: Int?

    public init(
        id: String,
        url: String,
        canonicalURL: String?,
        title: String,
        domain: String,
        sourceType: String,
        sourceWeight: Double?,
        language: String?,
        status: String,
        reason: String?,
        snippet: String?,
        searchProviders: [String]? = nil,
        score: Double,
        citationID: Int?
    ) {
        self.id = id
        self.url = url
        self.canonicalURL = canonicalURL
        self.title = title
        self.domain = domain
        self.sourceType = sourceType
        self.sourceWeight = sourceWeight
        self.language = language
        self.status = status
        self.reason = reason
        self.snippet = snippet
        self.searchProviders = searchProviders
        self.score = score
        self.citationID = citationID
    }

    private enum CodingKeys: String, CodingKey {
        case id
        case url
        case canonicalURL = "canonical_url"
        case title
        case domain
        case sourceType = "source_type"
        case sourceWeight = "source_weight"
        case language
        case status
        case reason
        case snippet
        case searchProviders = "search_providers"
        case score
        case citationID = "citation_id"
    }
}

public struct ResearchRunStats: Decodable, Equatable {
    public let queryCount: Int
    public let searchResultCount: Int
    public let fetchCount: Int
    public let acceptedEvidenceCount: Int
    public let rejectedEvidenceCount: Int

    private enum CodingKeys: String, CodingKey {
        case queryCount = "query_count"
        case searchResultCount = "search_result_count"
        case fetchCount = "fetch_count"
        case acceptedEvidenceCount = "accepted_evidence_count"
        case rejectedEvidenceCount = "rejected_evidence_count"
    }
}

public enum SearchMediaKind: String, Codable, Equatable {
    case image
    case video
}

public struct SearchMediaResult: Codable, Equatable, Identifiable {
    public let id: String
    public let kind: SearchMediaKind
    public let title: String
    public let sourceURL: String?
    public let mediaURL: String?
    public let base64Data: String?
    public let mimeType: String?
    public let thumbnailURL: String?
    public let width: Int?
    public let height: Int?
    public let duration: Double?
    public let citationID: String?
    public let assetID: String?
    public let captureStatus: String?
    public let captureError: String?

    public init(
        id: String,
        kind: SearchMediaKind,
        title: String,
        sourceURL: String? = nil,
        mediaURL: String? = nil,
        base64Data: String? = nil,
        mimeType: String? = nil,
        thumbnailURL: String? = nil,
        width: Int? = nil,
        height: Int? = nil,
        duration: Double? = nil,
        citationID: String? = nil,
        assetID: String? = nil,
        captureStatus: String? = nil,
        captureError: String? = nil
    ) {
        self.id = id
        self.kind = kind
        self.title = title
        self.sourceURL = sourceURL
        self.mediaURL = mediaURL
        self.base64Data = base64Data
        self.mimeType = mimeType
        self.thumbnailURL = thumbnailURL
        self.width = width
        self.height = height
        self.duration = duration
        self.citationID = citationID
        self.assetID = assetID
        self.captureStatus = captureStatus
        self.captureError = captureError
    }

    private enum CodingKeys: String, CodingKey {
        case id
        case kind
        case title
        case sourceURL = "source_url"
        case mediaURL = "media_url"
        case base64Data = "base64_data"
        case mimeType = "mime_type"
        case thumbnailURL = "thumbnail_url"
        case width
        case height
        case duration
        case citationID = "citation_id"
        case assetID = "asset_id"
        case captureStatus = "capture_status"
        case captureError = "capture_error"
    }
}

public struct SearchHit: Decodable, Equatable, Identifiable {
    public let citationID: String
    public let sourceID: String
    public let sourceType: String?
    public let sourceTitle: String?
    public let documentID: String
    public let chunkID: String
    public let title: String
    public let uri: String
    public let relativePath: String?
    public let parentPath: String?
    public let fileName: String?
    public let fileExtension: String?
    public let heading: String?
    public let snippet: String
    public let score: Double
    public let updatedAt: Date

    public var id: String { chunkID }

    private enum CodingKeys: String, CodingKey {
        case citationID = "citation_id"
        case sourceID = "source_id"
        case sourceType = "source_type"
        case sourceTitle = "source_title"
        case documentID = "document_id"
        case chunkID = "chunk_id"
        case title
        case uri
        case relativePath = "relative_path"
        case parentPath = "parent_path"
        case fileName = "file_name"
        case fileExtension = "extension"
        case heading
        case snippet
        case score
        case updatedAt = "updated_at"
    }
}

public struct SearchChoice: Codable, Equatable, Identifiable {
    public let id: String
    public let kind: String
    public let sourceID: String
    public let sourceTitle: String
    public let documentID: String?
    public let pathPrefix: String?
    public let title: String
    public let relativePath: String?
    public let parentPath: String?
    public let snippet: String
    public let updatedAt: Date
    public let score: Double

    private enum CodingKeys: String, CodingKey {
        case id
        case kind
        case sourceID = "source_id"
        case sourceTitle = "source_title"
        case documentID = "document_id"
        case pathPrefix = "path_prefix"
        case title
        case relativePath = "relative_path"
        case parentPath = "parent_path"
        case snippet
        case updatedAt = "updated_at"
        case score
    }
}

public struct SearchQueryResponse: Decodable, Equatable {
    public let hits: [SearchHit]
    public let choices: [SearchChoice]
    public let needsSelection: Bool
    public let media: [SearchMediaResult]
    public let latencyMS: Int

    private enum CodingKeys: String, CodingKey {
        case hits
        case choices
        case needsSelection = "needs_selection"
        case media
        case latencyMS = "latency_ms"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        hits = try container.decodeIfPresent([SearchHit].self, forKey: .hits) ?? []
        choices = try container.decodeIfPresent([SearchChoice].self, forKey: .choices) ?? []
        needsSelection = try container.decodeIfPresent(Bool.self, forKey: .needsSelection) ?? false
        media = try container.decodeIfPresent([SearchMediaResult].self, forKey: .media) ?? []
        latencyMS = try container.decodeIfPresent(Int.self, forKey: .latencyMS) ?? 0
    }
}

public enum SearchSourceType: String, Codable, Equatable {
    case app
    case folder
    case network
}

public struct SearchSource: Decodable, Equatable, Identifiable {
    public let id: String
    public let type: SearchSourceType
    public let title: String
    public let path: String?
    public let enabled: Bool
    public let lastIndexedAt: Date?
    public let status: String
    public let error: String?

    private enum CodingKeys: String, CodingKey {
        case id
        case type
        case title
        case path
        case enabled
        case lastIndexedAt = "last_indexed_at"
        case status
        case error
    }
}

public struct SearchIndexResult: Decodable, Equatable {
    public let indexedDocuments: Int
    public let skippedDocuments: Int
    public let indexedChunks: Int

    private enum CodingKeys: String, CodingKey {
        case indexedDocuments = "indexed_documents"
        case skippedDocuments = "skipped_documents"
        case indexedChunks = "indexed_chunks"
    }
}

public struct SearchConfig: Codable, Equatable {
    public let deepSearchEnabled: Bool
    public let embeddingProvider: String
    public let embeddingModel: String
    public let rerankEnabled: Bool
    public let queryExpansionEnabled: Bool

    public init(
        deepSearchEnabled: Bool,
        embeddingProvider: String = "",
        embeddingModel: String = "",
        rerankEnabled: Bool = false,
        queryExpansionEnabled: Bool = true
    ) {
        self.deepSearchEnabled = deepSearchEnabled
        self.embeddingProvider = embeddingProvider
        self.embeddingModel = embeddingModel
        self.rerankEnabled = rerankEnabled
        self.queryExpansionEnabled = queryExpansionEnabled
    }

    private enum CodingKeys: String, CodingKey {
        case deepSearchEnabled = "deep_search_enabled"
        case embeddingProvider = "embedding_provider"
        case embeddingModel = "embedding_model"
        case rerankEnabled = "rerank_enabled"
        case queryExpansionEnabled = "query_expansion_enabled"
    }

    public var body: [String: Any] {
        [
            "deep_search_enabled": deepSearchEnabled,
            "embedding_provider": embeddingProvider,
            "embedding_model": embeddingModel,
            "rerank_enabled": rerankEnabled,
            "query_expansion_enabled": queryExpansionEnabled
        ]
    }
}

public struct ResearchBudgetConfig: Codable, Equatable {
    public var maxQueries: Int
    public var maxSearchResults: Int
    public var maxFetches: Int
    public var maxConcurrency: Int
    public var maxRunSeconds: Int
    public var maxTokens: Int
    public var providerQuota: Int

    public init(
        maxQueries: Int,
        maxSearchResults: Int,
        maxFetches: Int,
        maxConcurrency: Int,
        maxRunSeconds: Int,
        maxTokens: Int,
        providerQuota: Int
    ) {
        self.maxQueries = maxQueries
        self.maxSearchResults = maxSearchResults
        self.maxFetches = maxFetches
        self.maxConcurrency = maxConcurrency
        self.maxRunSeconds = maxRunSeconds
        self.maxTokens = maxTokens
        self.providerQuota = providerQuota
    }

    public static let standardDefault = ResearchBudgetConfig(
        maxQueries: 8,
        maxSearchResults: 36,
        maxFetches: 16,
        maxConcurrency: 6,
        maxRunSeconds: 150,
        maxTokens: 4000,
        providerQuota: 6
    )

    public static let deepDefault = ResearchBudgetConfig(
        maxQueries: 12,
        maxSearchResults: 60,
        maxFetches: 30,
        maxConcurrency: 10,
        maxRunSeconds: 300,
        maxTokens: 8000,
        providerQuota: 10
    )

    private enum CodingKeys: String, CodingKey {
        case maxQueries = "max_queries"
        case maxSearchResults = "max_search_results"
        case maxFetches = "max_fetches"
        case maxConcurrency = "max_concurrency"
        case maxRunSeconds = "max_run_seconds"
        case maxTokens = "max_tokens"
        case providerQuota = "provider_quota"
    }

    public var body: [String: Any] {
        [
            "max_queries": maxQueries,
            "max_search_results": maxSearchResults,
            "max_fetches": maxFetches,
            "max_concurrency": maxConcurrency,
            "max_run_seconds": maxRunSeconds,
            "max_tokens": maxTokens,
            "provider_quota": providerQuota
        ]
    }
}

public struct ResearchConfig: Codable, Equatable {
    public var budget: ResearchBudgetConfig
    public var deepBudget: ResearchBudgetConfig

    public init(
        budget: ResearchBudgetConfig = .standardDefault,
        deepBudget: ResearchBudgetConfig = .deepDefault
    ) {
        self.budget = budget
        self.deepBudget = deepBudget
    }

    private enum CodingKeys: String, CodingKey {
        case budget
        case deepBudget = "deep_budget"
    }

    public var body: [String: Any] {
        [
            "budget": budget.body,
            "deep_budget": deepBudget.body
        ]
    }
}

public struct ServerLogEntry: Decodable, Equatable, Identifiable {
    public let time: Date
    public let level: String
    public let message: String

    public var id: String { "\(time.timeIntervalSince1970)-\(message)" }
}

struct ServerLogsResponse: Decodable {
    let entries: [ServerLogEntry]
}

public extension JSONDecoder {
    static var lazyTool: JSONDecoder {
        let decoder = JSONDecoder()
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        decoder.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            let str = try container.decode(String.self)
            if let date = formatter.date(from: str) { return date }
            let basic = ISO8601DateFormatter()
            basic.formatOptions = [.withInternetDateTime]
            if let date = basic.date(from: str) { return date }
            throw DecodingError.dataCorruptedError(in: container, debugDescription: "Invalid date: \(str)")
        }
        return decoder
    }
}

public struct AutomationPreview: Decodable, Equatable, Identifiable {
    public let id: String
    public let action: String
    public let target: String?
    public let deviceID: String
    public let risk: String
    public let permissions: [String]
    public let summary: String
    public let parameters: [String: String]
    public let requiresConfirmation: Bool
    public let allowWhitelist: Bool
    public let whitelisted: Bool
    public let createdAt: Date
    public let expiresAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, action, target, risk, permissions, summary, parameters, whitelisted
        case deviceID = "device_id"
        case requiresConfirmation = "requires_confirmation"
        case allowWhitelist = "allow_whitelist"
        case createdAt = "created_at"
        case expiresAt = "expires_at"
    }

    public init(
        id: String,
        action: String,
        target: String? = nil,
        deviceID: String = "local-mac",
        risk: String = "low",
        permissions: [String] = [],
        summary: String,
        parameters: [String: String] = [:],
        requiresConfirmation: Bool = true,
        allowWhitelist: Bool = false,
        whitelisted: Bool = false,
        createdAt: Date = Date(),
        expiresAt: Date? = nil
    ) {
        self.id = id
        self.action = action
        self.target = target
        self.deviceID = deviceID
        self.risk = risk
        self.permissions = permissions
        self.summary = summary
        self.parameters = parameters
        self.requiresConfirmation = requiresConfirmation
        self.allowWhitelist = allowWhitelist
        self.whitelisted = whitelisted
        self.createdAt = createdAt
        self.expiresAt = expiresAt ?? createdAt.addingTimeInterval(10 * 60)
    }

    public init?(actionPayload payload: [String: String], now: Date = Date()) {
        guard let id = Self.trimmed(payload["preview_id"] ?? payload["id"]),
              let action = Self.trimmed(payload["capability"] ?? payload["action"]) else {
            return nil
        }
        let target = Self.trimmed(payload["target"])
        let summary = Self.trimmed(payload["summary"])
            ?? [action, target].compactMap { $0 }.joined(separator: " ")
        let createdAt = Self.date(payload["created_at"]) ?? now
        self.init(
            id: id,
            action: action,
            target: target,
            deviceID: Self.trimmed(payload["device_id"]) ?? "local-mac",
            risk: Self.trimmed(payload["risk"]) ?? "low",
            permissions: Self.permissions(payload["permissions"]),
            summary: summary,
            parameters: Self.parameters(from: payload),
            requiresConfirmation: Self.bool(payload["requires_confirmation"]) ?? true,
            allowWhitelist: Self.bool(payload["allow_whitelist"]) ?? false,
            whitelisted: Self.bool(payload["whitelisted"]) ?? false,
            createdAt: createdAt,
            expiresAt: Self.date(payload["expires_at"])
        )
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        action = try container.decode(String.self, forKey: .action)
        target = try container.decodeIfPresent(String.self, forKey: .target)
        deviceID = try container.decode(String.self, forKey: .deviceID)
        risk = try container.decode(String.self, forKey: .risk)
        permissions = try container.decode([String].self, forKey: .permissions)
        summary = try container.decode(String.self, forKey: .summary)
        parameters = try container.decodeIfPresent([String: String].self, forKey: .parameters) ?? [:]
        requiresConfirmation = try container.decode(Bool.self, forKey: .requiresConfirmation)
        allowWhitelist = try container.decode(Bool.self, forKey: .allowWhitelist)
        whitelisted = try container.decode(Bool.self, forKey: .whitelisted)
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        expiresAt = try container.decode(Date.self, forKey: .expiresAt)
    }

    private static func trimmed(_ value: String?) -> String? {
        guard let trimmed = value?.trimmingCharacters(in: .whitespacesAndNewlines),
              !trimmed.isEmpty else { return nil }
        return trimmed
    }

    private static func bool(_ value: String?) -> Bool? {
        switch value?.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
        case "true", "1", "yes", "y": return true
        case "false", "0", "no", "n": return false
        default: return nil
        }
    }

    private static func date(_ value: String?) -> Date? {
        guard let value = trimmed(value) else { return nil }
        let fractional = ISO8601DateFormatter()
        fractional.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = fractional.date(from: value) {
            return date
        }
        return ISO8601DateFormatter().date(from: value)
    }

    private static func permissions(_ value: String?) -> [String] {
        guard let value = trimmed(value) else { return [] }
        return value
            .split(separator: ",")
            .map { $0.trimmingCharacters(in: .whitespacesAndNewlines) }
            .filter { !$0.isEmpty }
    }

    private static func parameters(from payload: [String: String]) -> [String: String] {
        let reserved: Set<String> = [
            "preview_id", "id", "capability", "action", "target", "device_id",
            "risk", "summary", "requires_confirmation", "allow_whitelist",
            "whitelisted", "created_at", "expires_at", "permissions"
        ]
        return payload.reduce(into: [:]) { result, item in
            guard !reserved.contains(item.key),
                  let value = trimmed(item.value) else { return }
            result[item.key] = value
        }
    }
}

public extension AppAgentAction {
    var automationPreviewID: String? {
        AutomationPreview(actionPayload: payload)?.id
    }

    var automationPreview: AutomationPreview? {
        AutomationPreview(actionPayload: payload)
    }
}

public extension AgentTurnProposal {
    var actionPreviewID: String? {
        guard type == "action.execute" else { return nil }
        return payload.stringValue(for: "preview_id")
    }

    var automationAction: AppAgentAction? {
        guard type == "action.execute",
              actionPreviewID != nil else { return nil }
        let stringPayload = payload.agentActionStringPayload()
        return AppAgentAction(
            type: "automation_request",
            target: stringPayload["target"],
            payload: stringPayload
        )
    }

    func discussionStartAction(route: AgentTurnRoute) -> AppAgentAction? {
        guard type == "discussion.start" else { return nil }
        var stringPayload = payload.agentActionStringPayload()
        if stringPayload["proposal_id"] == nil, let id {
            stringPayload["proposal_id"] = id
        }
        if stringPayload["topic"] == nil, !route.query.isEmpty {
            stringPayload["topic"] = route.query
        }
        stringPayload["route_kind"] = route.kind
        stringPayload["route_name"] = route.name
        stringPayload["route_query"] = route.query
        return AppAgentAction(type: "start_discussion", payload: stringPayload)
    }

    var workflowDraftAction: AppAgentAction? {
        guard type == "workflow.draft",
              let workflowValue = payload["workflow"] else { return nil }
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        guard let data = try? encoder.encode(workflowValue),
              let json = String(data: data, encoding: .utf8) else { return nil }
        return AppAgentAction(type: "edit_workflow_draft", payload: [
            "workflow_id": id ?? payload.stringValue(for: "id") ?? "",
            "workflow_json": json
        ])
    }
}

public extension AgentTurnResult {
    var automationActions: [AppAgentAction] {
        proposals.compactMap(\.automationAction)
    }

    var discussionStartActions: [AppAgentAction] {
        proposals.compactMap { $0.discussionStartAction(route: route) }
    }

    var discussionSessionActions: [AppAgentAction] {
        artifacts.compactMap { artifact in
            guard artifact.type == "discussion.session" else { return nil }
            var payload = artifact.payload.agentActionStringPayload()
            if payload["session_id"] == nil, let id = artifact.id, !id.isEmpty {
                payload["session_id"] = id
            }
            guard payload["session_id"] != nil else { return nil }
            return AppAgentAction(type: "open_discussion_session", payload: payload)
        }
    }

    var workflowDraftActions: [AppAgentAction] {
        proposals.compactMap(\.workflowDraftAction)
    }

    var researchRunID: String? {
        artifacts
            .first { $0.type == "research.run" }?
            .payload
            .stringValue(for: "research_run_id")
    }

    var generatedMedia: [SearchMediaResult] {
        artifacts.flatMap { artifact -> [SearchMediaResult] in
            guard artifact.type == "media.generated",
                  let media = artifact.payload["media"]?.decoded([SearchMediaResult].self) else {
                return []
            }
            return media
        }
    }

    var searchSelectChoices: [SearchChoice] {
        proposals.flatMap { proposal -> [SearchChoice] in
            guard proposal.type == "search.select_target",
                  let targets = proposal.payload["targets"]?.objectArrayPayloadValue else {
                return []
            }
            return targets.enumerated().compactMap { index, target in
                let title = target.stringValue(for: "title") ?? target.stringValue(for: "id") ?? "本机结果 \(index + 1)"
                let source = target.stringValue(for: "source") ?? "local"
                return SearchChoice(
                    id: target.stringValue(for: "id") ?? "turn-search-choice-\(index)",
                    kind: "target",
                    sourceID: source,
                    sourceTitle: source,
                    documentID: target.stringValue(for: "id"),
                    pathPrefix: nil,
                    title: title,
                    relativePath: title,
                    parentPath: nil,
                    snippet: target.stringValue(for: "snippet") ?? "",
                    updatedAt: Date(timeIntervalSince1970: 0),
                    score: 0
                )
            }
        }
    }

    var knowledgeItems: [AppAgentKnowledgeItem] {
        evidence.map {
            AppAgentKnowledgeItem(
                title: $0.title,
                content: $0.snippet,
                uri: $0.uri,
                sourceTitle: $0.source,
                sourceType: route.kind,
                relativePath: nil,
                parentPath: nil
            )
        }
    }

    var appAgentResponse: AppAgentResponse {
        let pipeline = route.kind.isEmpty ? nil : route.kind
        let searchPerformed = route.kind == "search" || !evidence.isEmpty
        let searchChoices = searchSelectChoices
        return AppAgentResponse(
            message: message,
            actions: automationActions + discussionStartActions + discussionSessionActions + workflowDraftActions,
            knowledge: knowledgeItems,
            provider: nil,
            searchPerformed: searchPerformed,
            researchRunID: researchRunID,
            needsSelection: !searchChoices.isEmpty,
            searchChoices: searchChoices,
            media: generatedMedia,
            pipeline: pipeline,
            memory: AppAgentMemory(
                lastIntent: pipeline,
                lastPipeline: pipeline,
                lastSearchQuery: searchPerformed ? route.query : nil
            )
        )
    }
}

private extension Dictionary where Key == String, Value == JSONValue {
    func stringValue(for key: String) -> String? {
        guard let value = self[key]?.stringPayloadValue?.trimmingCharacters(in: .whitespacesAndNewlines),
              !value.isEmpty else { return nil }
        return value
    }

    func intValue(for key: String) -> Int? {
        self[key]?.intPayloadValue
    }

    func boolValue(for key: String) -> Bool? {
        self[key]?.boolPayloadValue
    }

    func agentActionStringPayload() -> [String: String] {
        reduce(into: [:]) { result, item in
            if let value = item.value.stringPayloadValue,
               !value.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                result[item.key] = value
            }
        }
    }
}

private extension AgentTurnRoute {
    var body: [String: Any] {
        var out: [String: Any] = [
            "kind": kind,
            "name": name,
            "query": query
        ]
        if let reason, !reason.isEmpty {
            out["reason"] = reason
        }
        if let scope, !scope.isEmpty {
            out["scope"] = scope
        }
        if !tags.isEmpty {
            out["tags"] = tags
        }
        if allowNetwork {
            out["allow_network"] = allowNetwork
        }
        if let confidence {
            out["confidence"] = confidence
        }
        return out
    }
}

private extension JSONValue {
    func decoded<T: Decodable>(_ type: T.Type) -> T? {
        guard JSONSerialization.isValidJSONObject(jsonObject),
              let data = try? JSONSerialization.data(withJSONObject: jsonObject) else {
            return nil
        }
        return try? JSONDecoder().decode(type, from: data)
    }

    var jsonObject: Any {
        switch self {
        case let .string(value):
            return value
        case let .number(value):
            return value
        case let .bool(value):
            return value
        case let .object(values):
            return values.mapValues(\.jsonObject)
        case let .array(values):
            return values.map(\.jsonObject)
        case .null:
            return NSNull()
        }
    }

    var stringPayloadValue: String? {
        switch self {
        case let .string(value):
            return value
        case let .number(value):
            if value.rounded() == value {
                return String(Int(value))
            }
            return String(value)
        case let .bool(value):
            return value ? "true" : "false"
        case let .array(values):
            let parts = values.compactMap(\.stringPayloadValue)
            return parts.count == values.count ? parts.joined(separator: ",") : nil
        default:
            return nil
        }
    }

    var intPayloadValue: Int? {
        switch self {
        case let .number(value):
            return Int(value)
        case let .string(value):
            return Int(value.trimmingCharacters(in: .whitespacesAndNewlines))
        default:
            return nil
        }
    }

    var boolPayloadValue: Bool? {
        switch self {
        case let .bool(value):
            return value
        case let .string(value):
            switch value.trimmingCharacters(in: .whitespacesAndNewlines).lowercased() {
            case "true", "1", "yes", "y":
                return true
            case "false", "0", "no", "n":
                return false
            default:
                return nil
            }
        default:
            return nil
        }
    }

    var objectArrayPayloadValue: [[String: JSONValue]]? {
        guard case let .array(values) = self else { return nil }
        let objects = values.compactMap { value -> [String: JSONValue]? in
            guard case let .object(object) = value else { return nil }
            return object
        }
        return objects.count == values.count ? objects : nil
    }
}

public struct AutomationReceipt: Decodable, Equatable, Identifiable {
    public let id: String
    public let previewID: String
    public let status: String
    public let action: String
    public let target: String?
    public let deviceID: String
    public let summary: String
    public let durationMS: Int
    public let risk: String
    public let error: String?
    public let createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, status, action, target, summary, risk, error
        case previewID = "preview_id"
        case deviceID = "device_id"
        case durationMS = "duration_ms"
        case createdAt = "created_at"
    }
}

public struct AutomationPermissionStatus: Decodable, Equatable, Identifiable {
    public let name: String
    public let granted: Bool
    public let reason: String?
    public var id: String { name }
}

public struct AutomationAuditEntry: Decodable, Equatable, Identifiable {
    public let id: String
    public let previewID: String
    public let action: String
    public let target: String?
    public let deviceID: String
    public let risk: String
    public let status: String
    public let summary: String
    public let error: String?
    public let params: [String: String]
    public let createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, action, target, risk, status, summary, error, params
        case previewID = "preview_id"
        case deviceID = "device_id"
        case createdAt = "created_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        previewID = try container.decode(String.self, forKey: .previewID)
        action = try container.decode(String.self, forKey: .action)
        target = try container.decodeIfPresent(String.self, forKey: .target)
        deviceID = try container.decode(String.self, forKey: .deviceID)
        risk = try container.decode(String.self, forKey: .risk)
        status = try container.decode(String.self, forKey: .status)
        summary = try container.decode(String.self, forKey: .summary)
        error = try container.decodeIfPresent(String.self, forKey: .error)
        params = try container.decodeIfPresent([String: String].self, forKey: .params) ?? [:]
        createdAt = try container.decode(Date.self, forKey: .createdAt)
    }
}

private struct AutomationPreviewResponse: Decodable {
    let preview: AutomationPreview
}

private struct AutomationReceiptResponse: Decodable {
    let receipt: AutomationReceipt
    let error: String?
}

private struct AutomationPermissionsResponse: Decodable {
    let permissions: [AutomationPermissionStatus]
}

private struct AutomationAuditResponse: Decodable {
    let audit: [AutomationAuditEntry]
}

@Observable
public final class APIClient {
    public let baseURL: String
    private let session: URLSession
    private let decoder: JSONDecoder
    private static let pathSegmentAllowed: CharacterSet = {
        var allowed = CharacterSet.urlPathAllowed
        allowed.remove(charactersIn: "/")
        return allowed
    }()

    public init(baseURL: String = "http://localhost:8080", session: URLSession = .shared) {
        self.baseURL = baseURL
        self.session = session
        self.decoder = .lazyTool
    }

    public func fetchDevices() async throws -> [Device] {
        try await get("/api/devices")
    }

    public func fetchDevice(id: String) async throws -> Device {
        try await get("/api/devices/\(id)")
    }

    public func fetchTasks() async throws -> [TaskRecord] {
        try await get("/api/tasks")
    }

    public func createTask(prompt: String, deviceID: String?, executor: String = "codex", workdir: String = "") async throws -> TaskCreationResponse {
        let body: [String: Any] = [
            "prompt": prompt,
            "device_id": deviceID ?? "",
            "executor": executor,
            "workdir": workdir
        ]
        return try await post("/api/tasks", body: body)
    }

    public func deleteTask(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        let _: EmptyResponse = try await delete("/api/tasks/\(encodedID)")
    }

    public func fetchWorkflows() async throws -> [Workflow] {
        try await get("/api/workflows")
    }

    public func createWorkflow(_ workflow: Workflow) async throws -> Workflow {
        try await sendWorkflow("/api/workflows", method: "POST", workflow: workflow)
    }

    public func updateWorkflow(_ workflow: Workflow) async throws -> Workflow {
        let encodedID = workflow.id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? workflow.id
        return try await sendWorkflow("/api/workflows/\(encodedID)", method: "PUT", workflow: workflow)
    }

    public func deleteWorkflow(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        let _: [String: String] = try await delete("/api/workflows/\(encodedID)")
    }

    public func previewWorkflow(id: String) async throws -> WorkflowPreviewPlan {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        return try await post("/api/workflows/\(encodedID)/preview", body: [:])
    }

    public func createWorkflowRun(id: String) async throws -> WorkflowRun {
        let encodedID = Self.encodePathSegment(id)
        return try await post("/api/workflows/\(encodedID)/runs", body: [:])
    }

    public func fetchWorkflowRun(id: String) async throws -> WorkflowRun {
        let encodedID = Self.encodePathSegment(id)
        return try await get("/api/workflow-runs/\(encodedID)")
    }

    public func fetchWorkflowRuns(workflowID: String) async throws -> [WorkflowRun] {
        let encodedID = Self.encodePathSegment(workflowID)
        return try await get("/api/workflows/\(encodedID)/runs")
    }

    public func streamWorkflowRunEvents(
        runID: String,
        after: UInt64 = 0,
        onEvent: @escaping @MainActor (WorkflowRunEvent) async -> Void
    ) async throws {
        let encodedID = Self.encodePathSegment(runID)
        let url = URL(string: baseURL + "/api/workflow-runs/\(encodedID)/events?after=\(after)")!
        var request = URLRequest(url: url, timeoutInterval: 600)
        request.httpMethod = "GET"
        request.setValue("application/x-ndjson", forHTTPHeaderField: "Accept")

        let (bytes, response) = try await session.bytes(for: request)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            var message = ""
            for try await line in bytes.lines {
                if !message.isEmpty {
                    message += "\n"
                }
                message += line
                if message.count >= 4096 {
                    break
                }
            }
            throw APIClientError.httpStatus(httpResponse.statusCode, message.trimmingCharacters(in: .whitespacesAndNewlines))
        }
        for try await line in bytes.lines {
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            do {
                let event = try decoder.decode(WorkflowRunEvent.self, from: Data(trimmed.utf8))
                await onEvent(event)
            } catch {
                throw APIClientError.decoding("workflow run event decode failed: \(error.localizedDescription)")
            }
        }
    }

    public func cancelWorkflowRun(id: String) async throws {
        let encodedID = Self.encodePathSegment(id)
        let _: EmptyResponse = try await post("/api/workflow-runs/\(encodedID)/cancel", body: [:])
    }

    public func resumeWorkflowRunNode(runID: String, nodeID: String, approved: Bool, comment: String = "") async throws -> WorkflowRun {
        let encodedRunID = Self.encodePathSegment(runID)
        let encodedNodeID = Self.encodePathSegment(nodeID)
        return try await post("/api/workflow-runs/\(encodedRunID)/nodes/\(encodedNodeID)/resume", body: [
            "approved": approved,
            "comment": comment
        ])
    }

    public func retryWorkflowRunNode(runID: String, nodeID: String) async throws -> WorkflowRun {
        let encodedRunID = Self.encodePathSegment(runID)
        let encodedNodeID = Self.encodePathSegment(nodeID)
        return try await post("/api/workflow-runs/\(encodedRunID)/nodes/\(encodedNodeID)/retry", body: [:])
    }

    public func fetchAgentSessions() async throws -> [HostedAgentSession] {
        try await get("/api/agent-sessions")
    }

    public func fetchAgentCommandSuggestions(executor: String, workdir: String) async throws -> [AgentCommandSuggestion] {
        var allowed = CharacterSet.urlQueryAllowed
        allowed.remove(charactersIn: "&=+")
        let encodedExecutor = executor.addingPercentEncoding(withAllowedCharacters: allowed) ?? executor
        let encodedWorkdir = workdir.addingPercentEncoding(withAllowedCharacters: allowed) ?? workdir
        return try await get("/api/agent-commands?executor=\(encodedExecutor)&workdir=\(encodedWorkdir)")
    }

    public func startAgentSession(executor: String, workdir: String, prompt: String, mode: String = "terminal") async throws -> HostedAgentSession {
        let body: [String: Any] = [
            "executor": executor,
            "workdir": workdir,
            "prompt": prompt,
            "mode": mode
        ]
        return try await post("/api/agent-sessions", body: body)
    }

    public func sendAgentSessionInput(id: String, text: String) async throws -> HostedAgentSession {
        try await post("/api/agent-sessions/\(id)/input", body: ["text": text])
    }

    public func stopAgentSession(id: String) async throws -> HostedAgentSession {
        try await post("/api/agent-sessions/\(id)/stop", body: [:])
    }

    public func stopAllAgentSessions() async throws -> AgentSessionBulkResponse {
        try await post("/api/agent-sessions/stop-all", body: [:])
    }

    public func clearEndedAgentSessions() async throws -> AgentSessionBulkResponse {
        try await post("/api/agent-sessions/clear-ended", body: [:])
    }

    public func removeAgentSession(id: String) async throws -> HostedAgentSession {
        try await delete("/api/agent-sessions/\(id)")
    }

    public func fetchSystemAgents() async throws -> [SystemAgent] {
        try await get("/api/system-agents")
    }

    public func fetchAgentCatalog(enabled: Bool? = nil, availableIn: String? = nil) async throws -> [AgentCatalogItem] {
        var queryItems: [URLQueryItem] = []
        if let enabled {
            queryItems.append(URLQueryItem(name: "enabled", value: enabled ? "true" : "false"))
        }
        if let availableIn, !availableIn.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            queryItems.append(URLQueryItem(name: "available_in", value: availableIn))
        }
        var path = "/api/agents"
        if !queryItems.isEmpty {
            var components = URLComponents()
            components.queryItems = queryItems
            path += components.string ?? ""
        }
        return try await get(path)
    }

    public func setAgentEnabled(id: String, enabled: Bool) async throws -> AgentCatalogItem {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        return try await patch("/api/agents/\(encodedID)/enabled", body: ["enabled": enabled])
    }

    public func createCustomAgent(_ payload: CustomAgentPayload) async throws -> AgentCatalogItem {
        try await post("/api/custom-agents", body: payload.body)
    }

    public func updateCustomAgent(id: String, payload: CustomAgentPayload) async throws -> AgentCatalogItem {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        return try await put("/api/custom-agents/\(encodedID)", body: payload.body)
    }

    public func deleteCustomAgent(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        let _: EmptyResponse = try await delete("/api/custom-agents/\(encodedID)")
    }

    public func fetchDiscussionPresets() async throws -> [DiscussionPreset] {
        try await get("/api/discussion-presets")
    }

    public func fetchDiscussionSessions() async throws -> [DiscussionSessionResponse] {
        try await get("/api/discussions")
    }

    public func startDiscussion(topic: String, participants: [[String: String]], maxRounds: Int) async throws -> DiscussionRunResponse {
        let body: [String: Any] = [
            "topic": topic,
            "participants": participants,
            "max_rounds": maxRounds
        ]
        return try await post("/api/discussions", body: body)
    }

    public func streamDiscussion(
        topic: String,
        participants: [[String: String]],
        maxRounds: Int,
        onEvent: @escaping @MainActor (DiscussionStreamEvent) async -> Void
    ) async throws {
        let body: [String: Any] = [
            "topic": topic,
            "participants": participants,
            "max_rounds": maxRounds
        ]
        try await streamDiscussion(body: body, onEvent: onEvent)
    }

    public func streamDiscussion(
        topic: String,
        presetID: String,
        agentIDs: [String] = [],
        provider: String? = nil,
        model: String? = nil,
        maxRounds: Int,
        onEvent: @escaping @MainActor (DiscussionStreamEvent) async -> Void
    ) async throws {
        var body: [String: Any] = [
            "topic": topic,
            "preset_id": presetID,
            "max_rounds": maxRounds
        ]
        if !agentIDs.isEmpty {
            body["agent_ids"] = agentIDs
        }
        if let provider, !provider.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            body["provider"] = provider
        }
        if let model, !model.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            body["model"] = model
        }
        try await streamDiscussion(body: body, onEvent: onEvent)
    }

    public func createDiscussionSession(
        topic: String,
        presetID: String,
        agentIDs: [String] = [],
        agentModels: [String: [String: String]] = [:],
        provider: String? = nil,
        model: String? = nil,
        maxRounds: Int,
        startImmediately: Bool = false
    ) async throws -> DiscussionSessionResponse {
        var body: [String: Any] = [
            "topic": topic,
            "preset_id": presetID,
            "max_rounds": maxRounds,
            "stage_mode": "guided",
            "start_immediately": startImmediately
        ]
        if !agentIDs.isEmpty {
            body["agent_ids"] = agentIDs
        }
        if !agentModels.isEmpty {
            body["agent_models"] = agentModels
        }
        if let provider, !provider.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            body["provider"] = provider
        }
        if let model, !model.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            body["model"] = model
        }
        return try await post("/api/discussions", body: body)
    }

    public func fetchDiscussionSession(id: String) async throws -> DiscussionSessionResponse {
        try await get("/api/discussions/\(id)")
    }

    public func deleteDiscussionSession(id: String) async throws {
        let encodedID = id.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? id
        let _: EmptyResponse = try await delete("/api/discussions/\(encodedID)")
    }

    public func postDiscussionMessage(
        sessionID: String,
        content: String,
        mode: String = "auto"
    ) async throws -> DiscussionMessagePostResponse {
        try await post("/api/discussions/\(sessionID)/messages", body: [
            "content": content,
            "mode": mode
        ])
    }

    public func postDiscussionStageAction(
        sessionID: String,
        action: String,
        clientRequestID: String = UUID().uuidString
    ) async throws -> DiscussionStageActionResponse {
        try await post("/api/discussions/\(sessionID)/stage-actions", body: [
            "action": action,
            "client_request_id": clientRequestID
        ])
    }

    public func streamDiscussionSession(
        sessionID: String,
        runID: String? = nil,
        onEvent: @escaping @MainActor (DiscussionStreamEvent) async -> Void
    ) async throws {
        var path = "/api/discussions/\(sessionID)/stream"
        if let runID, !runID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            path += "?run_id=\(runID)"
        }
        try await streamDiscussion(path: path, body: [:], onEvent: onEvent)
    }

    public func createDiscussionArtifact(
        topic: String,
        artifactType: DiscussionArtifactType,
        summary: String?,
        solutionDraft: String?,
        planDraft: String?,
        messages: [Discussion.DiscussionMessage],
        participants: [Discussion.Participant]
    ) async throws -> DiscussionArtifactResponse {
        let participantNames = Dictionary(uniqueKeysWithValues: participants.map { ($0.id, $0.name) })
        let modelParticipant = participants.first { participant in
            !(participant.provider ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        }
        var body: [String: Any] = [
            "topic": topic,
            "artifact_type": artifactType.rawValue,
            "summary": summary ?? "",
            "solution_draft": solutionDraft ?? "",
            "plan_draft": planDraft ?? "",
            "messages": messages.map { message in
                [
                    "participant": message.isHumanInput ? "用户" : participantNames[message.participantID] ?? "未知",
                    "content": message.content,
                    "round": message.round
                ] as [String: Any]
            }
        ]
        if let provider = modelParticipant?.provider?.trimmingCharacters(in: .whitespacesAndNewlines),
           !provider.isEmpty {
            body["provider"] = provider
        }
        if let model = modelParticipant?.model?.trimmingCharacters(in: .whitespacesAndNewlines),
           !model.isEmpty {
            body["model"] = model
        }
        return try await post("/api/discussions/artifacts", body: body)
    }

    private func streamDiscussion(
        body: [String: Any],
        onEvent: @escaping @MainActor (DiscussionStreamEvent) async -> Void
    ) async throws {
        try await streamDiscussion(path: "/api/discussions/stream", body: body, onEvent: onEvent)
    }

    private func streamDiscussion(
        path: String,
        body: [String: Any],
        onEvent: @escaping @MainActor (DiscussionStreamEvent) async -> Void
    ) async throws {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url, timeoutInterval: 600)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/x-ndjson", forHTTPHeaderField: "Accept")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)

        let (bytes, response) = try await session.bytes(for: request)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            var message = ""
            for try await line in bytes.lines {
                message += line
            }
            throw APIClientError.httpStatus(httpResponse.statusCode, message.trimmingCharacters(in: .whitespacesAndNewlines))
        }

        for try await line in bytes.lines {
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            let event = try decoder.decode(DiscussionStreamEvent.self, from: Data(trimmed.utf8))
            await onEvent(event)
        }
    }

    public func sendAgentMessage(
        _ message: String,
        sessionID: String,
        history: [AppAgentHistoryItem],
        memory: AppAgentMemory
    ) async throws -> AppAgentResponse {
        let body: [String: Any] = [
            "session_id": sessionID,
            "message": message,
            "history": history.map(\.body),
            "memory": try jsonObject(from: memory)
        ]
        return try await post("/api/agent/chat", body: body)
    }

    public func sendAgentMessage(_ message: String, history: [AppAgentHistoryItem]) async throws -> AppAgentResponse {
        try await sendAgentMessage(message, sessionID: "", history: history, memory: AppAgentMemory())
    }

    /// Streams the unified agent pipeline. The backend classifies intent and
    /// dispatches to research / action / search / qa; only search emits live
    /// "step" events, every other intent resolves in the terminal "done" event.
    /// onEvent is called on the main actor for each NDJSON event.
    public func streamAgentSearch(
        _ message: String,
        sessionID: String = "",
        history: [AppAgentHistoryItem] = [],
        memory: AppAgentMemory = AppAgentMemory(),
        onEvent: @escaping @MainActor (AgentSearchStreamEvent) async -> Void
    ) async throws {
        let url = URL(string: baseURL + "/api/agent/search-stream")!
        var request = URLRequest(url: url, timeoutInterval: 600)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/x-ndjson", forHTTPHeaderField: "Accept")
        let body: [String: Any] = [
            "session_id": sessionID,
            "message": message,
            "history": history.map(\.body),
            "memory": try jsonObject(from: memory)
        ]
        request.httpBody = try JSONSerialization.data(withJSONObject: body)

        let (bytes, response) = try await session.bytes(for: request)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            throw APIClientError.httpStatus(httpResponse.statusCode, "")
        }
        for try await line in bytes.lines {
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            if let event = try? decoder.decode(AgentSearchStreamEvent.self, from: Data(trimmed.utf8)) {
                await onEvent(event)
            }
        }
    }

    public func streamAgentTurn(
        _ message: String,
        images: [String] = [],
        sessionID: String? = nil,
        history: [AppAgentHistoryItem] = [],
        memory: AppAgentMemory = AppAgentMemory(),
        forceKind: String? = nil,
        forceScope: String? = nil,
        allowNetwork: Bool? = nil,
        controlAction: String? = nil,
        previousRoute: AgentTurnRoute? = nil,
        contextParams: [String: String] = [:],
        onEvent: @escaping @MainActor (AgentTurnEvent) async -> Void
    ) async throws {
        let url = URL(string: baseURL + "/api/agent/turns/stream")!
        var request = URLRequest(url: url, timeoutInterval: 600)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.setValue("application/x-ndjson", forHTTPHeaderField: "Accept")
        var body: [String: Any] = [
            "protocol_version": "v2",
            "message": message,
            "history": history.map(\.body),
            "memory": try jsonObject(from: memory)
        ]
        if !images.isEmpty {
            body["images"] = images
        }
        if let sessionID, !sessionID.isEmpty {
            body["session_id"] = sessionID
        }
        if let forceKind, !forceKind.isEmpty {
            body["force_kind"] = forceKind
        }
        if let forceScope, !forceScope.isEmpty {
            body["force_scope"] = forceScope
        }
        if let allowNetwork {
            body["allow_network"] = allowNetwork
        }
        if let controlAction, !controlAction.isEmpty {
            body["control_action"] = controlAction
        }
        var context: [String: Any] = [:]
        if let previousRoute {
            context["previous_route"] = previousRoute.body
        }
        if !contextParams.isEmpty {
            context["params"] = contextParams
        }
        if !context.isEmpty {
            body["context"] = context
        }
        request.httpBody = try JSONSerialization.data(withJSONObject: body)

        let (bytes, response) = try await session.bytes(for: request)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            var message = ""
            for try await line in bytes.lines {
                message += line
            }
            throw APIClientError.httpStatus(
                httpResponse.statusCode,
                message.trimmingCharacters(in: .whitespacesAndNewlines)
            )
        }
        var lineNumber = 0
        for try await line in bytes.lines {
            lineNumber += 1
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            do {
                let event = try decoder.decode(AgentTurnEvent.self, from: Data(trimmed.utf8))
                await onEvent(event)
            } catch let error as DecodingError {
                throw APIClientError.decoding(
                    "Decode failed for /api/agent/turns/stream line \(lineNumber): \(Self.describeDecodingError(error))"
                )
            } catch {
                throw error
            }
        }
    }

    public func streamResearchRunEvents(
        runID: String,
        onEvent: @escaping @MainActor (ResearchRunEvent) async -> Void
    ) async throws {
        let encodedID = runID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? runID
        let url = URL(string: baseURL + "/api/research/runs/\(encodedID)/events")!
        var request = URLRequest(url: url, timeoutInterval: 600)
        request.httpMethod = "GET"
        request.setValue("application/x-ndjson", forHTTPHeaderField: "Accept")

        let (bytes, response) = try await session.bytes(for: request)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            throw APIClientError.httpStatus(httpResponse.statusCode, "")
        }
        for try await line in bytes.lines {
            let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
            guard !trimmed.isEmpty else { continue }
            if let event = try? decoder.decode(ResearchRunEvent.self, from: Data(trimmed.utf8)) {
                await onEvent(event)
            }
        }
    }

    public func createResearchRun(query: String, sessionID: String) async throws -> ResearchRunCreateResponse {
        var body: [String: Any] = [
            "query": query
        ]
        let trimmedSessionID = sessionID.trimmingCharacters(in: .whitespacesAndNewlines)
        if !trimmedSessionID.isEmpty {
            body["session_id"] = trimmedSessionID
        }
        return try await post("/api/research/runs", body: body)
    }

    public func cancelResearchRun(_ runID: String) async throws {
        let encodedID = runID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? runID
        let _: EmptyResponse = try await post("/api/research/runs/\(encodedID)/cancel", body: [:])
    }

    public func retryResearchSynthesis(_ runID: String) async throws -> ResearchSynthesisRetryResponse {
        let encodedID = runID.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? runID
        return try await post("/api/research/runs/\(encodedID)/retry-synthesis", body: [:])
    }

    public func querySearch(
        _ query: String,
        limit: Int = 10,
        sourceID: String? = nil,
        pathPrefix: String? = nil,
        documentID: String? = nil
    ) async throws -> SearchQueryResponse {
        var body: [String: Any] = [
            "query": query,
            "limit": limit
        ]
        if let sourceID, !sourceID.isEmpty {
            body["source_id"] = sourceID
        }
        if let pathPrefix, !pathPrefix.isEmpty {
            body["path_prefix"] = pathPrefix
        }
        if let documentID, !documentID.isEmpty {
            body["document_id"] = documentID
        }
        return try await post("/api/search/query", body: body)
    }

    public func fetchSearchSources() async throws -> [SearchSource] {
        try await get("/api/search/sources")
    }

    public func fetchAssets(filters: AssetFilters = AssetFilters()) async throws -> AssetListResponse {
        try await get(pathWithQuery("/api/assets", queryItems: filters.queryItems))
    }

    public func fetchAsset(id: String) async throws -> AssetDetail {
        try await get("/api/assets/\(Self.encodePathSegment(id))")
    }

    public func deleteAsset(id: String) async throws {
        let _: EmptyResponse = try await delete("/api/assets/\(Self.encodePathSegment(id))")
    }

    public func fetchAssetSources() async throws -> [AssetSource] {
        try await get("/api/asset-sources")
    }

    public func createAssetSource(_ source: AssetSource) async throws -> AssetSource {
        try await post("/api/asset-sources", body: [
            "type": source.type.rawValue,
            "title": source.title,
            "path": source.path,
            "enabled": source.enabled
        ])
    }

    public func deleteAssetSource(id: String) async throws {
        let _: EmptyResponse = try await delete("/api/asset-sources/\(Self.encodePathSegment(id))")
    }

    public func scanAssetSource(id: String) async throws -> AssetScanResult {
        try await post("/api/asset-sources/\(Self.encodePathSegment(id))/scan", body: [:])
    }

    public func createAssetOperationPlan(_ request: AssetOperationPlanRequest) async throws -> AssetOperationPlan {
        try await post("/api/assets/operation-plans", body: request.body)
    }

    public func confirmAssetOperationPlan(id: String) async throws -> AssetOperationPlan {
        try await post("/api/assets/operation-plans/\(Self.encodePathSegment(id))/confirm", body: [:])
    }

    public func executeAssetOperationPlan(id: String) async throws -> AssetOperationPlan {
        try await post("/api/assets/operation-plans/\(Self.encodePathSegment(id))/execute", body: [:])
    }

    public func fetchResultRecords(filters: ResultRecordFilters = ResultRecordFilters()) async throws -> ResultRecordListResponse {
        try await get(pathWithQuery("/api/results", queryItems: filters.queryItems))
    }

    public func fetchResultRecord(id: String) async throws -> ResultRecord {
        try await get("/api/results/\(Self.encodePathSegment(id))")
    }

    public func createResultRecord(_ request: CreateResultRecordRequest) async throws -> ResultRecord {
        try await post("/api/results", body: request.body)
    }

    public func fetchSearchConfig() async throws -> SearchConfig {
        try await get("/api/search/config")
    }

    public func updateSearchConfig(_ config: SearchConfig) async throws -> SearchConfig {
        try await put("/api/search/config", body: config.body)
    }

    public func fetchResearchConfig() async throws -> ResearchConfig {
        try await get("/api/research/config")
    }

    public func fetchServerLogs(level: String = "info", limit: Int = 200) async throws -> [ServerLogEntry] {
        let response: ServerLogsResponse = try await get("/api/logs?level=\(level)&limit=\(limit)")
        return response.entries
    }

    public func updateResearchConfig(_ config: ResearchConfig) async throws -> ResearchConfig {
        try await put("/api/research/config", body: config.body)
    }

    public func fetchMediaConfig() async throws -> MediaConfigPayload {
        try await get("/api/media/config")
    }

    public func updateMediaConfig(_ payload: MediaConfigPayload) async throws -> MediaConfigPayload {
        try await put("/api/media/config", body: payload.body)
    }

    public func createSearchSource(type: SearchSourceType, title: String, path: String, enabled: Bool = true) async throws -> SearchSource {
        try await post("/api/search/sources", body: [
            "type": type.rawValue,
            "title": title,
            "path": path,
            "enabled": enabled
        ])
    }

    public func updateSearchSource(_ source: SearchSource, enabled: Bool) async throws -> SearchSource {
        try await patch("/api/search/sources/\(source.id)", body: [
            "type": source.type.rawValue,
            "title": source.title,
            "path": source.path ?? "",
            "enabled": enabled
        ])
    }

    public func deleteSearchSource(id: String) async throws {
        let _: EmptyResponse = try await delete("/api/search/sources/\(id)")
    }

    public func indexSearchSource(id: String? = nil) async throws -> SearchIndexResult {
        try await post("/api/search/index", body: [
            "source_id": id ?? ""
        ])
    }

    public func createAutomationPreview(from action: AppAgentAction) async throws -> AutomationPreview {
        let body: [String: Any] = [
            "intent": [
                "capability": action.payload["capability"] ?? "",
                "target": action.payload["target"] ?? "",
                "device_id": action.payload["device_id"] ?? "local-mac",
                "parameters": action.payload
            ]
        ]
        let response: AutomationPreviewResponse = try await post("/api/automation/preview", body: body)
        return response.preview
    }

    public func executeAutomation(previewID: String, rememberForLowRisk: Bool) async throws -> AutomationReceipt {
        let body: [String: Any] = [
            "preview_id": previewID,
            "confirmed": true,
            "remember_for_low_risk": rememberForLowRisk
        ]
        let response = try await sendAutomationExecute(body: body)
        return response.receipt
    }

    public func fetchAutomationPermissions() async throws -> [AutomationPermissionStatus] {
        let response: AutomationPermissionsResponse = try await get("/api/automation/permissions")
        return response.permissions
    }

    public func fetchAutomationAudit(limit: Int = 50) async throws -> [AutomationAuditEntry] {
        let response: AutomationAuditResponse = try await get("/api/automation/audit?limit=\(limit)")
        return response.audit
    }

    public func fetchAgentConfig() async throws -> AppAgentConfig {
        try await get("/api/agent/config")
    }

    public func updateAgentConfig(_ payload: AppAgentConfigPayload) async throws -> AppAgentConfig {
        try await put("/api/agent/config", body: payload.body)
    }

    public func fetchProviders() async throws -> [LLMProviderInfo] {
        try await get("/api/providers")
    }

    public func fetchProviderProtocols() async throws -> [ProviderProtocolInfo] {
        try await get("/api/provider-protocols")
    }

    public func fetchModels(provider name: String) async throws -> [String] {
        let encodedName = name.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? name
        let response: ProviderModelsResponse = try await get("/api/providers/\(encodedName)/models")
        return response.models
    }

    public func probeModels(_ payload: ProviderModelProbePayload) async throws -> [String] {
        let response: ProviderModelsResponse = try await post("/api/providers/probe-models", body: payload.body)
        return response.models
    }

    public func createProvider(_ payload: ProviderConfigPayload) async throws -> LLMProviderInfo {
        try await post("/api/providers", body: payload.body)
    }

    public func updateProvider(_ payload: ProviderConfigPayload) async throws -> LLMProviderInfo {
        let encodedName = payload.name.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? payload.name
        return try await put("/api/providers/\(encodedName)", body: payload.body)
    }

    public func deleteProvider(name: String) async throws {
        let encodedName = name.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? name
        let _: EmptyResponse = try await delete("/api/providers/\(encodedName)")
    }

    public func killProcess(pid: Int, force: Bool = false) async throws {
        let path = "/api/process/\(pid)/kill" + (force ? "?signal=kill" : "")
        let _: EmptyResponse = try await post(path, body: [:])
    }

    private func get<T: Decodable>(_ path: String) async throws -> T {
        let url = URL(string: baseURL + path)!
        let (data, response) = try await session.data(from: url)
        try validate(response: response, data: data)
        return try decode(T.self, from: data, context: path)
    }

    private func pathWithQuery(_ path: String, queryItems: [URLQueryItem]) -> String {
        guard !queryItems.isEmpty else {
            return path
        }
        var components = URLComponents()
        components.path = path
        components.queryItems = queryItems
        return components.string ?? path
    }

    private static func encodePathSegment(_ value: String) -> String {
        value.addingPercentEncoding(withAllowedCharacters: pathSegmentAllowed) ?? value
    }

    private func post<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        try await send(path, method: "POST", body: body)
    }

    private func sendWorkflow(_ path: String, method: String, workflow: Workflow) async throws -> Workflow {
        let object = try jsonObject(from: workflow) as? [String: Any] ?? [:]
        return try await send(path, method: method, body: object)
    }

    private func jsonObject<T: Encodable>(from value: T) throws -> Any {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        let data = try encoder.encode(value)
        return try JSONSerialization.jsonObject(with: data)
    }

    static func decodeAutomationReceiptError(from data: Data, statusCode _: Int) -> APIClientError? {
        guard let response = try? JSONDecoder.lazyTool.decode(AutomationReceiptResponse.self, from: data) else {
            return nil
        }
        let message = response.error ?? response.receipt.error ?? ""
        return .automationReceipt(response.receipt, message)
    }

    private func put<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        try await send(path, method: "PUT", body: body)
    }

    private func patch<T: Decodable>(_ path: String, body: [String: Any]) async throws -> T {
        try await send(path, method: "PATCH", body: body)
    }

    private func delete<T: Decodable>(_ path: String) async throws -> T {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url)
        request.httpMethod = "DELETE"
        let (data, response) = try await session.data(for: request)
        try validate(response: response, data: data)
        return try decode(T.self, from: data, context: path)
    }

    private func send<T: Decodable>(_ path: String, method: String, body: [String: Any]) async throws -> T {
        let url = URL(string: baseURL + path)!
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, response) = try await session.data(for: request)
        try validate(response: response, data: data)
        return try decode(T.self, from: data, context: path)
    }

    private func sendAutomationExecute(body: [String: Any]) async throws -> AutomationReceiptResponse {
        let url = URL(string: baseURL + "/api/automation/execute")!
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        request.httpBody = try JSONSerialization.data(withJSONObject: body)
        let (data, response) = try await session.data(for: request)
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            if let error = Self.decodeAutomationReceiptError(from: data, statusCode: httpResponse.statusCode) {
                throw error
            }
            let message = String(data: data, encoding: .utf8)?
                .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            throw APIClientError.httpStatus(httpResponse.statusCode, message)
        }
        return try decode(AutomationReceiptResponse.self, from: data, context: "/api/automation/execute")
    }

    private func decode<T: Decodable>(_ type: T.Type, from data: Data, context: String) throws -> T {
        do {
            return try decoder.decode(type, from: data)
        } catch let error as DecodingError {
            throw APIClientError.decoding("Decode failed for \(context): \(Self.describeDecodingError(error))")
        } catch {
            throw error
        }
    }

    private static func describeDecodingError(_ error: DecodingError) -> String {
        switch error {
        case let .keyNotFound(key, context):
            return "missing '\(key.stringValue)' at \(codingPath(context.codingPath))"
        case let .typeMismatch(type, context):
            return "type mismatch for \(type) at \(codingPath(context.codingPath)): \(context.debugDescription)"
        case let .valueNotFound(type, context):
            return "missing value for \(type) at \(codingPath(context.codingPath)): \(context.debugDescription)"
        case let .dataCorrupted(context):
            return "data corrupted at \(codingPath(context.codingPath)): \(context.debugDescription)"
        @unknown default:
            return error.localizedDescription
        }
    }

    private static func codingPath(_ path: [CodingKey]) -> String {
        path.isEmpty ? "<root>" : path.map(\.stringValue).joined(separator: ".")
    }

    private func validate(response: URLResponse, data: Data) throws {
        guard let httpResponse = response as? HTTPURLResponse else {
            throw APIClientError.invalidResponse
        }
        guard (200..<300).contains(httpResponse.statusCode) else {
            let message = String(data: data, encoding: .utf8)?
                .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            throw APIClientError.httpStatus(httpResponse.statusCode, message)
        }
    }
}

private struct EmptyResponse: Decodable {}
