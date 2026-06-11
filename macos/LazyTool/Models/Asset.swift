import Foundation

public enum AssetSourceType: String, Codable, Equatable, CaseIterable {
    case generated = "lazytool_generated"
    case manualImport = "manual_import"
    case watchedFolder = "watched_folder"
}

public enum AssetSourceStatus: String, Codable, Equatable, CaseIterable {
    case idle
    case scanning
    case error
}

public struct AssetSource: Codable, Equatable, Identifiable {
    public let id: String
    public var type: AssetSourceType
    public var title: String
    public var path: String
    public var enabled: Bool
    public var lastScannedAt: Date?
    public var status: AssetSourceStatus
    public var error: String
    public var createdAt: Date
    public var updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, type, title, path, enabled, status, error
        case lastScannedAt = "last_scanned_at"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }
}

public enum AssetKind: String, Codable, Equatable, CaseIterable {
    case document
    case image
    case video
    case audio
    case archive
    case other
}

public enum AssetOriginType: String, Codable, Equatable, CaseIterable {
    case discussion
    case workflow
    case agent
    case media
    case research
    case manual
    case folder
}

public enum AssetStatus: String, Codable, Equatable, CaseIterable {
    case available
    case missing
    case indexError = "index_error"
    case operationPending = "operation_pending"
    case trashed
}

public struct Asset: Codable, Equatable, Identifiable {
    public let id: String
    public let sourceID: String
    public var kind: AssetKind
    public var title: String
    public var originalPath: String
    public var managedPath: String
    public var uri: String
    public var mimeType: String
    public var extensionName: String
    public var size: Int64
    public var contentHash: String
    public var modifiedAt: Date
    public var createdAt: Date
    public var originType: AssetOriginType
    public var originRefID: String
    public var status: AssetStatus
    public var updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, kind, title, uri, size, status
        case sourceID = "source_id"
        case originalPath = "original_path"
        case managedPath = "managed_path"
        case mimeType = "mime_type"
        case extensionName = "extension"
        case contentHash = "content_hash"
        case modifiedAt = "modified_at"
        case createdAt = "created_at"
        case originType = "origin_type"
        case originRefID = "origin_ref_id"
        case updatedAt = "updated_at"
    }
}

public struct AssetTag: Codable, Equatable, Identifiable {
    public let id: String
    public var name: String
    public var color: String
    public var createdAt: Date
    public var updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, name, color
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }
}

public struct AssetCollection: Codable, Equatable, Identifiable {
    public let id: String
    public var name: String
    public var description: String
    public var createdAt: Date
    public var updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, name, description
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }
}

public struct AssetVersion: Codable, Equatable, Identifiable {
    public let id: String
    public let assetID: String
    public var path: String
    public var hash: String
    public var size: Int64
    public var note: String
    public var createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, path, hash, size, note
        case assetID = "asset_id"
        case createdAt = "created_at"
    }
}

public enum AssetOperationType: String, Codable, Equatable, CaseIterable {
    case move
    case copy
    case rename
    case delete
    case tag
    case mixed
}

public enum AssetOperationPlanStatus: String, Codable, Equatable, CaseIterable {
    case draft
    case ready
    case confirmed
    case executing
    case running
    case completed
    case failed
    case cancelled
}

public enum AssetOperationRisk: String, Codable, Equatable, CaseIterable {
    case low
    case medium
    case high
}

public struct AssetPlanItem: Codable, Equatable {
    public var assetID: String
    public var operationType: String
    public var from: String
    public var to: String
    public var action: String
    public var expectedHash: String?
    public var expectedMTime: String?
    public var reversible: Bool

    private enum CodingKeys: String, CodingKey {
        case from, to, action, reversible
        case assetID = "asset_id"
        case operationType = "operation_type"
        case expectedHash = "expected_hash"
        case expectedMTime = "expected_mtime"
    }
}

