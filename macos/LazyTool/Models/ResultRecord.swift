import Foundation

public enum ResultRecordType: String, Codable, Equatable, CaseIterable {
    case text
    case report
    case json
}

public enum ResultSourceType: String, Codable, Equatable, CaseIterable {
    case conversation
    case workflow
    case discussion
    case agent
    case manual
}

public struct ResultRecord: Codable, Equatable, Identifiable {
    public let id: String
    public let type: ResultRecordType
    public let title: String
    public let content: String
    public let summary: String?
    public let sourceType: ResultSourceType
    public let sourceID: String
    public let nodeID: String?
    public let runID: String?
    public let metadata: [String: String]
    public let createdAt: Date
    public let updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, type, title, content, summary, metadata
        case sourceType = "source_type"
        case sourceID = "source_id"
        case nodeID = "node_id"
        case runID = "run_id"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        type = try container.decode(ResultRecordType.self, forKey: .type)
        title = try container.decode(String.self, forKey: .title)
        content = try container.decode(String.self, forKey: .content)
        summary = try container.decodeIfPresent(String.self, forKey: .summary)
        sourceType = try container.decode(ResultSourceType.self, forKey: .sourceType)
        sourceID = try container.decodeIfPresent(String.self, forKey: .sourceID) ?? ""
        nodeID = try container.decodeIfPresent(String.self, forKey: .nodeID)
        runID = try container.decodeIfPresent(String.self, forKey: .runID)
        metadata = try container.decodeIfPresent([String: String].self, forKey: .metadata) ?? [:]
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        updatedAt = try container.decode(Date.self, forKey: .updatedAt)
    }
}

public struct ResultRecordListResponse: Decodable, Equatable {
    public let records: [ResultRecord]
    public let total: Int
    public let limit: Int
    public let offset: Int
}

public struct ResultRecordFilters: Equatable {
    public var type: ResultRecordType?
    public var sourceType: ResultSourceType?
    public var sourceID: String
    public var query: String
    public var limit: Int
    public var offset: Int

    public init(
        type: ResultRecordType? = nil,
        sourceType: ResultSourceType? = nil,
        sourceID: String = "",
        query: String = "",
        limit: Int = 50,
        offset: Int = 0
    ) {
        self.type = type
        self.sourceType = sourceType
        self.sourceID = sourceID
        self.query = query
        self.limit = limit
        self.offset = offset
    }

    public var queryItems: [URLQueryItem] {
        var items: [URLQueryItem] = []
        if let type {
            items.append(URLQueryItem(name: "type", value: type.rawValue))
        }
        if let sourceType {
            items.append(URLQueryItem(name: "source_type", value: sourceType.rawValue))
        }
        if !sourceID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            items.append(URLQueryItem(name: "source_id", value: sourceID))
        }
        if !query.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            items.append(URLQueryItem(name: "query", value: query))
        }
        if limit > 0 {
            items.append(URLQueryItem(name: "limit", value: String(limit)))
        }
        if offset > 0 {
            items.append(URLQueryItem(name: "offset", value: String(offset)))
        }
        return items
    }
}

public struct CreateResultRecordRequest: Encodable, Equatable {
    public var type: ResultRecordType
    public var title: String
    public var content: String
    public var summary: String?
    public var sourceType: ResultSourceType
    public var sourceID: String
    public var nodeID: String?
    public var runID: String?
    public var metadata: [String: String]

    private enum CodingKeys: String, CodingKey {
        case type, title, content, summary, metadata
        case sourceType = "source_type"
        case sourceID = "source_id"
        case nodeID = "node_id"
        case runID = "run_id"
    }

    public var body: [String: Any] {
        var payload: [String: Any] = [
            "type": type.rawValue,
            "title": title,
            "content": content,
            "source_type": sourceType.rawValue,
            "source_id": sourceID,
            "metadata": metadata
        ]
        if let summary, !summary.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            payload["summary"] = summary
        }
        if let nodeID, !nodeID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            payload["node_id"] = nodeID
        }
        if let runID, !runID.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            payload["run_id"] = runID
        }
        return payload
    }
}
