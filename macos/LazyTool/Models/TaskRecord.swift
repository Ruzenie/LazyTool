import Foundation

public struct TaskRecord: Codable, Identifiable, Equatable {
    public let id: String
    public let name: String
    public let source: TaskSource
    public let status: TaskStatus
    public let deviceID: String?
    public let output: String?
    public let createdAt: Date
    public let completedAt: Date?

    public enum TaskSource: String, Codable, Equatable {
        case rule, discussion, manual
    }

    public enum TaskStatus: String, Codable, Equatable {
        case running, success, failed
    }

    public init(id: String, name: String, source: TaskSource, status: TaskStatus, deviceID: String? = nil, output: String? = nil, createdAt: Date = Date(), completedAt: Date? = nil) {
        self.id = id; self.name = name; self.source = source; self.status = status
        self.deviceID = deviceID; self.output = output; self.createdAt = createdAt; self.completedAt = completedAt
    }

    enum CodingKeys: String, CodingKey {
        case id
        case name
        case source
        case status
        case deviceID
        case output
        case createdAt
        case completedAt
        case taskID = "TaskID"
        case outputLegacy = "Output"
        case statusLegacy = "Status"
    }

    public init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        let decodedID = try c.decodeIfPresent(String.self, forKey: .id)
            ?? c.decodeIfPresent(String.self, forKey: .taskID)
            ?? UUID().uuidString
        id = decodedID
        name = try c.decodeIfPresent(String.self, forKey: .name) ?? decodedID
        source = try c.decodeIfPresent(TaskSource.self, forKey: .source) ?? Self.inferSource(from: decodedID)
        status = try c.decodeIfPresent(TaskStatus.self, forKey: .status)
            ?? c.decodeIfPresent(TaskStatus.self, forKey: .statusLegacy)
            ?? .failed
        deviceID = try c.decodeIfPresent(String.self, forKey: .deviceID)
        output = try c.decodeIfPresent(String.self, forKey: .output)
            ?? c.decodeIfPresent(String.self, forKey: .outputLegacy)
        createdAt = try c.decodeIfPresent(Date.self, forKey: .createdAt) ?? Date()
        completedAt = try c.decodeIfPresent(Date.self, forKey: .completedAt) ?? (status == .running ? nil : createdAt)
    }

    public func encode(to encoder: Encoder) throws {
        var c = encoder.container(keyedBy: CodingKeys.self)
        try c.encode(id, forKey: .id)
        try c.encode(name, forKey: .name)
        try c.encode(source, forKey: .source)
        try c.encode(status, forKey: .status)
        try c.encodeIfPresent(deviceID, forKey: .deviceID)
        try c.encodeIfPresent(output, forKey: .output)
        try c.encode(createdAt, forKey: .createdAt)
        try c.encodeIfPresent(completedAt, forKey: .completedAt)
    }

    private static func inferSource(from id: String) -> TaskSource {
        if id.hasPrefix("task-") { return .rule }
        if id.hasPrefix("discussion-") { return .discussion }
        return .manual
    }
}