public struct AssetAuditEntry: Codable, Equatable, Identifiable {
    public let id: String
    public let assetID: String
    public let planID: String
    public var type: AssetOperationType
    public var message: String
    public var beforePath: String
    public var afterPath: String
    public var beforeHash: String
    public var actor: String
    public var confirmedAt: Date?
    public var executedAt: Date?
    public var status: String
    public var error: String
    public var undo: String
    public var createdAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, type, message, actor, status, error, undo
        case assetID = "asset_id"
        case planID = "plan_id"
        case beforePath = "before_path"
        case afterPath = "after_path"
        case beforeHash = "before_hash"
        case confirmedAt = "confirmed_at"
        case executedAt = "executed_at"
        case createdAt = "created_at"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        assetID = try container.decode(String.self, forKey: .assetID)
        planID = try container.decodeIfPresent(String.self, forKey: .planID) ?? ""
        type = try container.decode(AssetOperationType.self, forKey: .type)
        message = try container.decode(String.self, forKey: .message)
        beforePath = try container.decodeIfPresent(String.self, forKey: .beforePath) ?? ""
        afterPath = try container.decodeIfPresent(String.self, forKey: .afterPath) ?? ""
        beforeHash = try container.decodeIfPresent(String.self, forKey: .beforeHash) ?? ""
        actor = try container.decodeIfPresent(String.self, forKey: .actor) ?? ""
        confirmedAt = try container.decodeIfPresent(Date.self, forKey: .confirmedAt)
        executedAt = try container.decodeIfPresent(Date.self, forKey: .executedAt)
        status = try container.decodeIfPresent(String.self, forKey: .status) ?? ""
        error = try container.decodeIfPresent(String.self, forKey: .error) ?? ""
        undo = try container.decodeIfPresent(String.self, forKey: .undo) ?? ""
        createdAt = try container.decode(Date.self, forKey: .createdAt)
    }
}

public struct AssetDetail: Codable, Equatable {
    public var asset: Asset
    public var source: AssetSource
    public var metadata: [String: String]
    public var tags: [AssetTag]
    public var collections: [AssetCollection]
    public var versions: [AssetVersion]
    public var audit: [AssetAuditEntry]

    private enum CodingKeys: String, CodingKey {
        case asset, source, metadata, tags, collections, versions, audit
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        asset = try container.decode(Asset.self, forKey: .asset)
        source = try container.decode(AssetSource.self, forKey: .source)
        metadata = try container.decodeIfPresent([String: String].self, forKey: .metadata) ?? [:]
        tags = try container.decodeIfPresent([AssetTag].self, forKey: .tags) ?? []
        collections = try container.decodeIfPresent([AssetCollection].self, forKey: .collections) ?? []
        versions = try container.decodeIfPresent([AssetVersion].self, forKey: .versions) ?? []
        audit = try container.decodeIfPresent([AssetAuditEntry].self, forKey: .audit) ?? []
    }
}

public struct AssetSummary: Codable, Equatable, Identifiable {
    public let id: String
    public let sourceID: String
    public var kind: AssetKind
    public var title: String
    public var originalPath: String
    public var managedPath: String
    public var uri: String
    public var mimeType: String
    public var extensionName: String
    public var size: Int64
    public var contentHash: String
    public var modifiedAt: Date
    public var createdAt: Date
    public var originType: AssetOriginType
    public var originRefID: String
    public var status: AssetStatus
    public var updatedAt: Date
    public var sourceTitle: String
    public var tags: [AssetTag]

    private enum CodingKeys: String, CodingKey {
        case id, kind, title, uri, size, status, tags
        case sourceID = "source_id"
        case originalPath = "original_path"
        case managedPath = "managed_path"
        case mimeType = "mime_type"
        case extensionName = "extension"
        case contentHash = "content_hash"
        case modifiedAt = "modified_at"
        case createdAt = "created_at"
        case originType = "origin_type"
        case originRefID = "origin_ref_id"
        case updatedAt = "updated_at"
        case sourceTitle = "source_title"
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        id = try container.decode(String.self, forKey: .id)
        sourceID = try container.decode(String.self, forKey: .sourceID)
        kind = try container.decode(AssetKind.self, forKey: .kind)
        title = try container.decode(String.self, forKey: .title)
        originalPath = try container.decodeIfPresent(String.self, forKey: .originalPath) ?? ""
        managedPath = try container.decodeIfPresent(String.self, forKey: .managedPath) ?? ""
        uri = try container.decodeIfPresent(String.self, forKey: .uri) ?? ""
        mimeType = try container.decodeIfPresent(String.self, forKey: .mimeType) ?? ""
        extensionName = try container.decodeIfPresent(String.self, forKey: .extensionName) ?? ""
        size = try container.decodeIfPresent(Int64.self, forKey: .size) ?? 0
        contentHash = try container.decodeIfPresent(String.self, forKey: .contentHash) ?? ""
        modifiedAt = try container.decode(Date.self, forKey: .modifiedAt)
        createdAt = try container.decode(Date.self, forKey: .createdAt)
        originType = try container.decodeIfPresent(AssetOriginType.self, forKey: .originType) ?? .manual
        originRefID = try container.decodeIfPresent(String.self, forKey: .originRefID) ?? ""
        status = try container.decode(AssetStatus.self, forKey: .status)
        updatedAt = try container.decode(Date.self, forKey: .updatedAt)
        sourceTitle = try container.decodeIfPresent(String.self, forKey: .sourceTitle) ?? ""
        tags = try container.decodeIfPresent([AssetTag].self, forKey: .tags) ?? []
    }
}

