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
}
