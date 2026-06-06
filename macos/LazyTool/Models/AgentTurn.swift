import Foundation

public struct AgentTurnRoute: Decodable, Equatable {
    public let kind: String
    public let name: String
    public let query: String
    public let reason: String?
    public let scope: String?
    public let tags: [String]
    public let allowNetwork: Bool
    public let confidence: Double?
    public let params: [String: JSONValue]

    private enum CodingKeys: String, CodingKey {
        case kind
        case name
        case query
        case reason
        case scope
        case tags
        case allowNetwork = "allow_network"
        case confidence
        case params
    }

    public init(
        kind: String = "",
        name: String = "",
        query: String = "",
        reason: String? = nil,
        scope: String? = nil,
        tags: [String] = [],
        allowNetwork: Bool = false,
        confidence: Double? = nil,
        params: [String: JSONValue] = [:]
    ) {
        self.kind = kind
        self.name = name
        self.query = query
        self.reason = reason
        self.scope = scope
        self.tags = tags
        self.allowNetwork = allowNetwork
        self.confidence = confidence
        self.params = params
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        kind = try container.decodeIfPresent(String.self, forKey: .kind) ?? ""
        name = try container.decodeIfPresent(String.self, forKey: .name) ?? ""
        query = try container.decodeIfPresent(String.self, forKey: .query) ?? ""
        reason = try container.decodeIfPresent(String.self, forKey: .reason)
        scope = try container.decodeIfPresent(String.self, forKey: .scope)
        tags = try container.decodeIfPresent([String].self, forKey: .tags) ?? []
        allowNetwork = try container.decodeIfPresent(Bool.self, forKey: .allowNetwork) ?? false
        confidence = try container.decodeIfPresent(Double.self, forKey: .confidence)
        params = try container.decodeIfPresent([String: JSONValue].self, forKey: .params) ?? [:]
    }
}

public struct AgentTurnTraceItem: Decodable, Equatable {
    public let component: String
    public let message: String
    public let data: [String: JSONValue]

    private enum CodingKeys: String, CodingKey {
        case component
        case message
        case data
    }

    public init(component: String = "", message: String = "", data: [String: JSONValue] = [:]) {
        self.component = component
        self.message = message
        self.data = data
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        component = try container.decodeIfPresent(String.self, forKey: .component) ?? ""
        message = try container.decodeIfPresent(String.self, forKey: .message) ?? ""
        data = try container.decodeIfPresent([String: JSONValue].self, forKey: .data) ?? [:]
    }
}

public struct AgentTurnArtifact: Decodable, Equatable {
    public let type: String
    public let id: String?
    public let title: String
    public let payload: [String: JSONValue]

    private enum CodingKeys: String, CodingKey {
        case type
        case id
        case title
        case payload
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        type = try container.decodeIfPresent(String.self, forKey: .type) ?? ""
        id = try container.decodeIfPresent(String.self, forKey: .id)
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        payload = try container.decodeIfPresent([String: JSONValue].self, forKey: .payload) ?? [:]
    }
}

public struct AgentTurnProposal: Decodable, Equatable {
    public let type: String
    public let id: String?
    public let title: String
    public let payload: [String: JSONValue]

    private enum CodingKeys: String, CodingKey {
        case type
        case id
        case title
        case payload
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        type = try container.decodeIfPresent(String.self, forKey: .type) ?? ""
        id = try container.decodeIfPresent(String.self, forKey: .id)
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        payload = try container.decodeIfPresent([String: JSONValue].self, forKey: .payload) ?? [:]
    }
}

public struct AgentTurnEvidence: Decodable, Equatable {
    public let id: String?
    public let title: String
    public let uri: String?
    public let snippet: String
    public let source: String?

    private enum CodingKeys: String, CodingKey {
        case id
        case title
        case uri
        case snippet
        case source
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decodeIfPresent(String.self, forKey: .id)
        title = try container.decodeIfPresent(String.self, forKey: .title) ?? ""
        uri = try container.decodeIfPresent(String.self, forKey: .uri)
        snippet = try container.decodeIfPresent(String.self, forKey: .snippet) ?? ""
        source = try container.decodeIfPresent(String.self, forKey: .source)
    }
}

public struct AgentTurnError: Decodable, Equatable {
    public let code: String
    public let message: String

    private enum CodingKeys: String, CodingKey {
        case code
        case message
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        code = try container.decodeIfPresent(String.self, forKey: .code) ?? ""
        message = try container.decodeIfPresent(String.self, forKey: .message) ?? ""
    }
}