public struct AssetListResponse: Codable, Equatable {
    public var assets: [AssetSummary]
    public var total: Int
    public var limit: Int
    public var offset: Int

    private enum CodingKeys: String, CodingKey {
        case assets, total, limit, offset
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        assets = try container.decodeIfPresent([AssetSummary].self, forKey: .assets) ?? []
        total = try container.decodeIfPresent(Int.self, forKey: .total) ?? assets.count
        limit = try container.decodeIfPresent(Int.self, forKey: .limit) ?? 0
        offset = try container.decodeIfPresent(Int.self, forKey: .offset) ?? 0
    }
}

public struct AssetFilters: Equatable {
    public var query: String
    public var kind: AssetKind?
    public var sourceID: String
    public var originType: AssetOriginType?
    public var tagID: String
    public var collectionID: String
    public var status: AssetStatus?
    public var extensionName: String
    public var limit: Int
    public var offset: Int

    public init(
        query: String = "",
        kind: AssetKind? = nil,
        sourceID: String = "",
        originType: AssetOriginType? = nil,
        tagID: String = "",
        collectionID: String = "",
        status: AssetStatus? = nil,
        extensionName: String = "",
        limit: Int = 0,
        offset: Int = 0
    ) {
        self.query = query
        self.kind = kind
        self.sourceID = sourceID
        self.originType = originType
        self.tagID = tagID
        self.collectionID = collectionID
        self.status = status
        self.extensionName = extensionName
        self.limit = limit
        self.offset = offset
    }

    var queryItems: [URLQueryItem] {
        var items: [URLQueryItem] = []
        appendQueryItem(&items, "query", query)
        if let kind { items.append(URLQueryItem(name: "kind", value: kind.rawValue)) }
        appendQueryItem(&items, "source_id", sourceID)
        if let originType { items.append(URLQueryItem(name: "origin_type", value: originType.rawValue)) }
        appendQueryItem(&items, "tag_id", tagID)
        appendQueryItem(&items, "collection_id", collectionID)
        if let status { items.append(URLQueryItem(name: "status", value: status.rawValue)) }
        appendQueryItem(&items, "extension", extensionName)
        if limit > 0 { items.append(URLQueryItem(name: "limit", value: String(limit))) }
        if offset > 0 { items.append(URLQueryItem(name: "offset", value: String(offset))) }
        return items
    }
}

public struct AssetScanResult: Codable, Equatable {
    public var indexedAssets: Int
    public var skippedAssets: Int
    public var missingAssets: Int

    private enum CodingKeys: String, CodingKey {
        case indexedAssets = "indexed_assets"
        case skippedAssets = "skipped_assets"
        case missingAssets = "missing_assets"
    }
}

public struct AssetOperationPlan: Codable, Equatable, Identifiable {
    public let id: String
    public var type: AssetOperationType
    public var status: AssetOperationPlanStatus
    public var risk: AssetOperationRisk
    public var summary: String
    public var items: [AssetPlanItem]
    public var createdBy: String?
    public var confirmedAt: Date?
    public var createdAt: Date
    public var updatedAt: Date

    private enum CodingKeys: String, CodingKey {
        case id, type, status, risk, summary, items
        case createdBy = "created_by"
        case confirmedAt = "confirmed_at"
        case createdAt = "created_at"
        case updatedAt = "updated_at"
    }
}

public struct AssetOperationPlanRequestItem: Equatable {
    public var assetID: String
    public var operationType: AssetOperationType
    public var targetPath: String

    public init(assetID: String, operationType: AssetOperationType, targetPath: String = "") {
        self.assetID = assetID
        self.operationType = operationType
        self.targetPath = targetPath
    }

    var body: [String: Any] {
        var value: [String: Any] = [
            "asset_id": assetID,
            "operation_type": operationType.rawValue
        ]
        if !targetPath.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
            value["target_path"] = targetPath
        }
        return value
    }
}

public struct AssetOperationPlanRequest: Equatable {
    public var createdBy: String
    public var items: [AssetOperationPlanRequestItem]

    public init(createdBy: String = "user", items: [AssetOperationPlanRequestItem]) {
        self.createdBy = createdBy
        self.items = items
    }

    public var body: [String: Any] {
        [
            "created_by": createdBy,
            "items": items.map(\.body)
        ]
    }
}

private func appendQueryItem(_ items: inout [URLQueryItem], _ name: String, _ value: String) {
    let trimmed = value.trimmingCharacters(in: .whitespacesAndNewlines)
    if !trimmed.isEmpty {
        items.append(URLQueryItem(name: name, value: trimmed))
    }
}
