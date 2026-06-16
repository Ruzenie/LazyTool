import Foundation

public struct Rule: Codable, Identifiable, Equatable {
    public let id: String
    public var name: String
    public var isEnabled: Bool
    public var triggerSummary: String
    public var actionSummary: String
    public var lastTriggered: Date?
    public var createdAt: Date
    /// ID of the workflow generated from this rule, if any.
    public var workflowID: String?

    public init(id: String, name: String, isEnabled: Bool, triggerSummary: String, actionSummary: String, lastTriggered: Date?, createdAt: Date, workflowID: String? = nil) {
        self.id = id; self.name = name; self.isEnabled = isEnabled
        self.triggerSummary = triggerSummary; self.actionSummary = actionSummary
        self.lastTriggered = lastTriggered; self.createdAt = createdAt
        self.workflowID = workflowID
    }
}

public struct ChatMessage: Identifiable, Equatable {
    public let id = UUID()
    public let role: ChatRole
    public let content: String
    public var ruleCard: Rule?
    public let timestamp: Date

    public enum ChatRole: Equatable {
        case user, assistant
    }

    public init(role: ChatRole, content: String, ruleCard: Rule? = nil, timestamp: Date = Date()) {
        self.role = role; self.content = content; self.ruleCard = ruleCard; self.timestamp = timestamp
    }
}