public enum AgentTurnPayloadError: Decodable, Equatable {
    case message(String)
    case detail(AgentTurnError)

    public var message: String {
        switch self {
        case let .message(message):
            return message
        case let .detail(detail):
            return detail.message
        }
    }

    public var code: String? {
        switch self {
        case .message:
            return nil
        case let .detail(detail):
            return detail.code
        }
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        if let message = try? container.decode(String.self) {
            self = .message(message)
            return
        }
        if let detail = try? container.decode(AgentTurnError.self) {
            self = .detail(detail)
            return
        }
        throw DecodingError.dataCorruptedError(
            in: container,
            debugDescription: "Unsupported agent turn payload error"
        )
    }
}

public struct AgentTurnResult: Decodable, Equatable {
    public let protocolVersion: String
    public let turnID: String
    public let message: String
    public let route: AgentTurnRoute
    public let artifacts: [AgentTurnArtifact]
    public let proposals: [AgentTurnProposal]
    public let evidence: [AgentTurnEvidence]
    public let trace: [AgentTurnTraceItem]
    public let error: AgentTurnError?

    private enum CodingKeys: String, CodingKey {
        case protocolVersion = "protocol_version"
        case turnID = "turn_id"
        case message
        case route
        case artifacts
        case proposals
        case evidence
        case trace
        case error
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        protocolVersion = try container.decodeIfPresent(String.self, forKey: .protocolVersion) ?? "v2"
        turnID = try container.decodeIfPresent(String.self, forKey: .turnID) ?? ""
        message = try container.decodeIfPresent(String.self, forKey: .message) ?? ""
        route = try container.decodeIfPresent(AgentTurnRoute.self, forKey: .route) ?? AgentTurnRoute()
        artifacts = try container.decodeIfPresent([AgentTurnArtifact].self, forKey: .artifacts) ?? []
        proposals = try container.decodeIfPresent([AgentTurnProposal].self, forKey: .proposals) ?? []
        evidence = try container.decodeIfPresent([AgentTurnEvidence].self, forKey: .evidence) ?? []
        trace = try container.decodeIfPresent([AgentTurnTraceItem].self, forKey: .trace) ?? []
        error = try container.decodeIfPresent(AgentTurnError.self, forKey: .error)
    }
}

public struct AgentTurnEventPayload: Decodable, Equatable {
    public let route: AgentTurnRoute?
    public let result: AgentTurnResult?
    public let proposal: AgentTurnProposal?
    public let artifact: AgentTurnArtifact?
    public let error: AgentTurnPayloadError?
    public let kind: String?
    public let handlerKind: String?
    public let fallback: Bool
    public let messageLength: Int?
    public let raw: [String: JSONValue]

    private enum CodingKeys: String, CodingKey {
        case route
        case result
        case proposal
        case artifact
        case error
        case kind
        case handlerKind = "handler_kind"
        case fallback
        case messageLength = "message_length"
    }

    public init(from decoder: Decoder) throws {
        raw = (try? decoder.singleValueContainer().decode([String: JSONValue].self)) ?? [:]
        let container = try decoder.container(keyedBy: CodingKeys.self)
        route = try container.decodeIfPresent(AgentTurnRoute.self, forKey: .route)
        result = try container.decodeIfPresent(AgentTurnResult.self, forKey: .result)
        proposal = try container.decodeIfPresent(AgentTurnProposal.self, forKey: .proposal)
        artifact = try container.decodeIfPresent(AgentTurnArtifact.self, forKey: .artifact)
        error = try container.decodeIfPresent(AgentTurnPayloadError.self, forKey: .error)
        kind = try container.decodeIfPresent(String.self, forKey: .kind)
        handlerKind = try container.decodeIfPresent(String.self, forKey: .handlerKind)
        fallback = try container.decodeIfPresent(Bool.self, forKey: .fallback) ?? false
        messageLength = try container.decodeIfPresent(Int.self, forKey: .messageLength)
    }
}

public struct AgentTurnEvent: Decodable, Equatable, Identifiable {
    public var id: String { eventID }

    public let protocolVersion: String
    public let eventID: String
    public let turnID: String
    public let sequence: UInt64
    public let createdAt: Date
    public let type: String
    public let payload: AgentTurnEventPayload?

    private enum CodingKeys: String, CodingKey {
        case protocolVersion = "protocol_version"
        case eventID = "event_id"
        case turnID = "turn_id"
        case sequence
        case createdAt = "created_at"
        case type
        case payload
    }
}
