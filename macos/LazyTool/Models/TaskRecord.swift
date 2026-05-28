import Foundation

struct TaskRecord: Codable, Identifiable, Equatable {
    let id: String
    let name: String
    let source: TaskSource
    let status: TaskStatus
    let deviceID: String?
    let output: String?
    let createdAt: Date
    let completedAt: Date?

    enum TaskSource: String, Codable, Equatable {
        case rule, discussion, manual
    }

    enum TaskStatus: String, Codable, Equatable {
        case running, success, failed
    }
}
