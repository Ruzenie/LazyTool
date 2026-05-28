import Foundation

public struct Discussion: Codable, Identifiable, Equatable {
    public let id: String
    public var topic: String
    public var status: DiscussionStatus
    public var participants: [Participant]
    public var currentRound: Int
    public var maxRounds: Int
    public var consensusScore: Double
    public var messages: [DiscussionMessage]
    public var summary: String?
    public var createdAt: Date

    public enum DiscussionStatus: String, Codable, Equatable {
        case active, consensus, executed
    }

    public struct Participant: Codable, Identifiable, Equatable {
        public let id: String
        public let name: String
        public let role: String
        public var stance: String?

        public init(id: String, name: String, role: String, stance: String? = nil) {
            self.id = id; self.name = name; self.role = role; self.stance = stance
        }
    }

    public struct DiscussionMessage: Codable, Identifiable, Equatable {
        public let id: String
        public let participantID: String
        public let content: String
        public let round: Int
        public let timestamp: Date
    }

    public init(id: String, topic: String, status: DiscussionStatus, participants: [Participant], currentRound: Int, maxRounds: Int, consensusScore: Double, messages: [DiscussionMessage], summary: String?, createdAt: Date) {
        self.id = id; self.topic = topic; self.status = status; self.participants = participants
        self.currentRound = currentRound; self.maxRounds = maxRounds; self.consensusScore = consensusScore
        self.messages = messages; self.summary = summary; self.createdAt = createdAt
    }
}
